package session

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
)

const fixSessionID = "550e8400-e29b-41d4-a716-446655440000"

func TestRenameSessionViaStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	if err := RenameSessionViaStore(ctx, store, fixSessionID, "  New Title  ", "/dir"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	pk := ProjectKeyForDirectory("/dir")

	loaded, _ := store.Load(ctx, Key{ProjectKey: pk, SessionID: fixSessionID})
	if len(loaded) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(loaded))
	}

	var m map[string]any
	_ = json.Unmarshal(loaded[0], &m)

	if m["customTitle"] != "New Title" {
		t.Errorf("customTitle = %v, want trimmed 'New Title'", m["customTitle"])
	}
}

func TestRenameSessionViaStoreRejectsEmpty(t *testing.T) {
	t.Parallel()

	err := RenameSessionViaStore(context.Background(), NewInMemorySessionStore(), fixSessionID, "   ", "/dir")
	if err == nil || !errors.Is(err, errs.ErrClaudeSDK) {
		t.Errorf("expected ErrClaudeSDK for empty title, got %v", err)
	}
}

func TestTagSessionViaStoreClear(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	if err := TagSessionViaStore(ctx, store, fixSessionID, "", true, "/dir"); err != nil {
		t.Fatalf("tag clear: %v", err)
	}

	pk := ProjectKeyForDirectory("/dir")
	loaded, _ := store.Load(ctx, Key{ProjectKey: pk, SessionID: fixSessionID})

	var m map[string]any
	_ = json.Unmarshal(loaded[0], &m)

	if m["tag"] != "" {
		t.Errorf("cleared tag should be empty string, got %v", m["tag"])
	}
}

func TestDeleteSessionViaStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	pk := ProjectKeyForDirectory("/dir")
	key := Key{ProjectKey: pk, SessionID: fixSessionID}

	_ = store.Append(ctx, key, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u"})})

	if err := DeleteSessionViaStore(ctx, store, fixSessionID, "/dir"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if loaded, _ := store.Load(ctx, key); loaded != nil {
		t.Errorf("expected session deleted, got %v", loaded)
	}
}

func TestForkSessionViaStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	pk := ProjectKeyForDirectory("/dir")
	src := Key{ProjectKey: pk, SessionID: fixSessionID}

	_ = store.Append(ctx, src, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": "m1", "sessionId": fixSessionID, "message": map[string]any{"content": "hi"}}),
		entry(t, map[string]any{"type": "assistant", "uuid": "m2", "parentUuid": "m1", "sessionId": fixSessionID}),
	})

	res, err := ForkSessionViaStore(ctx, store, fixSessionID, "/dir", "", "")
	if err != nil {
		t.Fatalf("fork: %v", err)
	}

	if res.SessionID == "" || res.SessionID == fixSessionID {
		t.Fatalf("fork should produce a fresh session id, got %q", res.SessionID)
	}

	forked, _ := store.Load(ctx, Key{ProjectKey: pk, SessionID: res.SessionID})
	// 2 transcript lines + 1 custom-title trailer.
	if len(forked) != 3 {
		t.Fatalf("forked entries = %d, want 3", len(forked))
	}

	var first map[string]any
	_ = json.Unmarshal(forked[0], &first)

	if first["uuid"] == "m1" {
		t.Errorf("fork must remap uuids; got original m1")
	}

	if first["sessionId"] != res.SessionID {
		t.Errorf("fork must rewrite sessionId, got %v", first["sessionId"])
	}

	forkedFrom, _ := first["forkedFrom"].(map[string]any)
	if forkedFrom["sessionId"] != fixSessionID || forkedFrom["messageUuid"] != "m1" {
		t.Errorf("forkedFrom mismatch: %v", first["forkedFrom"])
	}
}

func TestForkSessionViaStoreUpTo(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	pk := ProjectKeyForDirectory("/dir")
	src := Key{ProjectKey: pk, SessionID: fixSessionID}

	cut := "660e8400-e29b-41d4-a716-446655440001"
	_ = store.Append(ctx, src, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": cut, "sessionId": fixSessionID}),
		entry(t, map[string]any{"type": "assistant", "uuid": "later", "parentUuid": cut, "sessionId": fixSessionID}),
	})

	res, err := ForkSessionViaStore(ctx, store, fixSessionID, "/dir", cut, "My Fork")
	if err != nil {
		t.Fatalf("fork: %v", err)
	}

	forked, _ := store.Load(ctx, Key{ProjectKey: pk, SessionID: res.SessionID})
	// Only the cut entry (1) + custom-title trailer (1).
	if len(forked) != 2 {
		t.Fatalf("up-to fork entries = %d, want 2", len(forked))
	}

	var title map[string]any
	_ = json.Unmarshal(forked[len(forked)-1], &title)

	if title["customTitle"] != "My Fork" {
		t.Errorf("explicit title not used: %v", title["customTitle"])
	}
}

func TestSanitizeUnicodeStripsZeroWidth(t *testing.T) {
	t.Parallel()

	// "a" + zero-width space (U+200B) + "b" + BOM (U+FEFF) + "c".
	in := "a" + string(rune(0x200b)) + "b" + string(rune(0xfeff)) + "c"

	got := sanitizeUnicode(in)
	if got != "abc" {
		t.Errorf("sanitizeUnicode(%q) = %q, want abc", in, got)
	}
}
