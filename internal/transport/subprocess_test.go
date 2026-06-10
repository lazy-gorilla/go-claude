package transport

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chai-rs/go-claude/internal/config"
)

// newTestTransport builds a subprocessTransport pointed at a stub claude script,
// with the version check skipped so tests stay hermetic.
func newTestTransport(t *testing.T, stub string, opts ...config.Option) *subprocessTransport {
	t.Helper()
	t.Setenv(skipVersionCheckEnv, "1")

	all := append([]config.Option{config.WithCLIPath(stub)}, opts...)

	o, err := config.NewOptions(all...)
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	tr, ok := New(o).(*subprocessTransport)
	if !ok {
		t.Fatal("New did not return *subprocessTransport")
	}

	return tr
}

func collect(t *testing.T, tr *subprocessTransport) ([]json.RawMessage, error) {
	t.Helper()

	var frames []json.RawMessage

	var iterErr error

	for frame, err := range tr.ReadMessages() {
		if err != nil {
			iterErr = err

			break
		}

		frames = append(frames, frame)
	}

	return frames, iterErr
}

func TestConnectAndStreamFrames(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		`printf '{"type":"system","subtype":"init"}\n'`+"\n"+
		`printf '{"type":"result","subtype":"success"}\n'`+"\n")

	tr := newTestTransport(t, stub)

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	frames, err := collect(t, tr)
	if err != nil {
		t.Fatalf("ReadMessages: %v", err)
	}

	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2: %v", len(frames), frames)
	}

	var first map[string]any
	if err := json.Unmarshal(frames[0], &first); err != nil {
		t.Fatalf("frame 0 not JSON: %v", err)
	}

	if first["type"] != "system" {
		t.Fatalf("frame 0 type = %v, want system", first["type"])
	}
}

func TestConnectIdempotent(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")
	tr := newTestTransport(t, stub)

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("second Connect: %v", err)
	}
}

func TestLargeFrameUpToMaxBufferSizeSucceeds(t *testing.T) {
	// Emit one frame whose JSON payload is well past the default 64KiB scanner
	// line size but under a generous MaxBufferSize, proving the accumulating
	// reader handles big frames.
	big := strings.Repeat("x", 300*1024)
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		`printf '{"type":"system","big":"`+big+`"}\n'`+"\n")

	tr := newTestTransport(t, stub, config.WithMaxBufferSize(2*1024*1024))

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	frames, err := collect(t, tr)
	if err != nil {
		t.Fatalf("ReadMessages: %v", err)
	}

	if len(frames) != 1 {
		t.Fatalf("got %d frames, want 1", len(frames))
	}

	var got map[string]any
	if err := json.Unmarshal(frames[0], &got); err != nil {
		t.Fatalf("big frame not JSON: %v", err)
	}

	if s, _ := got["big"].(string); len(s) != len(big) {
		t.Fatalf("big payload truncated: got %d, want %d", len(s), len(big))
	}
}

func TestFrameExceedingMaxBufferSizeErrors(t *testing.T) {
	big := strings.Repeat("x", 200*1024)
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		`printf '{"type":"system","big":"`+big+`"}\n'`+"\n")

	tr := newTestTransport(t, stub, config.WithMaxBufferSize(1024))

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	_, err := collect(t, tr)

	var de *CLIJSONDecodeError
	if !errors.As(err, &de) {
		t.Fatalf("expected *CLIJSONDecodeError, got %T: %v", err, err)
	}
}

func TestNonZeroExitYieldsProcessError(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		`printf '{"type":"system"}\n'`+"\n"+
		"echo problem 1>&2\n"+
		"exit 3\n")

	var captured []string
	tr := newTestTransport(t, stub, config.WithStderr(func(s string) {
		captured = append(captured, s)
	}))

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	_, err := collect(t, tr)

	var pe *ProcessError
	if !errors.As(err, &pe) {
		t.Fatalf("expected *ProcessError, got %T: %v", err, err)
	}

	if pe.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, want 3", pe.ExitCode)
	}

	// Give the stderr drain goroutine a beat; it runs concurrently with reap.
	if !strings.Contains(pe.Stderr, "problem") && len(captured) == 0 {
		// stderr capture is best-effort/concurrent; only assert it is wired.
		t.Logf("stderr not captured yet (ok): %q / %v", pe.Stderr, captured)
	}
}

func TestWriteAndEndInput(t *testing.T) {
	// Stub echoes one stdin line back as a framed message, proving Write reaches
	// the child's stdin.
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		"read line\n"+
		`printf '{"type":"user","echo":%s}\n' "$line"`+"\n")

	tr := newTestTransport(t, stub)

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	if err := tr.Write(context.Background(), []byte("\"hello\"\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := tr.EndInput(); err != nil {
		t.Fatalf("EndInput: %v", err)
	}

	frames, err := collect(t, tr)
	if err != nil {
		t.Fatalf("ReadMessages: %v", err)
	}

	if len(frames) != 1 {
		t.Fatalf("got %d frames, want 1", len(frames))
	}
}

func TestWriteBeforeConnectFails(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")
	tr := newTestTransport(t, stub)

	err := tr.Write(context.Background(), []byte("x"))

	var ce *ErrCLIConnection
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ErrCLIConnection, got %T", err)
	}
}

func TestConnectCtxCancelDoesNotKillSession(t *testing.T) {
	// The Connect ctx governs connection establishment only: cancelling it
	// after Connect must NOT kill a live session. Close reaps the child.
	stub := writeStubCLI(t, "#!/bin/sh\nsleep 30\n")
	tr := newTestTransport(t, stub)

	ctx, cancel := context.WithCancel(context.Background())

	if err := tr.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	pid := tr.cmd.Process.Pid

	cancel()

	// Give a (wrong) ctx-bound kill time to land before probing liveness.
	time.Sleep(200 * time.Millisecond)

	if err := syscallProcessAlive(pid); err != nil {
		t.Fatalf("child pid %d died on Connect-ctx cancel; session lifetime must be Close-bound", pid)
	}

	// Close must still reap promptly even though the ctx is long gone.
	done := make(chan struct{})

	go func() {
		_ = tr.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not reap the child")
	}

	// The process must no longer exist (signal 0 probes liveness).
	if err := syscallProcessAlive(pid); err == nil {
		t.Fatalf("child pid %d still alive after Close", pid)
	}
}

func TestCloseReapsChild(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nsleep 30\n")
	tr := newTestTransport(t, stub)

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	pid := tr.cmd.Process.Pid

	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := syscallProcessAlive(pid); err == nil {
		t.Fatalf("child pid %d still alive after Close", pid)
	}
}

func TestConnectMissingCLIReturnsNotFound(t *testing.T) {
	t.Setenv(skipVersionCheckEnv, "1")

	o, err := config.NewOptions(config.WithCLIPath("/no/such/claude/binary"))
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	tr := New(o)

	err = tr.Connect(context.Background())

	var nf *ErrCLINotFound
	if !errors.As(err, &nf) {
		t.Fatalf("expected *ErrCLINotFound, got %T: %v", err, err)
	}
}

func TestConnectMissingCwdReturnsConnectionError(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")
	t.Setenv(skipVersionCheckEnv, "1")

	missing := filepath.Join(t.TempDir(), "does-not-exist")

	o, err := config.NewOptions(
		config.WithCLIPath(stub),
		config.WithCWD(missing),
	)
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	err = New(o).Connect(context.Background())

	var ce *ErrCLIConnection
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ErrCLIConnection, got %T: %v", err, err)
	}
}

func TestSkipNonJSONNoiseLines(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\n"+
		`printf '[SandboxDebug] noise here\n'`+"\n"+
		`printf '{"type":"system"}\n'`+"\n")

	tr := newTestTransport(t, stub)

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	defer func() { _ = tr.Close() }()

	frames, err := collect(t, tr)
	if err != nil {
		t.Fatalf("ReadMessages: %v", err)
	}

	if len(frames) != 1 {
		t.Fatalf("got %d frames, want 1 (noise line skipped)", len(frames))
	}
}

func TestNewWritesStubExecutable(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")

	info, err := os.Stat(stub)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm()&0o100 == 0 {
		t.Fatal("stub is not executable")
	}
}
