package session

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Import batching thresholds — same values as the transcript-mirror batcher
// in internal/sessionrt (kept in sync by comment, not import, to keep the
// public vocabulary free of runtime machinery).
const (
	maxPendingEntries = 500
	maxPendingBytes   = 1 << 20 // 1 MiB
)

// ImportOptions configures ImportSessionToStore.
type ImportOptions struct {
	// SessionFile is the absolute path to the on-disk <sessionId>.jsonl
	// transcript to import. Its parent directory name becomes the
	// destination project_key, matching FilePathToSessionKey so an imported
	// session is indistinguishable from a live-mirrored one.
	SessionFile string
	// IncludeSubagents, when true, also imports subagent transcripts under
	// <sessionId>/subagents/** plus their .meta.json sidecars.
	IncludeSubagents bool
	// BatchSize is the maximum entries per Append call (default 500 when <=0).
	BatchSize int
}

// ImportSessionToStore replays a local session transcript into a Store.
// It streams the on-disk JSONL line-by-line and calls store.Append in batches
// of BatchSize entries (or 1 MiB of line bytes, whichever comes first).
// Adapters should treat each entry's "uuid" as an idempotency key so re-import
// is duplicate-safe.
func ImportSessionToStore(ctx context.Context, store Store, sessionID string, opts ImportOptions) error {
	if validateUUID(sessionID) == "" {
		return &Error{Msg: "invalid session_id: " + sessionID}
	}

	resolved := opts.SessionFile
	if resolved == "" {
		return &Error{Msg: "session " + sessionID + " not found"}
	}

	projectKey := filepath.Base(filepath.Dir(resolved))

	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = maxPendingEntries
	}

	mainKey := Key{ProjectKey: projectKey, SessionID: sessionID}
	if err := appendJSONLFileInBatches(ctx, resolved, mainKey, store, batchSize); err != nil {
		return err
	}

	if !opts.IncludeSubagents {
		return nil
	}

	sessionDir := strings.TrimSuffix(resolved, ".jsonl")
	subagentsDir := filepath.Join(sessionDir, "subagents")

	return importSubagents(ctx, store, projectKey, sessionID, sessionDir, subagentsDir, batchSize)
}

// importSubagents imports every subagent transcript under subagentsDir and its
// .meta.json sidecar.
func importSubagents(ctx context.Context, store Store, projectKey, sessionID, sessionDir, subagentsDir string, batchSize int) error {
	files, err := collectJSONLFiles(subagentsDir)
	if err != nil {
		return err
	}

	for _, filePath := range files {
		rel, err := filepath.Rel(sessionDir, filePath)
		if err != nil {
			continue
		}

		relParts := strings.Split(filepath.ToSlash(rel), "/")
		relParts[len(relParts)-1] = strings.TrimSuffix(relParts[len(relParts)-1], ".jsonl")
		subpath := strings.Join(relParts, "/")

		subKey := Key{ProjectKey: projectKey, SessionID: sessionID, Subpath: &subpath}
		if err := appendJSONLFileInBatches(ctx, filePath, subKey, store, batchSize); err != nil {
			return err
		}

		if err := importMetaSidecar(ctx, store, subKey, filePath); err != nil {
			return err
		}
	}

	return nil
}

// importMetaSidecar imports the .meta.json sidecar next to a subagent
// transcript as a single agent_metadata entry, if present.
func importMetaSidecar(ctx context.Context, store Store, subKey Key, transcriptFile string) error {
	metaPath := strings.TrimSuffix(transcriptFile, ".jsonl") + ".meta.json"

	data, err := os.ReadFile(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return &Error{Msg: "reading meta sidecar", Err: err}
	}

	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		return &Error{Msg: "parsing meta sidecar", Err: err}
	}

	if meta == nil {
		meta = map[string]any{}
	}

	meta["type"] = "agent_metadata"

	return store.Append(ctx, subKey, []StoreEntry{mustJSON(meta)})
}

// appendJSONLFileInBatches stream-reads a JSONL file and flushes parsed entries
// to store.Append in batches of batchSize entries (or maxPendingBytes of line
// text, whichever comes first). Blank lines are skipped.
func appendJSONLFileInBatches(ctx context.Context, filePath string, key Key, store Store, batchSize int) error {
	f, err := os.Open(filePath)
	if err != nil {
		return &Error{Msg: "opening session file", Err: err}
	}
	defer func() { _ = f.Close() }()

	var (
		batch  []StoreEntry
		nbytes int
	)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\n")
		if line == "" {
			continue
		}

		var entry json.RawMessage
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return &Error{Msg: "parsing transcript line", Err: err}
		}

		batch = append(batch, entry)
		nbytes += len(line)

		if len(batch) >= batchSize || nbytes >= maxPendingBytes {
			if err := store.Append(ctx, key, batch); err != nil {
				return &Error{Msg: "Store.append() failed", Err: err}
			}

			batch = nil
			nbytes = 0
		}
	}

	if err := scanner.Err(); err != nil {
		return &Error{Msg: "reading session file", Err: err}
	}

	if len(batch) > 0 {
		if err := store.Append(ctx, key, batch); err != nil {
			return &Error{Msg: "Store.append() failed", Err: err}
		}
	}

	return nil
}

// collectJSONLFiles recursively gathers *.jsonl file paths under baseDir,
// sorted per directory for deterministic import order. A missing baseDir yields
// no files and no error.
func collectJSONLFiles(baseDir string) ([]string, error) {
	var out []string

	err := walkSorted(baseDir, func(path string, isDir bool) {
		if !isDir && strings.HasSuffix(path, ".jsonl") {
			out = append(out, path)
		}
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// walkSorted walks baseDir depth-first with entries sorted by name, invoking fn
// for each entry. A non-existent baseDir is treated as empty.
func walkSorted(baseDir string, fn func(path string, isDir bool)) error {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return &Error{Msg: "reading subagents directory", Err: err}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	for _, e := range entries {
		full := filepath.Join(baseDir, e.Name())
		if e.IsDir() {
			fn(full, true)

			if err := walkSorted(full, fn); err != nil {
				return err
			}
		} else {
			fn(full, false)
		}
	}

	return nil
}
