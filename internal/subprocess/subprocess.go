package subprocess

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"iter"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	"github.com/chai-rs/go-claude/config"
)

// defaultMaxBufferSize bounds a single accumulated stdout frame (1 MiB),
// matching the Python SDK's _DEFAULT_MAX_BUFFER_SIZE.
const defaultMaxBufferSize = 1024 * 1024

// skipVersionCheckEnv disables the startup `claude -v` probe when set, matching
// the Python SDK's CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK guard.
const skipVersionCheckEnv = "CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK"

// subprocessTransport is the default Transport: it spawns the claude CLI under
// its own process group, streams its NDJSON stdout, forwards stdin writes, and
// reaps the child on Close or context cancellation.
type subprocessTransport struct {
	opts    *config.Options
	cliPath string
	cwd     string

	maxBufferSize int

	mu         sync.Mutex
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	ready      bool
	exitErr    error
	cancel     context.CancelFunc
	stderrBuf  *syncBuffer
	stderrDone chan struct{}

	// waitOnce serializes cmd.Wait() so the read-loop's reap() and Close() can
	// never call Wait() concurrently on the same *exec.Cmd. A double Wait
	// deadlocks the loser forever on the process's once-written ctxResult
	// channel, which previously hung Close() (and any deferred stream.Close()).
	waitOnce sync.Once
	waitErr  error
}

// waitProcess reaps the child exactly once, no matter how many goroutines call
// it. The first caller runs cmd.Wait(); every other caller observes the cached
// result. cmd is captured at Connect time so a concurrent Close() niling t.cmd
// cannot turn this into a nil dereference.
func (t *subprocessTransport) waitProcess(cmd *exec.Cmd) error {
	t.waitOnce.Do(func() { t.waitErr = cmd.Wait() })

	return t.waitErr
}

// New builds the default subprocess Transport from the resolved options. The CLI
// path is resolved lazily on Connect so construction never fails.
func New(opts *config.Options) Transport {
	maxBuf := defaultMaxBufferSize
	if opts.MaxBufferSize != nil {
		maxBuf = *opts.MaxBufferSize
	}

	return &subprocessTransport{
		opts:          opts,
		cwd:           opts.CWD,
		maxBufferSize: maxBuf,
	}
}

// Connect resolves the CLI, runs the (non-fatal) version check, and starts the
// subprocess under a new process group with piped stdio. It is idempotent.
func (t *subprocessTransport) Connect(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.cmd != nil {
		return nil
	}

	if err := t.resolveCLI(); err != nil {
		return err
	}

	if os.Getenv(skipVersionCheckEnv) == "" {
		if err := checkVersion(ctx, t.cliPath, t.opts.StrictVersionCheck); err != nil {
			return err
		}
	}

	return t.startProcess(ctx)
}

// resolveCLI sets t.cliPath from the override (or auto-resolution) once.
func (t *subprocessTransport) resolveCLI() error {
	if t.cliPath != "" {
		return nil
	}

	path, err := findCLI(t.opts.CLIPath)
	if err != nil {
		return err
	}

	t.cliPath = path

	return nil
}

// startProcess builds argv/env and launches the child, wiring stdin/stdout and
// the optional stderr reader. The child runs in its own process group (Setpgid)
// so cleanup can signal the whole group. The child context deliberately drops
// ctx's cancellation (keeping only its values): ctx governs connection
// establishment, not session lifetime — cancelling the context passed to
// Connect must not kill a session that is mid-conversation minutes later. The
// process is reaped via Close (or the registered cleanup), which calls cancel.
func (t *subprocessTransport) startProcess(ctx context.Context) error {
	argv := append([]string{t.cliPath}, t.opts.ToFlags()...)

	cctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	cmd := exec.CommandContext(cctx, argv[0], argv[1:]...)
	cmd.Env = buildEnv(t.opts, t.cwd)
	cmd.Dir = t.cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}

		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()

		return &ErrCLIConnection{Msg: "failed to open stdin", Err: err}
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()

		return &ErrCLIConnection{Msg: "failed to open stdout", Err: err}
	}

	t.attachStderr(cmd)

	if err := cmd.Start(); err != nil {
		cancel()

		return t.startError(err)
	}

	registerChild(cmd)

	t.cmd = cmd
	t.stdin = stdin
	t.stdout = stdout
	t.cancel = cancel
	t.ready = true

	return nil
}

// attachStderr wires a stderr pipe and a draining goroutine only when the caller
// registered a stderr callback, mirroring the Python SDK's conditional pipe.
func (t *subprocessTransport) attachStderr(cmd *exec.Cmd) {
	if t.opts.Stderr == nil {
		return
	}

	pipe, err := cmd.StderrPipe()
	if err != nil {
		return
	}

	t.stderrBuf = &syncBuffer{}
	t.stderrDone = make(chan struct{})

	go t.drainStderr(pipe)
}

// drainStderr reads stderr line by line, invoking the user callback per line
// (isolated so a panicking callback cannot kill the loop) and slog.Debug for
// diagnostics.
func (t *subprocessTransport) drainStderr(pipe io.ReadCloser) {
	defer close(t.stderrDone)

	scanner := bufio.NewScanner(pipe)
	scanner.Buffer(make([]byte, 0, 64*1024), t.maxBufferSize)

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r\n")
		if line == "" {
			continue
		}

		t.stderrBuf.WriteLine(line)
		t.invokeStderr(line)
	}
}

// invokeStderr calls the user stderr callback, recovering from any panic so one
// bad line never silences the rest of the session.
func (t *subprocessTransport) invokeStderr(line string) {
	defer func() {
		if r := recover(); r != nil {
			slog.Debug("stderr callback panicked; continuing", "panic", r)
		}
	}()

	if t.opts.Stderr != nil {
		t.opts.Stderr(line)
	}
}

// startError classifies a failed Start into the right SDK error: a missing cwd
// or CLI surfaces as connection/not-found, anything else as a generic
// connection failure (mirrors the Python SDK's FileNotFoundError branch).
func (t *subprocessTransport) startError(err error) error {
	if t.cwd != "" && !fileExists(t.cwd) && !dirExists(t.cwd) {
		e := &ErrCLIConnection{Msg: "working directory does not exist: " + t.cwd}
		t.exitErr = e

		return e
	}

	e := &ErrCLIConnection{Msg: "failed to start Claude Code", Err: err}
	t.exitErr = e

	return e
}

// Write sends one raw framed payload to stdin. The ready/exited checks happen
// under the lock, but the pipe write itself must not: a child that stops
// draining stdin would wedge this goroutine while it holds t.mu, and Close —
// which needs the lock to kill the process group and thereby unblock this very
// write — would deadlock behind it. A Write racing Close/EndInput instead gets
// a write-on-closed-pipe error, which is reported as a connection error.
func (t *subprocessTransport) Write(ctx context.Context, p []byte) error {
	if err := ctx.Err(); err != nil {
		return &ErrCLIConnection{Msg: "write cancelled", Err: err}
	}

	t.mu.Lock()
	stdin, ready, exitErr := t.stdin, t.ready, t.exitErr
	t.mu.Unlock()

	if !ready || stdin == nil {
		return &ErrCLIConnection{Msg: "transport is not ready for writing"}
	}

	if exitErr != nil {
		return &ErrCLIConnection{Msg: "cannot write to process that exited with error", Err: exitErr}
	}

	if _, err := stdin.Write(p); err != nil {
		werr := &ErrCLIConnection{Msg: "failed to write to process stdin", Err: err}

		t.mu.Lock()
		t.ready = false

		if t.exitErr == nil {
			t.exitErr = werr
		}
		t.mu.Unlock()

		return werr
	}

	return nil
}

// EndInput closes stdin, signaling end of input without tearing down the rest of
// the transport.
func (t *subprocessTransport) EndInput() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.stdin == nil {
		return nil
	}

	err := t.stdin.Close()
	t.stdin = nil

	return err
}

// ReadMessages streams decoded NDJSON frames from stdout. It buffers partial
// lines up to maxBufferSize (surfacing *CLIJSONDecodeError when exceeded), skips
// non-JSON noise lines when not mid-parse, and at EOF reaps the process —
// yielding *ProcessError on a non-zero exit.
func (t *subprocessTransport) ReadMessages() iter.Seq2[json.RawMessage, error] {
	return func(yield func(json.RawMessage, error) bool) {
		t.mu.Lock()
		stdout := t.stdout
		cmd := t.cmd
		t.mu.Unlock()

		if stdout == nil || cmd == nil {
			yield(nil, &ErrCLIConnection{Msg: "not connected"})

			return
		}

		if !t.streamFrames(stdout, yield) {
			return
		}

		t.reap(cmd, yield)
	}
}

// streamFrames reads stdout line by line, accumulating partial JSON until a
// frame parses, and yields each decoded object. It returns false when iteration
// should stop (consumer aborted or a fatal decode error was yielded).
func (t *subprocessTransport) streamFrames(
	stdout io.Reader,
	yield func(json.RawMessage, error) bool,
) bool {
	reader := bufio.NewReader(stdout)

	var buf []byte

	for {
		chunk, err := reader.ReadBytes('\n')
		if len(chunk) > 0 {
			cont, stop := t.consumeChunk(&buf, chunk, yield)
			if stop {
				return false
			}

			if !cont {
				return true
			}
		}

		if err != nil {
			return true
		}
	}
}

// consumeChunk folds one stdout chunk into the accumulation buffer, yielding any
// frames that complete. It returns (keepReading, stop): keepReading is false
// only when the consumer aborted mid-buffer; stop is true when a fatal error was
// yielded or the consumer aborted, ending iteration.
func (t *subprocessTransport) consumeChunk(
	buf *[]byte,
	chunk []byte,
	yield func(json.RawMessage, error) bool,
) (keepReading, stop bool) {
	for _, line := range bytes.Split(chunk, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}

		if len(*buf) == 0 && line[0] != '{' {
			slog.Debug("skipping non-JSON line from CLI stdout", "line", preview(line))

			continue
		}

		*buf = append(*buf, line...)

		if len(*buf) > t.maxBufferSize {
			t.yieldBufferOverflow(buf, yield)

			return false, true
		}

		frame, ok := decodeFrame(*buf)
		if !ok {
			continue
		}

		*buf = (*buf)[:0]

		if !yield(frame, nil) {
			return false, true
		}
	}

	return true, false
}

// yieldBufferOverflow records and yields the buffer-size-exceeded decode error.
func (t *subprocessTransport) yieldBufferOverflow(
	buf *[]byte,
	yield func(json.RawMessage, error) bool,
) {
	e := &CLIJSONDecodeError{
		Line: string(*buf),
		Err:  io.ErrShortBuffer,
	}

	t.mu.Lock()
	t.exitErr = e
	t.mu.Unlock()

	*buf = (*buf)[:0]

	yield(nil, e)
}

// reap waits for the process and yields *ProcessError on a non-zero exit. A
// context-cancellation kill is reported as a process error too.
func (t *subprocessTransport) reap(cmd *exec.Cmd, yield func(json.RawMessage, error) bool) {
	err := t.waitProcess(cmd)
	unregisterChild(cmd)

	code := exitCode(cmd, err)
	if code == 0 {
		return
	}

	pe := &ProcessError{
		Msg:      "command failed",
		ExitCode: code,
		Stderr:   t.stderrText(),
	}
	t.mu.Lock()
	t.exitErr = pe
	t.mu.Unlock()

	yield(nil, pe)
}

// stderrText returns the captured stderr text, or a placeholder when stderr was
// not piped. It waits for the drain goroutine to finish so the final lines —
// usually the ones explaining a non-zero exit — are not lost to the race
// between cmd.Wait closing the pipe and the scanner still reading it.
func (t *subprocessTransport) stderrText() string {
	if t.stderrBuf == nil {
		return "Check stderr output for details"
	}

	if t.stderrDone != nil {
		<-t.stderrDone
	}

	return t.stderrBuf.String()
}

// Close tears the transport down: it closes stdin, cancels the child context
// (which kills the process group on a hung child), reaps the process, and
// releases stream resources. It is safe to call multiple times.
func (t *subprocessTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.ready = false

	if t.cmd == nil {
		return nil
	}

	if t.stdin != nil {
		_ = t.stdin.Close()
		t.stdin = nil
	}

	if t.cancel != nil {
		t.cancel()
	}

	_ = t.waitProcess(t.cmd)
	unregisterChild(t.cmd)

	if t.stdout != nil {
		_ = t.stdout.Close()
		t.stdout = nil
	}

	t.cmd = nil
	t.exitErr = nil

	return nil
}

// dirExists reports whether path names an existing directory.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.IsDir()
}

// decodeFrame attempts to decode buf as one complete JSON value, returning the
// raw frame and true on success. A still-partial buffer returns false so the
// caller keeps accumulating.
func decodeFrame(buf []byte) (json.RawMessage, bool) {
	var probe json.RawMessage
	if err := json.Unmarshal(buf, &probe); err != nil {
		return nil, false
	}

	frame := make(json.RawMessage, len(buf))
	copy(frame, buf)

	return frame, true
}

// exitCode extracts the process exit code from Wait's result. A clean exit is 0;
// a signal/kill or other failure maps to the ExitError's code or -1.
func exitCode(cmd *exec.Cmd, err error) int {
	if err == nil {
		return 0
	}

	var ee *exec.ExitError
	if ok := asExitError(err, &ee); ok {
		return ee.ExitCode()
	}

	if cmd.ProcessState != nil {
		return cmd.ProcessState.ExitCode()
	}

	return -1
}

// preview truncates a noisy stdout line for debug logging.
func preview(line []byte) string {
	if len(line) > 200 {
		return string(line[:200])
	}

	return string(line)
}
