package control

import (
	"github.com/lazy-gorilla/go-claude/sdkerr"
	"github.com/lazy-gorilla/go-claude/transport"
)

// ProtocolError is the control-protocol failure type. It lives in sdkerr so
// the public errors surface never references an internal package; this alias
// keeps the engine's many construction sites unchanged.
type ProtocolError = sdkerr.ProtocolError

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
