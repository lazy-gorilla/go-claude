package control

import (
	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
	"github.com/thanatorn/claude-agent-sdk-go/internal/transport"
)

// ProtocolError is reported when a control request fails: an error
// control_response from the CLI, a timeout, a cancelled context, an unknown
// inbound subtype, or a missing callback. It reports through errs.ErrClaudeSDK.
type ProtocolError struct {
	// Msg is the human-readable diagnostic.
	Msg string
	// Err is an optional wrapped cause (write failure, marshal error, ctx err).
	Err error
}

func (e *ProtocolError) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}

	return e.Msg
}

func (e *ProtocolError) Unwrap() error {
	return e.Err
}

// Is reports whether target is the shared SDK error sentinel (errs.ErrClaudeSDK).
func (e *ProtocolError) Is(target error) bool {
	return target == errs.ErrClaudeSDK
}

// ReplaceTerminalError rewrites the transport's trailing exit-code ProcessError
// with the structured error the CLI already reported via a result message. When
// the read loop recorded a result with is_error=true, the CLI exits non-zero on
// purpose (for shell consumers) and the resulting *transport.ProcessError
// carries no information beyond the exit code. This swaps it for the recorded
// error text, mirroring the TypeScript SDK's lastErrorResultText handling. Any
// other error (or a nil last error text) is returned unchanged.
func (e *Engine) ReplaceTerminalError(err error) error {
	if err == nil {
		return nil
	}

	if _, ok := err.(*transport.ProcessError); !ok {
		return err
	}

	e.lastErrMu.Lock()
	text := e.lastErrText
	e.lastErrMu.Unlock()

	if text == nil {
		return err
	}

	return &ProtocolError{
		Msg: "Claude Code returned an error result: " + *text,
	}
}
