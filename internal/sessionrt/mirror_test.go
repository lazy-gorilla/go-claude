package sessionrt

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func TestMirrorBatcherConcurrentFlushPreservesStoreOrder(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	// Eager mode schedules a background flush per Enqueue; the explicit Flush
	// loop below races those flushes. Store-append order must still match
	// enqueue order — a flush that detaches after another but appends first
	// would corrupt the mirrored transcript.
	b := NewTranscriptMirrorBatcher(store, projects, nil, FlushEager)
	fp := filepath.Join(projects, "proj", "sess.jsonl")

	const n = 500

	done := make(chan struct{})

	go func() {
		defer close(done)

		for i := 0; i < n; i++ {
			b.Flush(ctx)
		}
	}()

	for i := 0; i < n; i++ {
		b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": fmt.Sprintf("u%04d", i)})})
	}

	<-done
	b.Close(ctx)

	loaded, _ := store.Load(ctx, Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != n {
		t.Fatalf("expected %d entries, got %d", n, len(loaded))
	}

	for i, raw := range loaded {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal entry %d: %v", i, err)
		}

		if want := fmt.Sprintf("u%04d", i); m["uuid"] != want {
			t.Fatalf("store order diverged from enqueue order at %d: got %v, want %s", i, m["uuid"], want)
		}
	}
}

func TestMirrorBatcherReportsUnmappablePath(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewInMemorySessionStore()
	projects := "/cfg/projects"

	var (
		mu      sync.Mutex
		gotKeys []*Key
		gotMsgs []string
	)

	onErr := func(_ context.Context, key *Key, message string) {
		mu.Lock()
		defer mu.Unlock()

		gotKeys = append(gotKeys, key)
		gotMsgs = append(gotMsgs, message)
	}

	b := NewTranscriptMirrorBatcher(store, projects, onErr, FlushBatched)

	bad := "/elsewhere/orphan.jsonl" // outside projectsDir — no Key
	good := filepath.Join(projects, "proj", "sess.jsonl")
	b.Enqueue(bad, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u1"})})
	b.Enqueue(good, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u2"})})
	b.Flush(ctx)

	mu.Lock()
	defer mu.Unlock()

	if len(gotMsgs) != 1 {
		t.Fatalf("expected 1 error callback for the unmappable path, got %d: %v", len(gotMsgs), gotMsgs)
	}

	if gotKeys[0] != nil {
		t.Errorf("unmappable-path callback key = %+v, want nil", gotKeys[0])
	}

	if !strings.Contains(gotMsgs[0], bad) {
		t.Errorf("error message %q does not name the unmappable path %q", gotMsgs[0], bad)
	}

	// The drop is non-fatal: the mappable batch in the same flush still lands.
	loaded, _ := store.Load(ctx, Key{ProjectKey: "proj", SessionID: "sess"})
	if len(loaded) != 1 {
		t.Errorf("mappable batch should still flush, got %d entries", len(loaded))
	}
}

// failingStore rejects every Append with a non-timeout error and counts
// attempts, for exercising the retry/backoff path.
type failingStore struct {
	calls atomic.Int32
}

func (s *failingStore) Append(context.Context, Key, []StoreEntry) error {
	s.calls.Add(1)

	return fmt.Errorf("backend down")
}

func (s *failingStore) Load(context.Context, Key) ([]StoreEntry, error) { return nil, nil }

func TestMirrorBatcherRetryAbortsOnContextCancel(t *testing.T) {
	t.Parallel()

	store := &failingStore{}
	projects := "/cfg/projects"

	var (
		mu   sync.Mutex
		msgs []string
	)

	onErr := func(_ context.Context, _ *Key, message string) {
		mu.Lock()
		defer mu.Unlock()

		msgs = append(msgs, message)
	}

	b := NewTranscriptMirrorBatcher(store, projects, onErr, FlushBatched)
	fp := filepath.Join(projects, "proj", "sess.jsonl")
	b.Enqueue(fp, []StoreEntry{entry(t, map[string]any{"type": "user", "uuid": "u1"})})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()

	b.Flush(ctx)

	// The pre-fix loop slept ~1s of backoff after cancellation; the fix bails
	// out of the first backoff immediately.
	if elapsed := time.Since(start); elapsed >= 500*time.Millisecond {
		t.Errorf("Flush with cancelled context took %v, want prompt bail-out", elapsed)
	}

	if got := store.calls.Load(); got != 1 {
		t.Errorf("Append attempts = %d, want 1 (no retries after cancellation)", got)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(msgs) != 1 || !strings.Contains(msgs[0], context.Canceled.Error()) {
		t.Errorf("error callback = %v, want one message containing %q", msgs, context.Canceled.Error())
	}
}
