package sessionrt

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaterializeOptions configures Materialize.
type MaterializeOptions struct {
	// Store is the Store to load the session from (required).
	Store Store
	// Resume is the explicit session id to resume; "" selects the
	// continue-conversation path (most-recent non-sidechain session).
	Resume string
	// ContinueConversation requests the continue path when Resume is "".
	ContinueConversation bool
	// Cwd is the project directory used to compute the project_key.
	Cwd string
	// Env carries the caller's effective environment (notably
	// CLAUDE_CONFIG_DIR) used to resolve auth-file source locations.
	Env map[string]string
	// SourceConfigDir, when set, overrides auth-file source resolution
	// (defaults to Env["CLAUDE_CONFIG_DIR"], else ~/.claude).
	SourceConfigDir string
}

// MaterializedResume is the result of Materialize.
type MaterializedResume struct {
	// ConfigDir is the temporary directory laid out like ~/.claude/ — point
	// the subprocess at it via CLAUDE_CONFIG_DIR.
	ConfigDir string
	// ResumeSessionID is the session id to pass as --resume.
	ResumeSessionID string
	// Cleanup removes ConfigDir; call it after the subprocess exits.
	Cleanup func() error
}

// Materialize loads a session from the store and writes it to a temp directory
// laid out like ~/.claude/, returning the path so the caller can point the
// subprocess at it via CLAUDE_CONFIG_DIR. It returns (nil, nil) when no
// materialization is needed (no resume/continue, no entries, or a non-UUID
// resume value) so the caller falls through to the normal spawn path.
func Materialize(ctx context.Context, opts MaterializeOptions) (*MaterializedResume, error) {
	if opts.Store == nil {
		return nil, nil
	}

	if opts.Resume == "" && !opts.ContinueConversation {
		return nil, nil
	}

	projectKey := ProjectKeyForDirectory(opts.Cwd)

	sessionID, entries, err := resolveResumeCandidate(ctx, opts, projectKey)
	if err != nil {
		return nil, err
	}

	if sessionID == "" {
		return nil, nil
	}

	tmpBase, err := os.MkdirTemp("", "claude-resume-")
	if err != nil {
		return nil, &Error{Msg: "creating temp resume dir", Err: err}
	}

	if err := writeMaterialized(ctx, opts, tmpBase, projectKey, sessionID, entries); err != nil {
		_ = os.RemoveAll(tmpBase)

		return nil, err
	}

	return &MaterializedResume{
		ConfigDir:       tmpBase,
		ResumeSessionID: sessionID,
		Cleanup:         func() error { return os.RemoveAll(tmpBase) },
	}, nil
}

// resolveResumeCandidate resolves the session id and entries: explicit resume
// wins (rejecting a non-UUID); otherwise the most-recent non-sidechain session.
// It returns ("", nil, nil) when there is no usable candidate.
func resolveResumeCandidate(ctx context.Context, opts MaterializeOptions, projectKey string) (string, []StoreEntry, error) {
	if opts.Resume != "" {
		if validateUUID(opts.Resume) == "" {
			return "", nil, nil
		}

		entries, err := loadCandidate(ctx, opts.Store, projectKey, opts.Resume)
		if err != nil {
			return "", nil, err
		}

		if entries == nil {
			return "", nil, nil
		}

		return opts.Resume, entries, nil
	}

	return resolveContinueCandidate(ctx, opts.Store, projectKey)
}

// resolveContinueCandidate picks the most-recently-modified non-sidechain
// session via ListSessions + Load, requiring a ListableStore.
func resolveContinueCandidate(ctx context.Context, store Store, projectKey string) (string, []StoreEntry, error) {
	lister, ok := store.(ListableStore)
	if !ok {
		return "", nil, nil
	}

	sessions, err := lister.ListSessions(ctx, projectKey)
	if err != nil {
		return "", nil, &Error{Msg: "Store.list_sessions() failed during resume materialization", Err: err}
	}

	if len(sessions) == 0 {
		return "", nil, nil
	}

	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].Mtime > sessions[j].Mtime })

	for _, cand := range sessions {
		if validateUUID(cand.SessionID) == "" {
			continue
		}

		entries, err := loadCandidate(ctx, store, projectKey, cand.SessionID)
		if err != nil {
			return "", nil, err
		}

		if entries == nil || isSidechainFirst(entries[0]) {
			continue
		}

		return cand.SessionID, entries, nil
	}

	return "", nil, nil
}

// loadCandidate loads entries for sessionID, returning nil for empty/missing.
func loadCandidate(ctx context.Context, store Store, projectKey, sessionID string) ([]StoreEntry, error) {
	entries, err := store.Load(ctx, Key{ProjectKey: projectKey, SessionID: sessionID})
	if err != nil {
		return nil, &Error{Msg: "Store.load() failed during resume materialization", Err: err}
	}

	if len(entries) == 0 {
		return nil, nil
	}

	return entries, nil
}

// isSidechainFirst reports whether the first entry has isSidechain==true.
func isSidechainFirst(raw StoreEntry) bool {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}

	return m["isSidechain"] == true
}

// writeMaterialized writes the session JSONL, copies auth config, and
// materializes subagent transcripts under the temp dir.
func writeMaterialized(ctx context.Context, opts MaterializeOptions, tmpBase, projectKey, sessionID string, entries []StoreEntry) error {
	projectDir := filepath.Join(tmpBase, "projects", projectKey)
	if err := os.MkdirAll(projectDir, 0o700); err != nil {
		return &Error{Msg: "creating project dir", Err: err}
	}

	if err := writeJSONL(filepath.Join(projectDir, sessionID+".jsonl"), entries); err != nil {
		return err
	}

	if err := copyAuthFiles(tmpBase, opts); err != nil {
		return err
	}

	if lister, ok := opts.Store.(SubkeyListableStore); ok {
		return materializeSubkeys(ctx, opts.Store, lister, projectDir, projectKey, sessionID)
	}

	return nil
}

// writeJSONL writes entries as one compact JSON line each (mode 0o600).
func writeJSONL(path string, entries []StoreEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return &Error{Msg: "creating jsonl parent dir", Err: err}
	}

	var b strings.Builder
	for _, e := range entries {
		b.Write(e)
		b.WriteByte('\n')
	}

	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return &Error{Msg: "writing jsonl", Err: err}
	}

	return nil
}

// copyAuthFiles copies .credentials.json (with claudeAiOauth.refreshToken
// redacted) and .claude.json from the caller's effective config locations into
// tmpBase. Missing files are not an error.
func copyAuthFiles(tmpBase string, opts MaterializeOptions) error {
	callerConfigDir := opts.SourceConfigDir
	if callerConfigDir == "" {
		callerConfigDir = opts.Env["CLAUDE_CONFIG_DIR"]
	}

	sourceConfigDir := callerConfigDir
	if sourceConfigDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return &Error{Msg: "resolving home dir", Err: err}
		}

		sourceConfigDir = filepath.Join(home, ".claude")
	}

	credsJSON, _ := os.ReadFile(filepath.Join(sourceConfigDir, ".credentials.json"))
	if err := writeRedactedCredentials(credsJSON, filepath.Join(tmpBase, ".credentials.json")); err != nil {
		return err
	}

	claudeJSONSrc := filepath.Join(sourceConfigDir, ".claude.json")

	if callerConfigDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return &Error{Msg: "resolving home dir", Err: err}
		}

		claudeJSONSrc = filepath.Join(home, ".claude.json")
	}

	return copyIfPresent(claudeJSONSrc, filepath.Join(tmpBase, ".claude.json"))
}

// writeRedactedCredentials writes credsJSON with claudeAiOauth.refreshToken
// removed so the resumed subprocess never consumes the parent's single-use
// refresh token. A nil/empty input is a no-op.
func writeRedactedCredentials(credsJSON []byte, dst string) error {
	if len(credsJSON) == 0 {
		return nil
	}

	out := credsJSON

	var data map[string]any
	if err := json.Unmarshal(credsJSON, &data); err == nil {
		if oauth, ok := data["claudeAiOauth"].(map[string]any); ok {
			if _, has := oauth["refreshToken"]; has {
				delete(oauth, "refreshToken")

				if redacted, err := json.Marshal(data); err == nil {
					out = redacted
				}
			}
		}
	}

	if err := os.WriteFile(dst, out, 0o600); err != nil {
		return &Error{Msg: "writing credentials", Err: err}
	}

	return nil
}

// copyIfPresent copies src to dst, treating a missing src as success.
func copyIfPresent(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return &Error{Msg: "reading auth source", Err: err}
	}

	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return &Error{Msg: "writing auth file", Err: err}
	}

	return nil
}

// materializeSubkeys loads and writes all subagent transcripts/metadata under
// sessionID, rejecting unsafe subpaths.
func materializeSubkeys(ctx context.Context, store Store, lister SubkeyListableStore, projectDir, projectKey, sessionID string) error {
	sessionDir := filepath.Join(projectDir, sessionID)

	subkeys, err := lister.ListSubkeys(ctx, ListSubkeysKey{ProjectKey: projectKey, SessionID: sessionID})
	if err != nil {
		return &Error{Msg: "Store.list_subkeys() failed during resume materialization", Err: err}
	}

	for _, subpath := range subkeys {
		if !isSafeSubpath(subpath, sessionDir) {
			continue
		}

		sub := subpath

		entries, err := store.Load(ctx, Key{ProjectKey: projectKey, SessionID: sessionID, Subpath: &sub})
		if err != nil {
			return &Error{Msg: "Store.load() failed during resume materialization", Err: err}
		}

		if len(entries) == 0 {
			continue
		}

		if err := writeSubagent(sessionDir, subpath, entries); err != nil {
			return err
		}
	}

	return nil
}

// writeSubagent partitions a subagent's entries into transcript lines and
// metadata, writing the .jsonl and (last-wins) .meta.json sidecar.
func writeSubagent(sessionDir, subpath string, entries []StoreEntry) error {
	var (
		metadata   []map[string]any
		transcript []StoreEntry
	)

	for _, raw := range entries {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err == nil && m["type"] == "agent_metadata" {
			metadata = append(metadata, m)

			continue
		}

		transcript = append(transcript, raw)
	}

	subFile := filepath.Join(sessionDir, filepath.FromSlash(subpath)) + ".jsonl"

	if len(transcript) > 0 {
		if err := writeJSONL(subFile, transcript); err != nil {
			return err
		}
	}

	if len(metadata) == 0 {
		return nil
	}

	last := metadata[len(metadata)-1]
	delete(last, "type")

	metaFile := strings.TrimSuffix(subFile, ".jsonl") + ".meta.json"
	if err := os.MkdirAll(filepath.Dir(metaFile), 0o700); err != nil {
		return &Error{Msg: "creating meta dir", Err: err}
	}

	if err := os.WriteFile(metaFile, mustJSON(last), 0o600); err != nil {
		return &Error{Msg: "writing meta sidecar", Err: err}
	}

	return nil
}

// isSafeSubpath rejects subpaths that are empty, absolute, contain "." or ".."
// components, carry a drive/UNC prefix or NUL, or escape sessionDir after
// resolution. Both separators are checked since store keys may use either.
func isSafeSubpath(subpath, sessionDir string) bool {
	if subpath == "" {
		return false
	}

	if strings.HasPrefix(subpath, "/") || strings.HasPrefix(subpath, "\\") || filepath.IsAbs(subpath) {
		return false
	}

	if volumeName(subpath) != "" {
		return false
	}

	if strings.ContainsRune(subpath, 0) {
		return false
	}

	for _, p := range strings.FieldsFunc(subpath, func(r rune) bool { return r == '/' || r == '\\' }) {
		if p == "." || p == ".." {
			return false
		}
	}

	target := filepath.Join(sessionDir, filepath.FromSlash(subpath)) + ".jsonl"

	resolvedTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}

	resolvedBase, err := filepath.Abs(sessionDir)
	if err != nil {
		return false
	}

	rel, err := filepath.Rel(resolvedBase, resolvedTarget)
	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// volumeName returns a Windows-style drive/UNC volume prefix, "" on POSIX
// paths. It also rejects bare "C:foo" drive-relative keys.
func volumeName(p string) string {
	if v := filepath.VolumeName(p); v != "" {
		return v
	}

	if len(p) >= 2 && p[1] == ':' &&
		((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return p[:2]
	}

	return ""
}
