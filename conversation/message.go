// Package conversation holds the wire vocabulary of the SDK: the Message and
// ContentBlock sealed unions and the parser that turns CLI NDJSON frames into
// them. It is an innermost bounded context and imports only internal/sdkerr.
package conversation

import "encoding/json"

// Message is the sealed union of top-level messages the CLI emits. Consume via
// a type switch on the concrete pointer types.
type Message interface{ isMessage() }

// UserMessage is a user turn. Exactly one of Content (array form) or Text
// (plain string form) is populated, matching Python's str | list[ContentBlock].
type UserMessage struct {
	Content         []ContentBlock
	Text            string
	ParentToolUseID *string
	SessionID       string
	UUID            string
}

// AssistantMessage is an assistant turn carrying content blocks.
type AssistantMessage struct {
	Content         []ContentBlock
	Model           string
	ParentToolUseID *string
	SessionID       string
	UUID            string
}

// SystemMessage is a system frame. Subtype re-routes interpretation; Data
// preserves the full raw payload for subtypes the SDK does not model.
type SystemMessage struct {
	Subtype   string
	SessionID string
	UUID      string
	Data      json.RawMessage
}

// StreamEvent is a partial-message update delivered when include_partial_messages
// is enabled. Event is the raw Anthropic streaming event.
type StreamEvent struct {
	UUID            string          `json:"uuid"`
	SessionID       string          `json:"session_id"`
	Event           json.RawMessage `json:"event"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
}

func (*UserMessage) isMessage()      {}
func (*AssistantMessage) isMessage() {}
func (*SystemMessage) isMessage()    {}
func (*ResultMessage) isMessage()    {}
func (*StreamEvent) isMessage()      {}
