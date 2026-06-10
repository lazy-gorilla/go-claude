package sessionrt

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entry builds one StoreEntry from a map. Copy of the session package's test
// helper (unexported there).
func entry(t *testing.T, m map[string]any) StoreEntry {
	t.Helper()

	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal entry: %v", err)
	}

	return b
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
