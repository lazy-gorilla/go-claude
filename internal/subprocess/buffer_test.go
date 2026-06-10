package subprocess

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// TestSyncBufferKeepsAllUnderCap confirms lines below the byte cap are
// retained verbatim, in order, with no drop note.
func TestSyncBufferKeepsAllUnderCap(t *testing.T) {
	b := &syncBuffer{}
	b.WriteLine("first")
	b.WriteLine("second")
	b.WriteLine("third")

	got := b.String()
	want := "first\nsecond\nthird"
	if got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

// TestSyncBufferCapsRetainedBytes confirms retention is bounded by
// maxStderrBytes and that the newest lines survive while the oldest are
// dropped — ProcessError wants the most recent stderr.
func TestSyncBufferCapsRetainedBytes(t *testing.T) {
	const (
		lineCount = 600
		padding   = 4096 // ~2.4 MiB total, well over the 1 MiB cap
	)

	b := &syncBuffer{}
	for i := 0; i < lineCount; i++ {
		b.WriteLine(fmt.Sprintf("line-%06d-", i) + strings.Repeat("x", padding))
	}

	got := b.String()
	// Allow slack for the join newlines and the drop-note prefix.
	if len(got) > maxStderrBytes+64 {
		t.Fatalf("retained %d bytes, want <= %d", len(got), maxStderrBytes+64)
	}

	if !strings.Contains(got, fmt.Sprintf("line-%06d-", lineCount-1)) {
		t.Error("newest line missing from retained stderr")
	}

	if strings.Contains(got, "line-000000-") {
		t.Error("oldest line still retained past the cap")
	}

	if !strings.Contains(got, "earlier stderr lines dropped") {
		t.Error("expected drop note for evicted lines")
	}
}

// TestSyncBufferOversizedSingleLine confirms a single line larger than the cap
// is trimmed to its tail so retention stays bounded.
func TestSyncBufferOversizedSingleLine(t *testing.T) {
	b := &syncBuffer{}
	b.WriteLine("early")
	b.WriteLine(strings.Repeat("y", 2*maxStderrBytes))

	got := b.String()
	if len(got) > maxStderrBytes+64 {
		t.Fatalf("retained %d bytes, want <= %d", len(got), maxStderrBytes+64)
	}

	if !strings.HasSuffix(got, strings.Repeat("y", 1024)) {
		t.Error("tail of oversized line not retained")
	}

	if strings.Contains(got, "early") {
		t.Error("older line retained alongside oversized line")
	}
}

// TestSyncBufferConcurrentWrites exercises WriteLine/String under the race
// detector.
func TestSyncBufferConcurrentWrites(t *testing.T) {
	b := &syncBuffer{}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				b.WriteLine(fmt.Sprintf("g%d-%d", g, i))
				_ = b.String()
			}
		}(g)
	}

	wg.Wait()

	if b.String() == "" {
		t.Fatal("expected retained stderr after concurrent writes")
	}
}
