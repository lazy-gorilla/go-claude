package conversation

import (
	"encoding/json"

	"github.com/lazy-gorilla/go-claude/sdkerr"
)

// MessageParseError is raised when a known wire message type is malformed.
// Unknown message types are skipped (nil, nil), not reported as errors.
type MessageParseError struct {
	Msg  string
	Data json.RawMessage
}

func (e *MessageParseError) Error() string {
	return "message parse error: " + e.Msg
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *MessageParseError) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}

// TurnError reports a turn that completed but whose terminal ResultMessage
// carries IsError (e.g. budget exceeded, max turns, execution error). The full
// result is retained so cost, usage, and session fields stay inspectable.
type TurnError struct {
	Result *ResultMessage
}

func (e *TurnError) Error() string {
	return "claude: turn failed: " + failureText(e.Result)
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *TurnError) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
}

// failureText renders the most specific failure description a failed
// ResultMessage carries: the errors array, else the subtype, else a fallback.
func failureText(r *ResultMessage) string {
	if r == nil {
		return "unknown error"
	}

	if len(r.Errors) > 0 && string(r.Errors) != "null" {
		return string(r.Errors)
	}

	if r.Subtype != "" {
		return r.Subtype
	}

	return "unknown error"
}
