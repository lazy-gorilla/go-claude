// Package hook owns the lifecycle-hook subscription and dispatch model: the
// Event set, the Matcher subscription, the Callback signature, and
// the per-event input/output shapes. It is a self-contained vocabulary
// package (stdlib only).
package hook

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Event is a lifecycle event name. Values are the exact CLI event names. It is
// a defined type (not a string alias) so misspelled event names fail at
// compile time when the constants below are used.
type Event string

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
// are decoded on demand from Raw — via Typed for the sealed per-event union,
// or via Decode for caller-supplied shapes; HookEventName routes which shape
// applies. Raw stays authoritative for fields the typed structs do not carry.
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
// invocation; otherwise it is a tool-name glob (e.g. "Write|Edit"). Use
// MatchTool and MatchAll to build the Matcher field without temporaries.
type Matcher struct {
	Matcher *string
	Hooks   []Callback
	Timeout *time.Duration
}

// MatchTool builds a Matcher pattern from tool names, pipe-joined into the
// CLI's glob syntax: MatchTool("Write", "Edit") yields "Write|Edit". Names may
// themselves contain glob characters (e.g. "mcp__*").
func MatchTool(names ...string) *string {
	pattern := strings.Join(names, "|")

	return &pattern
}

// MatchAll returns the nil matcher, which matches every invocation of the
// subscribed event.
func MatchAll() *string { return nil }
