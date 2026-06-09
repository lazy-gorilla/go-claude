package conversation

import (
	"encoding/json"

	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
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

// Is reports whether target is the shared SDK error sentinel (errs.ErrClaudeSDK).
func (e *MessageParseError) Is(target error) bool {
	return target == errs.ErrClaudeSDK
}
