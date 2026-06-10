package subprocess

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// maxStderrBytes caps the captured stderr kept for ProcessError reporting at
// 1 MiB; a long-lived chatty session would otherwise grow the buffer without
// limit. The tail (newest output) is kept because ProcessError wants the most
// recent stderr — that is what explains an exit.
const maxStderrBytes = 1 << 20

// syncBuffer is a concurrency-safe line accumulator for captured stderr. The
// stderr-draining goroutine writes lines while the read loop may read the joined
// text when building a ProcessError.
type syncBuffer struct {
	mu      sync.Mutex
	lines   []string
	size    int // bytes retained, counting one join newline per line
	dropped int
}

// WriteLine appends one stderr line, evicting the oldest whole lines once the
// byte cap is exceeded. A single line larger than the cap is trimmed to its
// tail so retention is bounded unconditionally.
func (b *syncBuffer) WriteLine(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.lines = append(b.lines, line)
	b.size += len(line) + 1

	drop := 0
	for b.size > maxStderrBytes && drop < len(b.lines)-1 {
		b.size -= len(b.lines[drop]) + 1
		drop++
	}

	if drop > 0 {
		kept := copy(b.lines, b.lines[drop:])
		for i := kept; i < len(b.lines); i++ {
			b.lines[i] = "" // release evicted strings for GC
		}

		b.lines = b.lines[:kept]
		b.dropped += drop
	}

	if b.size > maxStderrBytes {
		last := b.lines[len(b.lines)-1]
		b.lines[len(b.lines)-1] = last[len(last)-(maxStderrBytes-1):]
		b.size = maxStderrBytes
	}
}

// String returns the accumulated lines joined by newlines, noting any lines
// evicted by the cap.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	text := strings.Join(b.lines, "\n")
	if b.dropped > 0 {
		text = "[" + strconv.Itoa(b.dropped) + " earlier stderr lines dropped]\n" + text
	}

	return text
}

// asExitError reports whether err (or a wrapped cause) is an *exec.ExitError,
// storing it in target on success.
func asExitError(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}
