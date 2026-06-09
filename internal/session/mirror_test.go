package session

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFilePathToSessionKey(t *testing.T) {
	t.Parallel()

	projects := "/cfg/projects"

	main := FilePathToSessionKey(filepath.Join(projects, "proj", "sess.jsonl"), projects)
	if main == nil || main.ProjectKey != "proj" || main.SessionID != "sess" || main.Subpath != nil {
		t.Errorf("main key = %+v", main)
	}

	subPath := filepath.Join(projects, "proj", "sess", "subagents", "agent-x.jsonl")

	sub := FilePathToSessionKey(subPath, projects)
	if sub == nil || sub.Subpath == nil || *sub.Subpath != "subagents/agent-x" {
		t.Errorf("sub key = %+v", sub)
	}

	if FilePathToSessionKey("/elsewhere/x.jsonl", projects) != nil {
		t.Errorf("out-of-tree path should yield nil key")
	}
}

func TestMirrorBatcherFlushOnThreshold(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	b := NewTranscriptMirrorBatcher(store, projects, nil, FlushBatched)
	b.maxPendingEntries = 2 // lower threshold to force eager flush

	fp := filepath.Join(projects, "proj", "sess.jsonl")
	b.Enqueue(fp, []StoreEntry{
		entry(t, map[string]any{"type": "user", "uuid": "u1"}),
		entry(t, map[string]any{"type": "user", "uuid": "u2"}),
		entry(t, map[string]any{"type": "user", "uuid": "u3"}),
	})

	// Wait for the background eager flush, then a final flush.
	b.Close(ctx)

	loaded, _ := store.Load(ctx, Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != 3 {
		t.Errorf("expected 3 entries flushed, got %d", len(loaded))
	}
}

func TestMirrorBatcherExplicitFlush(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	b := NewTranscriptMirrorBatcher(store, projects, nil, FlushBatched)

	fp := filepath.Join(projects, "proj", "sess.jsonl")
	b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u1"})})

	b.Flush(ctx)

	loaded, _ := store.Load(ctx, Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != 1 {
		t.Errorf("expected 1 entry after flush, got %d", len(loaded))
	}
}

func TestMirrorBatcherCoalescesByPath(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	b := NewTranscriptMirrorBatcher(store, projects, nil, FlushBatched)
	fp := filepath.Join(projects, "proj", "sess.jsonl")

	b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u1"})})
	b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u2"})})
	b.Close(ctx)

	loaded, _ := store.Load(ctx, Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != 2 {
		t.Errorf("expected 2 coalesced entries, got %d", len(loaded))
	}
}

func TestMirrorBatcherShieldedClose(t *testing.T) {
	t.Parallel()

	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	b := NewTranscriptMirrorBatcher(store, projects, nil, FlushBatched)
	fp := filepath.Join(projects, "proj", "sess.jsonl")
	b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u1"})})

	// Close with an already-cancelled context: the final flush is shielded via
	// context.WithoutCancel, so the entry must still land.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.Close(ctx)

	loaded, _ := store.Load(context.Background(), Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != 1 {
		t.Errorf("shielded close should flush despite cancellation, got %d entries", len(loaded))
	}
}
