package session

import "testing"

func TestFoldSessionSummaryFirstPromptAndLastWins(t *testing.T) {
	t.Parallel()

	key := Key{ProjectKey: "p", SessionID: "s"}

	first := FoldSessionSummary(nil, key, []StoreEntry{
		entryT(t, map[string]any{
			"type":      "user",
			"timestamp": "2024-01-01T00:00:00Z",
			"cwd":       "/work",
			"message":   map[string]any{"content": "build the thing"},
		}),
	})

	if first.Data["first_prompt"] != "build the thing" {
		t.Errorf("first_prompt = %v", first.Data["first_prompt"])
	}

	if first.Data["first_prompt_locked"] != true {
		t.Errorf("expected first_prompt_locked")
	}

	if first.Data["cwd"] != "/work" {
		t.Errorf("cwd = %v, want /work (set-once)", first.Data["cwd"])
	}

	if first.Data["created_at"] == nil {
		t.Errorf("created_at not latched")
	}

	// Last-wins customTitle, and first_prompt is locked (set-once).
	second := FoldSessionSummary(&first, key, []StoreEntry{
		entryT(t, map[string]any{"type": "system", "customTitle": "My Title"}),
		entryT(t, map[string]any{"type": "user", "message": map[string]any{"content": "second prompt"}}),
	})

	if second.Data["custom_title"] != "My Title" {
		t.Errorf("custom_title = %v", second.Data["custom_title"])
	}

	if second.Data["first_prompt"] != "build the thing" {
		t.Errorf("first_prompt should stay locked, got %v", second.Data["first_prompt"])
	}
}

func TestFoldSessionSummaryTagSetAndClear(t *testing.T) {
	t.Parallel()

	key := Key{ProjectKey: "p", SessionID: "s"}

	withTag := FoldSessionSummary(nil, key, []StoreEntry{
		entryT(t, map[string]any{"type": "tag", "tag": "experiment"}),
	})
	if withTag.Data["tag"] != "experiment" {
		t.Errorf("tag = %v, want experiment", withTag.Data["tag"])
	}

	cleared := FoldSessionSummary(&withTag, key, []StoreEntry{
		entryT(t, map[string]any{"type": "tag", "tag": ""}),
	})
	if _, ok := cleared.Data["tag"]; ok {
		t.Errorf("empty tag entry should clear tag, got %v", cleared.Data["tag"])
	}
}

func TestFoldSessionSummarySidechainSetOnce(t *testing.T) {
	t.Parallel()

	key := Key{ProjectKey: "p", SessionID: "s"}

	folded := FoldSessionSummary(nil, key, []StoreEntry{
		entryT(t, map[string]any{"type": "user", "isSidechain": true, "message": map[string]any{"content": "x"}}),
	})

	if folded.Data["is_sidechain"] != true {
		t.Errorf("is_sidechain = %v, want true", folded.Data["is_sidechain"])
	}

	if summaryEntryToSDKInfo(folded, "/proj") != nil {
		t.Errorf("sidechain summary should convert to nil info")
	}
}

func TestSummaryEntryToSDKInfo(t *testing.T) {
	t.Parallel()

	key := Key{ProjectKey: "p", SessionID: "sess-1"}

	folded := FoldSessionSummary(nil, key, []StoreEntry{
		entryT(t, map[string]any{
			"type":        "user",
			"timestamp":   "2024-01-01T00:00:00Z",
			"customTitle": "Title",
			"gitBranch":   "main",
			"message":     map[string]any{"content": "first prompt here"},
		}),
	})
	folded.Mtime = 1234

	info := summaryEntryToSDKInfo(folded, "/proj")
	if info == nil {
		t.Fatal("expected info")
	}

	if info.Summary != "Title" {
		t.Errorf("summary = %q, want Title (customTitle wins)", info.Summary)
	}

	if info.GitBranch == nil || *info.GitBranch != "main" {
		t.Errorf("git_branch mismatch: %v", info.GitBranch)
	}

	if info.LastModified != 1234 {
		t.Errorf("last_modified = %d, want 1234", info.LastModified)
	}

	if info.FileSize != nil {
		t.Errorf("file_size should be nil for store path")
	}
}

func entryT(t *testing.T, m map[string]any) StoreEntry {
	t.Helper()

	return entry(t, m)
}
