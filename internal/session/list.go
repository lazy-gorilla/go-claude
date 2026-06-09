package session

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// sortedKeys returns the keys of m in deterministic ascending order. The
// lite-parse path extracts fields by name, so object key order does not affect
// correctness; sorting keeps serialization deterministic.
func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}

// liteSessionFile is the head/tail/size slice of a transcript used by the
// lite-parse path (no full JSONL parse).
type liteSessionFile struct {
	mtime int64
	size  int64
	head  string
	tail  string
}

// unescapeJSONString unescapes a JSON string value extracted as raw text.
func unescapeJSONString(raw string) string {
	if !strings.Contains(raw, "\\") {
		return raw
	}

	var s string
	if err := json.Unmarshal([]byte(`"`+raw+`"`), &s); err != nil {
		return raw
	}

	return s
}

// extractJSONStringField extracts a simple "key":"value" string field without
// a full parse, returning the first match or "" if absent.
func extractJSONStringField(text, key string) string {
	for _, pattern := range []string{`"` + key + `":"`, `"` + key + `": "`} {
		idx := strings.Index(text, pattern)
		if idx < 0 {
			continue
		}

		valueStart := idx + len(pattern)
		if v, ok := scanString(text, valueStart); ok {
			return v
		}
	}

	return ""
}

// extractLastJSONStringField is like extractJSONStringField but returns the
// last occurrence.
func extractLastJSONStringField(text, key string) string {
	last := ""

	for _, pattern := range []string{`"` + key + `":"`, `"` + key + `": "`} {
		searchFrom := 0
		for {
			idx := strings.Index(text[searchFrom:], pattern)
			if idx < 0 {
				break
			}

			abs := searchFrom + idx
			valueStart := abs + len(pattern)

			if v, ok := scanString(text, valueStart); ok {
				last = v
			}

			searchFrom = valueStart
		}
	}

	return last
}

// scanString reads a JSON string body starting at valueStart (just past the
// opening quote), honoring backslash escapes, up to the closing quote.
func scanString(text string, valueStart int) (string, bool) {
	i := valueStart
	for i < len(text) {
		switch text[i] {
		case '\\':
			i += 2

			continue
		case '"':
			return unescapeJSONString(text[valueStart:i]), true
		}

		i++
	}

	return "", false
}

// extractFirstPromptFromHead extracts the first meaningful user prompt from a
// JSONL head chunk, skipping tool_result, isMeta, isCompactSummary,
// slash-command, and auto-generated messages, truncating to 200 chars.
func extractFirstPromptFromHead(head string) string {
	commandFallback := ""

	for _, line := range strings.Split(head, "\n") {
		if !strings.Contains(line, `"type":"user"`) && !strings.Contains(line, `"type": "user"`) {
			continue
		}

		if strings.Contains(line, `"tool_result"`) {
			continue
		}

		if strings.Contains(line, `"isMeta":true`) || strings.Contains(line, `"isMeta": true`) {
			continue
		}

		if strings.Contains(line, `"isCompactSummary":true`) || strings.Contains(line, `"isCompactSummary": true`) {
			continue
		}

		var entry transcriptEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry["type"] != "user" {
			continue
		}

		if prompt, fb := firstPromptFromEntry(entry, commandFallback); prompt != "" {
			return prompt
		} else {
			commandFallback = fb
		}
	}

	return commandFallback
}

// firstPromptFromEntry scans one user entry's text blocks for the first
// non-skipped prompt, updating the command fallback. It returns ("", fallback)
// when no prompt is found in this entry.
func firstPromptFromEntry(entry transcriptEntry, commandFallback string) (string, string) {
	for _, raw := range entryTextBlocks(entry) {
		result := strings.TrimSpace(strings.ReplaceAll(raw, "\n", " "))
		if result == "" {
			continue
		}

		if m := commandNameRE.FindStringSubmatch(result); m != nil {
			if commandFallback == "" {
				commandFallback = m[1]
			}

			continue
		}

		if skipFirstPromptPattern.MatchString(result) {
			continue
		}

		return truncatePrompt(result), commandFallback
	}

	return "", commandFallback
}

// parseSessionInfoFromLite parses SDKSessionInfo from a lite head/tail/stat
// read, returning nil for sidechain or metadata-only sessions. projectPath is
// the fallback cwd.
func parseSessionInfoFromLite(sessionID string, lite liteSessionFile, projectPath string) *SDKSessionInfo {
	first := firstLine(lite.head)
	if strings.Contains(first, `"isSidechain":true`) || strings.Contains(first, `"isSidechain": true`) {
		return nil
	}

	customTitle := firstNonEmpty(
		extractLastJSONStringField(lite.tail, "customTitle"),
		extractLastJSONStringField(lite.head, "customTitle"),
		extractLastJSONStringField(lite.tail, "aiTitle"),
		extractLastJSONStringField(lite.head, "aiTitle"),
	)
	firstPrompt := extractFirstPromptFromHead(lite.head)

	summary := firstNonEmpty(
		customTitle,
		extractLastJSONStringField(lite.tail, "lastPrompt"),
		extractLastJSONStringField(lite.tail, "summary"),
		firstPrompt,
	)
	if summary == "" {
		return nil
	}

	gitBranch := firstNonEmpty(
		extractLastJSONStringField(lite.tail, "gitBranch"),
		extractJSONStringField(lite.head, "gitBranch"),
	)

	sessionCwd := firstNonEmpty(extractJSONStringField(lite.head, "cwd"), projectPath)
	tag := extractTag(lite.tail)

	info := &SDKSessionInfo{
		SessionID:    sessionID,
		Summary:      summary,
		LastModified: lite.mtime,
	}
	size := lite.size
	info.FileSize = &size
	setPtr(&info.CustomTitle, customTitle)
	setPtr(&info.FirstPrompt, firstPrompt)
	setPtr(&info.GitBranch, gitBranch)
	setPtr(&info.Cwd, sessionCwd)
	setPtr(&info.Tag, tag)

	if ts := extractJSONStringField(lite.head, "timestamp"); ts != "" {
		if ms, ok := isoToEpochMs(ts); ok {
			info.CreatedAt = &ms
		}
	}

	return info
}

// extractTag scans the tail for the last {"type":"tag"} line and reads its tag
// value, scoping the lookup so a bare "tag" scan never matches tool inputs.
func extractTag(tail string) string {
	lines := strings.Split(tail, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], `{"type":"tag"`) {
			return extractLastJSONStringField(lines[i], "tag")
		}
	}

	return ""
}

// firstNonEmpty returns the first non-empty string argument.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}

	return ""
}

// entriesToJSONL serializes store entries to a JSONL string (one compact line
// each, type hoisted to the front so the lite-parse byte scan matches the disk
// shape).
func entriesToJSONL(entries []StoreEntry) string {
	var b strings.Builder

	for _, e := range entries {
		b.WriteString(typeFirstJSON(e))
		b.WriteByte('\n')
	}

	return b.String()
}

// typeFirstJSON re-emits a compact JSON object with "type" first when present;
// non-objects pass through unchanged.
func typeFirstJSON(raw json.RawMessage) string {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return string(raw)
	}

	t, ok := m["type"]
	if !ok {
		return string(raw)
	}

	var b strings.Builder

	b.WriteString(`{"type":`)
	b.Write(t)

	keys := sortedKeys(m)
	for _, k := range keys {
		if k == "type" {
			continue
		}

		b.WriteByte(',')

		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(m[k])
	}

	b.WriteByte('}')

	return b.String()
}

// jsonlToLite builds the head/tail/size lite shape from an in-memory JSONL
// string, matching the disk byte semantics.
func jsonlToLite(jsonl string, mtime int64) liteSessionFile {
	buf := []byte(jsonl)
	size := int64(len(buf))

	head := decodeReplace(buf[:min64(int64(len(buf)), litReadBufSize)])

	tail := head
	if size > litReadBufSize {
		tail = decodeReplace(buf[max64(0, size-litReadBufSize):])
	}

	return liteSessionFile{mtime: mtime, size: size, head: head, tail: tail}
}

// mtimeFromJSONLTail is a best-effort mtime from the last entry's timestamp,
// falling back to wall-clock when absent or unparseable.
func mtimeFromJSONLTail(jsonl string) int64 {
	trimmed := strings.TrimRight(jsonl, " \t\r\n")

	lastLine := trimmed
	if i := strings.LastIndexByte(trimmed, '\n'); i >= 0 {
		lastLine = trimmed[i+1:]
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(lastLine), &obj); err == nil {
		if ms, ok := isoToEpochMs(obj["timestamp"]); ok {
			return ms
		}
	}

	return time.Now().UnixMilli()
}

func decodeReplace(b []byte) string {
	return strings.ToValidUTF8(string(b), "�")
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}

	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}

	return b
}
