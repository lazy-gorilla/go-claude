package session

import "github.com/thanatorn/claude-agent-sdk-go/internal/errs"

// ValidationError is reported for invalid option combinations detected before
// subprocess spawn (mirrors Python's ValueError from session-store validation).
type ValidationError struct {
	Msg string
}

func (e *ValidationError) Error() string {
	return e.Msg
}

// Is reports whether target is the shared SDK error sentinel (errs.ErrClaudeSDK).
func (e *ValidationError) Is(target error) bool {
	return target == errs.ErrClaudeSDK
}

// Error is the general session-layer error: invalid arguments, a
// missing source session, or a store/adapter call that failed or timed out
// during a session operation.
type Error struct {
	Msg string
	// Err is an optional wrapped cause (adapter error, timeout, I/O).
	Err error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}

	return e.Msg
}

func (e *Error) Unwrap() error {
	return e.Err
}

// Is reports whether target is the shared SDK error sentinel (errs.ErrClaudeSDK).
func (e *Error) Is(target error) bool {
	return target == errs.ErrClaudeSDK
}
