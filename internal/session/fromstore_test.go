package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedSession(t *testing.T, store *InMemorySessionStore, dir, sessionID, prompt string) {
	t.Helper()

	pk := ProjectKeyForDirectory(dir)
	_ = store.Append(context.Background(), Key{ProjectKey: pk, SessionID: sessionID}, []StoreEntry{
		entry(t, map[string]any{
			"type":      "user",
			"uuid":      sessionID,
			"sessionId": sessionID,
			"timestamp": "2024-01-01T00:00:00Z",
			"message":   map[string]any{"content": prompt},
		}),
	})
}

func TestListSessionsFromStoreViaSummaries(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	dir := "/work"

	seedSession(t, store, dir, "550e8400-e29b-41d4-a716-446655440000", "first session")
	seedSession(t, store, dir, "660e8400-e29b-41d4-a716-446655440001", "second session")

	infos, err := ListSessionsFromStore(ctx, store, dir, nil, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(infos) != 2 {
		t.Fatalf("got %d sessions, want 2", len(infos))
	}

	// Sorted by LastModified descending; second seeded session has higher mtime.
	if infos[0].LastModified < infos[1].LastModified {
		t.Errorf("sessions not sorted desc by mtime")
	}
}

func TestGetSessionInfoFromStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	dir := "/work"
	sid := "550e8400-e29b-41d4-a716-446655440000"

	seedSession(t, store, dir, sid, "hello prompt")

	info, err := GetSessionInfoFromStore(ctx, store, sid, dir)
	if err != nil {
		t.Fatalf("get info: %v", err)
	}

	if info == nil || info.Summary != "hello prompt" {
		t.Errorf("info = %+v, want summary 'hello prompt'", info)
	}
}

func TestGetSessionInfoFromStoreInvalidUUID(t *testing.T) {
	t.Parallel()

	info, err := GetSessionInfoFromStore(context.Background(), NewInMemorySessionStore(), "nope", "/work")
	if err != nil || info != nil {
		t.Errorf("invalid uuid should yield (nil,nil), got (%v,%v)", info, err)
	}
}

func TestGetSessionMessagesFromStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	dir := "/work"
	sid := "550e8400-e29b-41d4-a716-446655440000"
	pk := ProjectKeyForDirectory(dir)

	_ = store.Append(ctx, Key{ProjectKey: pk, SessionID: sid}, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": "u1", "sessionId": sid, "message": map[string]any{"content": "hi"}}),
		entry(t, map[string]any{"type": "assistant", "uuid": "a1", "parentUuid": "u1", "sessionId": sid, "message": map[string]any{"content": "hello"}}),
	})

	msgs, err := GetSessionMessagesFromStore(ctx, store, sid, dir, nil, 0)
	if err != nil {
		t.Fatalf("messages: %v", err)
	}

	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}

	if msgs[0].Type != "user" || msgs[1].Type != "assistant" {
		t.Errorf("message order/types wrong: %+v", msgs)
	}
}

func TestListAndGetSubagentMessagesFromStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	dir := "/work"
	sid := "550e8400-e29b-41d4-a716-446655440000"
	pk := ProjectKeyForDirectory(dir)

	sub := "subagents/agent-abc"
	_ = store.Append(ctx, Key{ProjectKey: pk, SessionID: sid, Subpath: &sub}, []StoreEntry{
		entry(t, map[string]any{"type": "agent_metadata", "agentType": "researcher"}),
		entry(t, map[string]any{"type": "user", "uuid": "su1", "sessionId": sid, "message": map[string]any{"content": "sub prompt"}}),
	})

	ids, err := ListSubagentsFromStore(ctx, store, sid, dir)
	if err != nil {
		t.Fatalf("list subagents: %v", err)
	}

	if len(ids) != 1 || ids[0] != "abc" {
		t.Errorf("subagent ids = %v, want [abc]", ids)
	}

	msgs, err := GetSubagentMessagesFromStore(ctx, store, sid, "abc", dir, nil, 0)
	if err != nil {
		t.Fatalf("subagent messages: %v", err)
	}

	if len(msgs) != 1 {
		t.Errorf("subagent messages = %d, want 1 (agent_metadata dropped)", len(msgs))
	}
}

func TestMaterializeResumeRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	dir := t.TempDir() // a real dir so canonicalization succeeds
	sid := "550e8400-e29b-41d4-a716-446655440000"
	pk := ProjectKeyForDirectory(dir)

	_ = store.Append(ctx, Key{ProjectKey: pk, SessionID: sid}, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": "u1", "sessionId": sid}),
	})

	mat, err := Materialize(ctx, MaterializeOptions{
		Store:           store,
		Resume:          sid,
		Cwd:             dir,
		SourceConfigDir: t.TempDir(), // empty auth source — no creds to copy
	})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}

	if mat == nil {
		t.Fatal("expected materialization")
	}

	defer func() { _ = mat.Cleanup() }()

	if mat.ResumeSessionID != sid {
		t.Errorf("resume session id = %q, want %q", mat.ResumeSessionID, sid)
	}

	jsonlPath := filepath.Join(mat.ConfigDir, "projects", pk, sid+".jsonl")
	if _, err := os.Stat(jsonlPath); err != nil {
		t.Errorf("materialized jsonl missing: %v", err)
	}
}

func TestMaterializeRedactsRefreshToken(t *testing.T) {
	t.Parallel()

	dst := filepath.Join(t.TempDir(), ".credentials.json")
	creds := []byte(`{"claudeAiOauth":{"accessToken":"a","refreshToken":"secret"}}`)

	if err := writeRedactedCredentials(creds, dst); err != nil {
		t.Fatalf("redact: %v", err)
	}

	out, _ := os.ReadFile(dst)
	if strings.Contains(string(out), "refreshToken") {
		t.Errorf("refreshToken not redacted: %s", out)
	}

	if !strings.Contains(string(out), "accessToken") {
		t.Errorf("accessToken should be preserved: %s", out)
	}
}

func TestImportSessionToStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	projectsDir := t.TempDir()
	projDir := filepath.Join(projectsDir, "myproj")
	_ = os.MkdirAll(projDir, 0o755)

	sid := "550e8400-e29b-41d4-a716-446655440000"
	sessionFile := filepath.Join(projDir, sid+".jsonl")
	content := `{"type":"user","uuid":"u1"}` + "\n" + `{"type":"assistant","uuid":"a1"}` + "\n"

	if err := os.WriteFile(sessionFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	if err := ImportSessionToStore(ctx, store, sid, ImportOptions{SessionFile: sessionFile}); err != nil {
		t.Fatalf("import: %v", err)
	}

	loaded, _ := store.Load(ctx, Key{ProjectKey: "myproj", SessionID: sid})
	if len(loaded) != 2 {
		t.Errorf("imported %d entries, want 2", len(loaded))
	}
}

func TestIsSafeSubpath(t *testing.T) {
	t.Parallel()

	base := "/sessions/s1"

	cases := []struct {
		sub  string
		safe bool
	}{
		{"subagents/agent-x", true},
		{"", false},
		{"../escape", false},
		{"/abs", false},
		{"a/../../b", false},
	}
	for _, tc := range cases {
		if got := isSafeSubpath(tc.sub, base); got != tc.safe {
			t.Errorf("isSafeSubpath(%q) = %v, want %v", tc.sub, got, tc.safe)
		}
	}
}
