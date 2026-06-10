package session

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Eager-flush thresholds for the transcript mirror batcher.
const (
	maxPendingEntries = 500
	maxPendingBytes   = 1 << 20 // 1 MiB
	sendTimeout       = 60 * time.Second
)

// mirrorAppendBackoff is the delay between mirror-append attempts. Its length is
// mirrorAppendMaxAttempts-1 (one delay between each pair of attempts).
var mirrorAppendBackoff = [...]time.Duration{200 * time.Millisecond, 800 * time.Millisecond}

const mirrorAppendMaxAttempts = 3

// MirrorErrorCallback is invoked when a mirror batch is dropped after retries.
// key is nil when the frame's filePath could not be mapped to a Key.
type MirrorErrorCallback func(ctx context.Context, key *Key, message string)

// FilePathToSessionKey derives a Key from an absolute transcript file
// path relative to projectsDir. It returns nil when filePath is not under
// projectsDir or has an unrecognized shape.
//
// Main transcripts:    <projectsDir>/<projectKey>/<sessionId>.jsonl
// Subagent transcripts: <projectsDir>/<projectKey>/<sessionId>/subagents/.../agent-<id>.jsonl
func FilePathToSessionKey(filePath, projectsDir string) *Key {
	rel, err := filepath.Rel(projectsDir, filePath)
	if err != nil {
		return nil
	}

	rel = filepath.ToSlash(rel)
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || rel == ".." {
		return nil
	}

	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return nil
	}

	projectKey := parts[0]
	second := parts[1]

	if len(parts) == 2 && strings.HasSuffix(second, ".jsonl") {
		return &Key{ProjectKey: projectKey, SessionID: strings.TrimSuffix(second, ".jsonl")}
	}

	if len(parts) >= 4 {
		subParts := append([]string(nil), parts[2:]...)
		last := subParts[len(subParts)-1]
		subParts[len(subParts)-1] = strings.TrimSuffix(last, ".jsonl")
		subpath := strings.Join(subParts, "/")

		return &Key{ProjectKey: projectKey, SessionID: second, Subpath: &subpath}
	}

	return nil
}

// mirrorEntry is one buffered transcript_mirror frame.
type mirrorEntry struct {
	filePath string
	entries  []StoreEntry
	bytes    int
}

// TranscriptMirrorBatcher accumulates transcript_mirror frames and flushes them
// to a Store. Enqueue is fire-and-forget; Flush and Close are
// synchronous. The pending queue is bounded — when it exceeds MaxPendingEntries
// or MaxPendingBytes an eager flush fires in the background so memory stays flat
// during long turns. Adapter failures are retried with backoff (timeouts are
// not retried) and never propagate — the local-disk transcript is already
// durable. A flush lock held across detach+append serializes racing flushes so
// store order always matches enqueue order.
type TranscriptMirrorBatcher struct {
	store       Store
	projectsDir string
	onError     MirrorErrorCallback
	sendTimeout time.Duration

	maxPendingEntries int
	maxPendingBytes   int

	mu             sync.Mutex // guards pending bookkeeping
	pending        []mirrorEntry
	pendingEntries int
	pendingBytes   int

	flushMu sync.Mutex // serializes detach+append so store order matches enqueue order
	flushWG sync.WaitGroup
}

// NewTranscriptMirrorBatcher builds a batcher for flushMode. FlushEager
// ("eager") zeroes the pending thresholds so every enqueued frame schedules a
// background flush; FlushBatched (default) keeps the 500-entry / 1 MiB defaults.
func NewTranscriptMirrorBatcher(store Store, projectsDir string, onError MirrorErrorCallback, flushMode StoreFlushMode) *TranscriptMirrorBatcher {
	entries, bytes := maxPendingEntries, maxPendingBytes
	if flushMode == FlushEager {
		entries, bytes = 0, 0
	}

	return &TranscriptMirrorBatcher{
		store:             store,
		projectsDir:       projectsDir,
		onError:           onError,
		sendTimeout:       sendTimeout,
		maxPendingEntries: entries,
		maxPendingBytes:   bytes,
	}
}

// Enqueue buffers a frame and schedules an eager background flush when the
// pending thresholds are exceeded.
func (b *TranscriptMirrorBatcher) Enqueue(filePath string, entries []StoreEntry) {
	size := approxSize(entries)

	b.mu.Lock()
	b.pending = append(b.pending, mirrorEntry{filePath: filePath, entries: entries, bytes: size})
	b.pendingEntries += len(entries)
	b.pendingBytes += size
	overflow := b.pendingEntries > b.maxPendingEntries || b.pendingBytes > b.maxPendingBytes
	b.mu.Unlock()

	if overflow {
		b.flushWG.Add(1)

		go func() {
			defer b.flushWG.Done()

			b.drainOnce(context.Background())
		}()
	}
}

// Flush flushes all pending entries, serialized after any in-flight eager
// flush.
func (b *TranscriptMirrorBatcher) Flush(ctx context.Context) {
	b.drainOnce(ctx)
}

// Close runs a final flush before teardown using a context detached from any
// cancellation (context.WithoutCancel) so the final batch still reaches the
// store when Close runs under a cancelled scope. It waits for in-flight eager
// flushes first and never panics.
func (b *TranscriptMirrorBatcher) Close(ctx context.Context) {
	b.flushWG.Wait()
	b.drainOnce(context.WithoutCancel(ctx))
}

// drainOnce detaches the pending buffer and sends it, all under the flush
// lock — detach and append must be atomic with respect to other flushes, or a
// racing flush could detach a later batch and append it first. b.mu is never
// held across the store call. Errors are reported after releasing the lock.
func (b *TranscriptMirrorBatcher) drainOnce(ctx context.Context) {
	b.flushMu.Lock()

	b.mu.Lock()
	items := b.pending
	b.pending = nil
	b.pendingEntries = 0
	b.pendingBytes = 0
	b.mu.Unlock()

	var errors []mirrorErr

	if len(items) > 0 {
		errors = b.doFlush(ctx, items)
	}
	b.flushMu.Unlock()

	if b.onError == nil {
		return
	}

	for _, e := range errors {
		b.onError(ctx, e.key, e.message)
	}
}

// mirrorErr is a dropped-batch report; key is nil when the frame's filePath
// could not be mapped to a Key.
type mirrorErr struct {
	key     *Key
	message string
}

// doFlush coalesces buffered frames by filePath (one append per file per
// flush) and sends each batch with bounded retry.
func (b *TranscriptMirrorBatcher) doFlush(ctx context.Context, items []mirrorEntry) []mirrorErr {
	order, byPath := coalesceByPath(items)

	var errors []mirrorErr

	for _, fp := range order {
		entries := byPath[fp]
		if len(entries) == 0 {
			continue
		}

		key := FilePathToSessionKey(fp, b.projectsDir)
		if key == nil {
			// Unmappable paths must surface — silently dropping the batch
			// would leave no diagnostic at all.
			errors = append(errors, mirrorErr{message: fmt.Sprintf(
				"transcript mirror: dropping batch of %d entries: file path %q cannot be mapped to a session key under %q",
				len(entries), fp, b.projectsDir)})

			continue
		}

		if err := b.sendWithRetry(ctx, *key, entries); err != nil {
			errors = append(errors, mirrorErr{key: key, message: err.Error()})
		}
	}

	return errors
}

// coalesceByPath groups entries by filePath, preserving first-seen path order
// and enqueue order within a path.
func coalesceByPath(items []mirrorEntry) ([]string, map[string][]StoreEntry) {
	var order []string

	byPath := map[string][]StoreEntry{}
	for _, item := range items {
		if _, seen := byPath[item.filePath]; !seen {
			order = append(order, item.filePath)
		}

		byPath[item.filePath] = append(byPath[item.filePath], item.entries...)
	}

	return order, byPath
}

// sendWithRetry attempts store.Append up to mirrorAppendMaxAttempts times with
// backoff. Timeouts (deadline exceeded) are not retried since the in-flight
// call may still land, and backoff is abandoned as soon as ctx is cancelled —
// there is no point waiting out a sleep for an attempt that cannot succeed.
// It returns the last error on total failure.
func (b *TranscriptMirrorBatcher) sendWithRetry(ctx context.Context, key Key, entries []StoreEntry) error {
	var lastErr error

	for attempt := 0; attempt < mirrorAppendMaxAttempts; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(mirrorAppendBackoff[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()

				return ctx.Err()
			case <-timer.C:
			}
		}

		attemptCtx, cancel := context.WithTimeout(ctx, b.sendTimeout)
		err := b.store.Append(attemptCtx, key, entries)

		cancel()

		if err == nil {
			return nil
		}

		lastErr = err

		if ctx.Err() == nil && attemptCtx.Err() == context.DeadlineExceeded {
			// Adapter timed out — do not retry (the call may still land).
			break
		}
	}

	return lastErr
}

// approxSize is a cheap wire-size estimate (one marshal of the batch).
func approxSize(entries []StoreEntry) int {
	b, err := json.Marshal(entries)
	if err != nil {
		return 0
	}

	return len(b)
}
