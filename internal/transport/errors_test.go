package transport

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
)

func TestErrorsReportSDKSentinel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
	}{
		{"cli-not-found", &ErrCLINotFound{Msg: "x"}},
		{"cli-connection", &ErrCLIConnection{Msg: "x"}},
		{"process", &ProcessError{Msg: "x", ExitCode: 1}},
		{"json-decode", &CLIJSONDecodeError{Line: "x", Err: io.ErrShortBuffer}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if !errors.Is(tc.err, errs.ErrClaudeSDK) {
				t.Fatalf("%T is not errs.ErrClaudeSDK", tc.err)
			}
		})
	}
}

func TestErrCLINotFoundMessageWithPath(t *testing.T) {
	t.Parallel()

	e := &ErrCLINotFound{Msg: "Claude Code not found at", Path: "/no/claude"}
	if got, want := e.Error(), "Claude Code not found at: /no/claude"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestProcessErrorMessageIncludesCodeAndStderr(t *testing.T) {
	t.Parallel()

	e := &ProcessError{Msg: "command failed", ExitCode: 2, Stderr: "boom"}
	msg := e.Error()
	if !strings.Contains(msg, "exit code: 2") {
		t.Fatalf("Error() = %q, missing exit code", msg)
	}

	if !strings.Contains(msg, "boom") {
		t.Fatalf("Error() = %q, missing stderr", msg)
	}
}

func TestCLIJSONDecodeErrorUnwrapAndTruncate(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 250)
	e := &CLIJSONDecodeError{Line: long, Err: io.ErrShortBuffer}

	if !errors.Is(e, io.ErrShortBuffer) {
		t.Fatal("expected wrapped io.ErrShortBuffer via Unwrap")
	}

	if got := e.Error(); len(got) >= len(long) {
		t.Fatalf("Error() not truncated: len=%d", len(got))
	}
}

func TestErrCLIConnectionUnwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("cause")
	e := &ErrCLIConnection{Msg: "failed", Err: cause}

	if !errors.Is(e, cause) {
		t.Fatal("expected wrapped cause via Unwrap")
	}
}
