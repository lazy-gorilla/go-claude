package transport

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
)

// syncBuffer is a concurrency-safe line accumulator for captured stderr. The
// stderr-draining goroutine writes lines while the read loop may read the joined
// text when building a ProcessError.
type syncBuffer struct {
	mu    sync.Mutex
	lines []string
}

// WriteLine appends one stderr line.
func (b *syncBuffer) WriteLine(line string) {
	b.mu.Lock()
	b.lines = append(b.lines, line)
	b.mu.Unlock()
}

// String returns the accumulated lines joined by newlines.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return strings.Join(b.lines, "\n")
}

// asExitError reports whether err (or a wrapped cause) is an *exec.ExitError,
// storing it in target on success.
func asExitError(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}
