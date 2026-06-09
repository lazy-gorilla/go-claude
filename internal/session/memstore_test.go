package session

import (
	"context"
	"encoding/json"
	"testing"
)

func entry(t *testing.T, m map[string]any) StoreEntry {
	t.Helper()

	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal entry: %v", err)
	}

	return b
}

func TestInMemoryStoreAppendLoadRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	key := Key{ProjectKey: "proj", SessionID: "sess"}

	e1 := entry(t, map[string]any{"type": "user", "uuid": "u1"})
	e2 := entry(t, map[string]any{"type": "assistant", "uuid": "a1"})

	if err := store.Append(ctx, key, []StoreEntry{e1}); err != nil {
		t.Fatalf("append: %v", err)
	}

	if err := store.Append(ctx, key, []StoreEntry{e2}); err != nil {
		t.Fatalf("append: %v", err)
	}

	loaded, err := store.Load(ctx, key)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if len(loaded) != 2 {
		t.Fatalf("loaded %d entries, want 2", len(loaded))
	}

	if string(loaded[0]) != string(e1) || string(loaded[1]) != string(e2) {
		t.Errorf("round-trip mismatch: %s %s", loaded[0], loaded[1])
	}
}

func TestInMemoryStoreLoadMissingReturnsNil(t *testing.T) {
	t.Parallel()

	store := NewInMemorySessionStore()

	loaded, err := store.Load(context.Background(), Key{ProjectKey: "p", SessionID: "missing"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if loaded != nil {
		t.Errorf("expected nil for missing key, got %v", loaded)
	}
}

func TestInMemoryStoreListSessionsMainOnly(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	sub := "subagents/agent-x"
	_ = store.Append(ctx, Key{ProjectKey: "p", SessionID: "s1"}, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u"})})
	_ = store.Append(ctx, Key{ProjectKey: "p", SessionID: "s1", Subpath: &sub}, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u2"})})

	list, err := store.ListSessions(ctx, "p")
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(list) != 1 || list[0].SessionID != "s1" {
		t.Errorf("ListSessions = %+v, want only main s1", list)
	}

	if list[0].Mtime <= 0 {
		t.Errorf("expected positive mtime, got %d", list[0].Mtime)
	}
}

func TestInMemoryStoreMtimeMonotonic(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	var prev int64
	for i := 0; i < 5; i++ {
		_ = store.Append(ctx, Key{ProjectKey: "p", SessionID: "s"}, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u"})})

		list, _ := store.ListSessions(ctx, "p")
		if list[0].Mtime <= prev {
			t.Fatalf("mtime not strictly increasing: %d <= %d", list[0].Mtime, prev)
		}

		prev = list[0].Mtime
	}
}

func TestInMemoryStoreDeleteCascadesSubkeys(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	main := Key{ProjectKey: "p", SessionID: "s1"}
	sub := "subagents/agent-x"
	subKey := Key{ProjectKey: "p", SessionID: "s1", Subpath: &sub}

	_ = store.Append(ctx, main, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u"})})
	_ = store.Append(ctx, subKey, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u2"})})

	if err := store.Delete(ctx, main); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if loaded, _ := store.Load(ctx, subKey); loaded != nil {
		t.Errorf("expected subkey cascade-deleted, got %v", loaded)
	}
}

func TestInMemoryStoreListSubkeys(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	sub := "subagents/agent-x"
	_ = store.Append(ctx, Key{ProjectKey: "p", SessionID: "s1", Subpath: &sub}, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u"})})

	subkeys, err := store.ListSubkeys(ctx, ListSubkeysKey{ProjectKey: "p", SessionID: "s1"})
	if err != nil {
		t.Fatalf("list subkeys: %v", err)
	}

	if len(subkeys) != 1 || subkeys[0] != sub {
		t.Errorf("ListSubkeys = %v, want [%s]", subkeys, sub)
	}
}

func TestInMemoryStoreSummarySidecar(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()

	_ = store.Append(ctx, Key{ProjectKey: "p", SessionID: "s1"}, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": "u1", "timestamp": "2024-01-01T00:00:00Z", "message": map[string]any{"content": "hello world"}}),
	})

	summaries, err := store.ListSessionSummaries(ctx, "p")
	if err != nil {
		t.Fatalf("summaries: %v", err)
	}

	if len(summaries) != 1 {
		t.Fatalf("got %d summaries, want 1", len(summaries))
	}

	if summaries[0].Mtime <= 0 {
		t.Errorf("summary mtime not stamped: %d", summaries[0].Mtime)
	}

	if summaries[0].Data["first_prompt"] != "hello world" {
		t.Errorf("first_prompt = %v, want 'hello world'", summaries[0].Data["first_prompt"])
	}
}

// compile-time assertions that the in-memory store satisfies every capability.
var (
	_ Store               = (*InMemorySessionStore)(nil)
	_ ListableStore       = (*InMemorySessionStore)(nil)
	_ SummarizableStore   = (*InMemorySessionStore)(nil)
	_ DeletableStore      = (*InMemorySessionStore)(nil)
	_ SubkeyListableStore = (*InMemorySessionStore)(nil)
)
