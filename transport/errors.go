// Package transport owns the subprocess boundary to the claude CLI: locating
// the binary, building its argv and environment, spawning it under a process
// group, streaming its NDJSON stdout as raw frames, and reaping it on close or
// context cancellation. It is the outermost bounded context, depending inward on
// config (for ToFlags/Options) and errs (for the error vocabulary).
package transport

import (
	"strconv"

	"github.com/lazy-gorilla/go-claude/sdkerr"
)

// ErrCLINotFound is reported when the claude CLI cannot be located on PATH, via
// CLAUDE_CLI_PATH, in the known install locations, or at an explicit override.
// It mirrors Python's CLINotFoundError.
type ErrCLINotFound struct {
	// Msg is the human-readable diagnostic, including install instructions.
	Msg string
	// Path is the explicit path that failed to resolve, if any.
	Path string
}

func (e *ErrCLINotFound) Error() string {
	if e.Path != "" {
		return e.Msg + ": " + e.Path
	}

	return e.Msg
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *ErrCLINotFound) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}

// ErrCLIConnection is reported when the subprocess cannot be started or the
// transport is used while not ready (mirrors Python's CLIConnectionError).
type ErrCLIConnection struct {
	// Msg is the human-readable diagnostic.
	Msg string
	// Err is an optional wrapped cause (exec failure, stdin write error).
	Err error
}

func (e *ErrCLIConnection) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}

	return e.Msg
}

func (e *ErrCLIConnection) Unwrap() error {
	return e.Err
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *ErrCLIConnection) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}

// ProcessError is reported when the CLI subprocess exits non-zero. It carries
// the exit code and any captured stderr, mirroring Python's ProcessError.
type ProcessError struct {
	// Msg is the base message (e.g. "command failed").
	Msg string
	// ExitCode is the subprocess exit status.
	ExitCode int
	// Stderr is the captured stderr text, if available.
	Stderr string
}

func (e *ProcessError) Error() string {
	msg := e.Msg + " (exit code: " + strconv.Itoa(e.ExitCode) + ")"
	if e.Stderr != "" {
		msg += "\nError output: " + e.Stderr
	}

	return msg
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *ProcessError) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}

// CLIJSONDecodeError is reported when a single CLI stdout frame cannot be
// decoded as JSON even after buffering up to MaxBufferSize bytes. It mirrors
// Python's CLIJSONDecodeError.
type CLIJSONDecodeError struct {
	// Line is the offending (possibly truncated) buffer contents.
	Line string
	// Err is the wrapped decode/size cause.
	Err error
}

func (e *CLIJSONDecodeError) Error() string {
	line := e.Line
	if len(line) > 100 {
		line = line[:100]
	}

	return "failed to decode JSON: " + line + "..."
}

func (e *CLIJSONDecodeError) Unwrap() error {
	return e.Err
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *CLIJSONDecodeError) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}
