// Package hook owns the lifecycle-hook subscription and dispatch model: the
// Event set, the Matcher subscription, the Callback signature, and
// the per-event input/output shapes. It depends only on the conversation
// vocabulary.
package hook

import (
	"context"
	"encoding/json"
	"time"
)

// Event is a lifecycle event name. Values are the exact CLI event names.
type Event = string

// Hook event values (the exact CLI event names).
const (
	PreToolUse         Event = "PreToolUse"
	PostToolUse        Event = "PostToolUse"
	PostToolUseFailure Event = "PostToolUseFailure"
	UserPromptSubmit   Event = "UserPromptSubmit"
	Stop               Event = "Stop"
	SubagentStop       Event = "SubagentStop"
	PreCompact         Event = "PreCompact"
	Notification       Event = "Notification"
	SubagentStart      Event = "SubagentStart"
	PermissionRequest  Event = "PermissionRequest"
)

// Context carries hook invocation metadata. It is currently a placeholder
// (abort-signal support arrives via the context.Context argument) and exists so
// the callback signature stays stable as the protocol grows.
type Context struct{}

// Input is the payload delivered to a hook callback. Typed per-event fields
// are decoded on demand from Raw via Decode; HookEventName routes which shape
// applies.
type Input struct {
	HookEventName string
	SessionID     string
	Raw           json.RawMessage
}

// Decode unmarshals the raw hook payload into a per-event struct.
func (h Input) Decode(v any) error {
	return json.Unmarshal(h.Raw, v)
}

// Callback runs for a matched hook event and returns the directive the CLI
// should apply. toolUseID is non-nil for tool-scoped events.
type Callback func(
	ctx context.Context,
	input Input,
	toolUseID *string,
	hctx Context,
) (JSONOutput, error)

// Matcher subscribes callbacks to an event. A nil Matcher matches every
// invocation; otherwise it is a tool-name glob (e.g. "Write|Edit").
type Matcher struct {
	Matcher *string
	Hooks   []Callback
	Timeout *time.Duration
}
