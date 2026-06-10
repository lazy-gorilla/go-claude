package session

import (
	"encoding/json"
	"strings"
	"time"
)

// lastWinsFields maps JSONL entry keys to summary data keys for last-wins
// string fields. Each appended entry overwrites the previous value when its
// value is a string.
var lastWinsFields = [...][2]string{
	{"customTitle", "custom_title"},
	{"aiTitle", "ai_title"},
	{"lastPrompt", "last_prompt"},
	{"summary", "summary_hint"},
	{"gitBranch", "git_branch"},
}

// isoToEpochMs parses an ISO-8601 timestamp to Unix epoch milliseconds,
// returning (0,false) on a non-string or unparseable value. A trailing 'Z' is
// accepted (RFC3339), matching Python's fromisoformat-with-Z handling.
func isoToEpochMs(v any) (int64, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}

	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli(), true
		}
	}

	return 0, false
}

// entryTextBlocks extracts text strings from a user entry's message content
// (string content, or the text blocks of an array content).
func entryTextBlocks(entry map[string]any) []string {
	message, ok := entry["message"].(map[string]any)
	if !ok {
		return nil
	}

	content := message["content"]

	var texts []string

	switch c := content.(type) {
	case string:
		texts = append(texts, c)
	case []any:
		for _, b := range c {
			block, ok := b.(map[string]any)
			if !ok || block["type"] != "text" {
				continue
			}

			if t, ok := block["text"].(string); ok {
				texts = append(texts, t)
			}
		}
	}

	return texts
}

// foldFirstPrompt replicates the disk first-prompt extraction for one parsed
// entry, mutating data: it sets first_prompt + first_prompt_locked on a real
// match, or stashes a command_fallback for slash-command messages. It skips
// tool_result, isMeta, isCompactSummary, and auto-generated patterns.
func foldFirstPrompt(data, entry map[string]any) {
	if locked, _ := data["first_prompt_locked"].(bool); locked {
		return
	}

	if entry["type"] != "user" {
		return
	}

	if entry["isMeta"] == true || entry["isCompactSummary"] == true {
		return
	}

	if message, ok := entry["message"].(map[string]any); ok {
		if content, ok := message["content"].([]any); ok {
			for _, b := range content {
				if block, ok := b.(map[string]any); ok && block["type"] == "tool_result" {
					return
				}
			}
		}
	}

	for _, raw := range entryTextBlocks(entry) {
		result := strings.TrimSpace(strings.ReplaceAll(raw, "\n", " "))
		if result == "" {
			continue
		}

		if m := commandNameRE.FindStringSubmatch(result); m != nil {
			if _, ok := data["command_fallback"]; !ok {
				data["command_fallback"] = m[1]
			}

			continue
		}

		if skipFirstPromptPattern.MatchString(result) {
			continue
		}

		data["first_prompt"] = truncatePrompt(result)
		data["first_prompt_locked"] = true

		return
	}
}

// truncatePrompt trims a prompt to 200 runes plus an ellipsis when over-long,
// matching Python's result[:200].rstrip() + "…".
func truncatePrompt(result string) string {
	runes := []rune(result)
	if len(runes) <= 200 {
		return result
	}

	return strings.TrimRight(string(runes[:200]), " \t\r\n") + "…"
}

// FoldSessionSummary folds a batch of appended entries into the running summary
// for key. Stores call it from inside Append to keep a SummaryEntry
// sidecar current without re-reading the transcript. prev is the previous
// summary for the same key (or nil for the first append).
//
// Do not call it for keys with a Subpath — subagent transcripts must not
// contribute to the main session's summary. All derived state lives in the
// opaque Data map. Mtime is not touched by the fold (it is the sidecar's
// storage write time; the adapter stamps it after persisting); a new session
// returns Mtime=0 as a placeholder.
func FoldSessionSummary(prev *SummaryEntry, key Key, entries []StoreEntry) SummaryEntry {
	var summary SummaryEntry

	if prev != nil {
		data := make(map[string]any, len(prev.Data))
		for k, v := range prev.Data {
			data[k] = v
		}

		summary = SummaryEntry{SessionID: prev.SessionID, Mtime: prev.Mtime, Data: data}
	} else {
		summary = SummaryEntry{SessionID: key.SessionID, Mtime: 0, Data: map[string]any{}}
	}

	data := summary.Data

	for _, raw := range entries {
		var entry map[string]any
		if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
			continue
		}

		foldEntry(data, entry)
	}

	return summary
}

// foldEntry applies one parsed entry's contributions to the summary data map.
func foldEntry(data, entry map[string]any) {
	ms, msOK := isoToEpochMs(entry["timestamp"])

	if _, ok := data["is_sidechain"]; !ok {
		data["is_sidechain"] = entry["isSidechain"] == true
	}

	if _, ok := data["created_at"]; !ok && msOK {
		data["created_at"] = ms
	}

	if _, ok := data["cwd"]; !ok {
		if cwd, ok := entry["cwd"].(string); ok && cwd != "" {
			data["cwd"] = cwd
		}
	}

	foldFirstPrompt(data, entry)

	for _, m := range lastWinsFields {
		if val, ok := entry[m[0]].(string); ok {
			data[m[1]] = val
		}
	}

	if entry["type"] == "tag" {
		if tagVal, ok := entry["tag"].(string); ok && tagVal != "" {
			data["tag"] = tagVal
		} else {
			delete(data, "tag")
		}
	}
}

// summaryEntryToSDKInfo converts a SummaryEntry to SDKSessionInfo,
// returning nil for sidechain sessions or sessions with no extractable summary
// (matching the disk lite-parse filtering). projectPath is the fallback cwd.
func summaryEntryToSDKInfo(entry SummaryEntry, projectPath string) *SDKSessionInfo {
	data := entry.Data
	if data["is_sidechain"] == true {
		return nil
	}

	var firstPrompt string
	if locked, _ := data["first_prompt_locked"].(bool); locked {
		firstPrompt, _ = data["first_prompt"].(string)
	} else {
		firstPrompt, _ = data["command_fallback"].(string)
	}

	customTitle := stringOr(data, "custom_title", "ai_title")

	summary := customTitle
	if summary == "" {
		summary = stringField(data, "last_prompt")
	}

	if summary == "" {
		summary = stringField(data, "summary_hint")
	}

	if summary == "" {
		summary = firstPrompt
	}

	if summary == "" {
		return nil
	}

	info := &SDKSessionInfo{
		SessionID:    entry.SessionID,
		Summary:      summary,
		LastModified: entry.Mtime,
		FileSize:     nil,
	}
	setPtr(&info.CustomTitle, customTitle)
	setPtr(&info.FirstPrompt, firstPrompt)
	setPtr(&info.GitBranch, stringField(data, "git_branch"))

	cwd := stringField(data, "cwd")
	if cwd == "" {
		cwd = projectPath
	}

	setPtr(&info.Cwd, cwd)
	setPtr(&info.Tag, stringField(data, "tag"))

	if ca, ok := data["created_at"]; ok {
		v := asInt64(ca)
		info.CreatedAt = &v
	}

	return info
}

// stringField returns data[key] as a string, or "" if absent/non-string.
func stringField(data map[string]any, key string) string {
	s, _ := data[key].(string)

	return s
}

// stringOr returns the first non-empty string among the named keys.
func stringOr(data map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := stringField(data, k); s != "" {
			return s
		}
	}

	return ""
}

// setPtr points dst at a copy of v when v is non-empty, leaving it nil
// otherwise (matching Python's `... or None`).
func setPtr(dst **string, v string) {
	if v != "" {
		s := v
		*dst = &s
	}
}

// asInt64 coerces a JSON-decoded number (float64) or an int64 to int64.
func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	case int:
		return int64(n)
	}

	return 0
}
