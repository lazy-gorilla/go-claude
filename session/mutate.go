package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/samber/lo"
)

// transcriptTypes are the entry types kept as fork transcript lines.
var transcriptTypes = map[string]bool{
	"user":       true,
	"assistant":  true,
	"attachment": true,
	"system":     true,
	"progress":   true,
}

// unicodeStripRE matches dangerous Unicode ranges stripped by sanitizeUnicode
// (zero-width spaces, directional formatting/isolates, BOM, BMP private use),
// mirroring the Python/TS explicit ranges.
var unicodeStripRE = regexp.MustCompile(
	"[" +
		"\u200b-\u200f" + // zero-width spaces, LTR/RTL marks
		"\u202a-\u202e" + // directional formatting
		"\u2066-\u2069" + // directional isolates
		"\ufeff" + // byte order mark
		"\ue000-\uf8ff" + // BMP private use
		"]",
)

// isoNow renders the current UTC time as an ISO-8601 string with a trailing Z,
// matching Python's datetime.now(timezone.utc).isoformat().replace.
func isoNow() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z07:00")
}

// newUUID returns a fresh random (v4) UUID string in canonical 8-4-4-4-12
// form, generated from crypto/rand (no external dependency).
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}

	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// sanitizeUnicode iteratively applies NFKC normalization and strips
// format/private-use/unassigned characters until stable (max 10 iterations).
func sanitizeUnicode(value string) string {
	current := value

	for range 10 {
		previous := current
		current = nfkc(current)
		current = stripFormatCategories(current)
		current = unicodeStripRE.ReplaceAllString(current, "")

		if current == previous {
			break
		}
	}

	return current
}

// stripFormatCategories drops Cf (format) and Co (private use) runes. Python
// also strips Cn (unassigned), which Go cannot enumerate directly; the
// explicit-range regex in sanitizeUnicode covers the practically-abused
// remainder.
func stripFormatCategories(s string) string {
	var b strings.Builder

	for _, r := range s {
		if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) {
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}

// RenameSessionViaStore renames a session by appending a custom-title entry to
// a Store. title is stripped and must be non-empty.
func RenameSessionViaStore(ctx context.Context, store Store, sessionID, title, directory string) error {
	if validateUUID(sessionID) == "" {
		return &Error{Msg: "invalid session_id: " + sessionID}
	}

	stripped := strings.TrimSpace(title)
	if stripped == "" {
		return &Error{Msg: "title must be non-empty"}
	}

	entry := mustJSON(map[string]any{
		"type":        "custom-title",
		"customTitle": stripped,
		"sessionId":   sessionID,
		"uuid":        newUUID(),
		"timestamp":   isoNow(),
	})
	key := Key{ProjectKey: ProjectKeyForDirectory(directory), SessionID: sessionID}

	return store.Append(ctx, key, []StoreEntry{entry})
}

// TagSessionViaStore tags a session by appending a tag entry. Pass an empty,
// nil-equivalent tag via clear=true to clear; otherwise tag is
// Unicode-sanitized and must be non-empty.
func TagSessionViaStore(ctx context.Context, store Store, sessionID, tag string, clear bool, directory string) error {
	if validateUUID(sessionID) == "" {
		return &Error{Msg: "invalid session_id: " + sessionID}
	}

	tagValue := ""

	if !clear {
		sanitized := strings.TrimSpace(sanitizeUnicode(tag))
		if sanitized == "" {
			return &Error{Msg: "tag must be non-empty (use clear to clear)"}
		}

		tagValue = sanitized
	}

	entry := mustJSON(map[string]any{
		"type":      "tag",
		"tag":       tagValue,
		"sessionId": sessionID,
		"uuid":      newUUID(),
		"timestamp": isoNow(),
	})
	key := Key{ProjectKey: ProjectKeyForDirectory(directory), SessionID: sessionID}

	return store.Append(ctx, key, []StoreEntry{entry})
}

// DeleteSessionViaStore deletes a session from a store. If the store is not a
// DeletableStore, deletion is a no-op (WORM/append-only backends).
func DeleteSessionViaStore(ctx context.Context, store Store, sessionID, directory string) error {
	if validateUUID(sessionID) == "" {
		return &Error{Msg: "invalid session_id: " + sessionID}
	}

	deletable, ok := store.(DeletableStore)
	if !ok {
		return nil
	}

	key := Key{ProjectKey: ProjectKeyForDirectory(directory), SessionID: sessionID}

	return deletable.Delete(ctx, key)
}

// ForkSessionViaStore forks a session into a new branch with fresh UUIDs via a
// store, running the fork transform directly over the loaded entries. upToID,
// when non-empty, slices the transcript up to that message UUID (inclusive).
func ForkSessionViaStore(ctx context.Context, store Store, sessionID, directory, upToID, title string) (ForkSessionResult, error) {
	if validateUUID(sessionID) == "" {
		return ForkSessionResult{}, &Error{Msg: "invalid session_id: " + sessionID}
	}

	if upToID != "" && validateUUID(upToID) == "" {
		return ForkSessionResult{}, &Error{Msg: "invalid up_to_message_id: " + upToID}
	}

	projectKey := ProjectKeyForDirectory(directory)

	loaded, err := store.Load(ctx, Key{ProjectKey: projectKey, SessionID: sessionID})
	if err != nil {
		return ForkSessionResult{}, &Error{Msg: "Store.load() failed", Err: err}
	}

	if len(loaded) == 0 {
		return ForkSessionResult{}, &Error{Msg: "session " + sessionID + " not found"}
	}

	raw := decodeEntries(loaded)
	transcript, contentReplacements := partitionFork(raw, sessionID)

	forkedID, lines, err := buildForkLines(transcript, contentReplacements, sessionID, upToID, title, func() string {
		return deriveTitleFromEntries(raw)
	})
	if err != nil {
		return ForkSessionResult{}, err
	}

	dstKey := Key{ProjectKey: projectKey, SessionID: forkedID}
	if err := store.Append(ctx, dstKey, lines); err != nil {
		return ForkSessionResult{}, &Error{Msg: "Store.append() failed", Err: err}
	}

	return ForkSessionResult{SessionID: forkedID}, nil
}

// decodeEntries unmarshals store entries into loose maps, skipping non-objects.
func decodeEntries(entries []StoreEntry) []map[string]any {
	out := lo.FilterMap(entries, func(raw StoreEntry, _ int) (map[string]any, bool) {
		var m map[string]any

		err := json.Unmarshal(raw, &m)

		return m, err == nil && m != nil
	})

	return out
}

// partitionFork splits loaded entries into transcript entries (with a string
// uuid and a transcript type) and the content-replacement records targeting
// sessionID.
func partitionFork(raw []map[string]any, sessionID string) ([]map[string]any, []any) {
	transcript := []map[string]any{}
	contentReplacements := []any{}

	for _, entry := range raw {
		entryType, _ := entry["type"].(string)
		uuidVal, hasUUID := entry["uuid"].(string)

		switch {
		case transcriptTypes[entryType] && hasUUID && uuidVal != "":
			transcript = append(transcript, entry)
		case entryType == "content-replacement" && entry["sessionId"] == sessionID:
			if reps, ok := entry["replacements"].([]any); ok {
				contentReplacements = append(contentReplacements, reps...)
			}
		}
	}

	return transcript, contentReplacements
}

// deriveTitleFromEntries mirrors the disk head/tail title scan over parsed
// objects: last customTitle wins over last aiTitle, with the first user prompt
// as the final fallback.
func deriveTitleFromEntries(raw []map[string]any) string {
	custom, ai := "", ""

	for _, e := range raw {
		if ct, ok := e["customTitle"].(string); ok && ct != "" {
			custom = ct
		}

		if at, ok := e["aiTitle"].(string); ok && at != "" {
			ai = at
		}
	}

	if custom != "" {
		return custom
	}

	if ai != "" {
		return ai
	}

	var b strings.Builder
	for _, e := range raw {
		b.WriteString(string(mustJSON(e)))
		b.WriteByte('\n')
	}

	return extractFirstPromptFromHead(b.String())
}

// buildForkLines is the core fork transform: it filters sidechains, applies the
// up-to cutoff, remaps every UUID and parent chain (skipping progress
// ancestors), stamps forkedFrom, drops leaked fields, and appends an optional
// content-replacement and a custom-title entry. It returns the new session id
// and the serialized entries.
func buildForkLines(transcript []map[string]any, contentReplacements []any, sessionID, upToID, title string, deriveTitle func() string) (string, []StoreEntry, error) {
	transcript = dropSidechains(transcript)
	if len(transcript) == 0 {
		return "", nil, &Error{Msg: "session " + sessionID + " has no messages to fork"}
	}

	if upToID != "" {
		cut := -1

		for i, e := range transcript {
			if e["uuid"] == upToID {
				cut = i

				break
			}
		}

		if cut == -1 {
			return "", nil, &Error{Msg: "message " + upToID + " not found in session " + sessionID}
		}

		transcript = transcript[:cut+1]
	}

	uuidMapping := map[string]string{}
	for _, e := range transcript {
		uuidMapping[e["uuid"].(string)] = newUUID()
	}

	writable := []map[string]any{}

	for _, e := range transcript {
		if e["type"] != "progress" {
			writable = append(writable, e)
		}
	}

	if len(writable) == 0 {
		return "", nil, &Error{Msg: "session " + sessionID + " has no messages to fork"}
	}

	byUUID := map[string]map[string]any{}
	for _, e := range transcript {
		byUUID[e["uuid"].(string)] = e
	}

	forkedID := newUUID()
	now := isoNow()

	lines := buildForkBody(writable, byUUID, uuidMapping, sessionID, forkedID, now)
	lines = appendForkTrailers(lines, contentReplacements, forkedID, now, title, deriveTitle)

	return forkedID, lines, nil
}

// dropSidechains filters out sidechain entries (subagent graphs); isMeta
// entries are kept.
func dropSidechains(transcript []map[string]any) []map[string]any {
	out := []map[string]any{}

	for _, e := range transcript {
		if e["isSidechain"] != true {
			out = append(out, e)
		}
	}

	return out
}

// buildForkBody remaps and serializes each writable entry into a fork line.
func buildForkBody(writable []map[string]any, byUUID map[string]map[string]any, uuidMapping map[string]string, sessionID, forkedID, now string) []StoreEntry {
	lines := make([]StoreEntry, 0, len(writable)+2)

	for i, original := range writable {
		forked := map[string]any{}
		for k, v := range original {
			forked[k] = v
		}

		origUUID := original["uuid"].(string)
		forked["uuid"] = uuidMapping[origUUID]
		forked["parentUuid"] = resolveForkParent(original, byUUID, uuidMapping)

		timestamp := now

		if i != len(writable)-1 {
			if ts, ok := original["timestamp"].(string); ok {
				timestamp = ts
			}
		}

		forked["timestamp"] = timestamp
		forked["logicalParentUuid"] = remapLogicalParent(original, uuidMapping)
		forked["sessionId"] = forkedID
		forked["isSidechain"] = false
		forked["forkedFrom"] = map[string]any{"sessionId": sessionID, "messageUuid": origUUID}

		for _, k := range []string{"teamName", "agentName", "slug", "sourceToolAssistantUUID"} {
			delete(forked, k)
		}

		lines = append(lines, mustJSON(forked))
	}

	return lines
}

// resolveForkParent walks parentUuid skipping progress ancestors and returns
// the remapped parent UUID, or nil at the root.
func resolveForkParent(original map[string]any, byUUID map[string]map[string]any, uuidMapping map[string]string) any {
	parentID, _ := original["parentUuid"].(string)

	for parentID != "" {
		parent, ok := byUUID[parentID]
		if !ok {
			break
		}

		if parent["type"] != "progress" {
			if mapped, ok := uuidMapping[parentID]; ok {
				return mapped
			}

			return nil
		}

		parentID, _ = parent["parentUuid"].(string)
	}

	return nil
}

// remapLogicalParent remaps the compact-boundary logicalParentUuid backpointer
// when present, preserving the original value when unmapped.
func remapLogicalParent(original map[string]any, uuidMapping map[string]string) any {
	logical, ok := original["logicalParentUuid"].(string)
	if !ok || logical == "" {
		return original["logicalParentUuid"]
	}

	if mapped, ok := uuidMapping[logical]; ok {
		return mapped
	}

	return logical
}

// appendForkTrailers appends the optional content-replacement entry and the
// custom-title entry, deriving a "(fork)"-suffixed title when none is given.
func appendForkTrailers(lines []StoreEntry, contentReplacements []any, forkedID, now, title string, deriveTitle func() string) []StoreEntry {
	if len(contentReplacements) > 0 {
		lines = append(lines, mustJSON(map[string]any{
			"type":         "content-replacement",
			"sessionId":    forkedID,
			"replacements": contentReplacements,
			"uuid":         newUUID(),
			"timestamp":    now,
		}))
	}

	forkTitle := strings.TrimSpace(title)
	if forkTitle == "" {
		base := deriveTitle()
		if base == "" {
			base = "Forked session"
		}

		forkTitle = base + " (fork)"
	}

	lines = append(lines, mustJSON(map[string]any{
		"type":        "custom-title",
		"sessionId":   forkedID,
		"customTitle": forkTitle,
		"uuid":        newUUID(),
		"timestamp":   now,
	}))

	return lines
}

// mustJSON marshals v to compact JSON, panicking only on an unencodable value
// (never for the plain maps built here).
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}

	return b
}
