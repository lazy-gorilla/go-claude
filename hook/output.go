package hook

import "encoding/json"

// JSONOutput is the sealed return of a hook callback: either a synchronous
// directive or an async deferral.
type JSONOutput interface{ isHookOutput() }

// SyncHookJSONOutput is the immediate directive form. Pointer/empty fields are
// omitted so the CLI sees only what the hook set.
type SyncHookJSONOutput struct {
	Continue           *bool
	SuppressOutput     *bool
	StopReason         string
	Decision           string
	SystemMessage      string
	Reason             string
	HookSpecificOutput any
}

// AsyncHookJSONOutput defers the hook; the CLI continues and awaits a later
// result up to AsyncTimeout milliseconds.
type AsyncHookJSONOutput struct {
	AsyncTimeout *int
}

func (*SyncHookJSONOutput) isHookOutput()  {}
func (*AsyncHookJSONOutput) isHookOutput() {}

// MarshalJSON renders the sync directive with the CLI's camelCase keys.
func (o *SyncHookJSONOutput) MarshalJSON() ([]byte, error) {
	m := map[string]any{}
	if o.Continue != nil {
		m["continue"] = *o.Continue
	}

	if o.SuppressOutput != nil {
		m["suppressOutput"] = *o.SuppressOutput
	}

	if o.StopReason != "" {
		m["stopReason"] = o.StopReason
	}

	if o.Decision != "" {
		m["decision"] = o.Decision
	}

	if o.SystemMessage != "" {
		m["systemMessage"] = o.SystemMessage
	}

	if o.Reason != "" {
		m["reason"] = o.Reason
	}

	if o.HookSpecificOutput != nil {
		m["hookSpecificOutput"] = o.HookSpecificOutput
	}

	return json.Marshal(m)
}

// MarshalJSON renders the async deferral as {"async":true,...}.
func (o *AsyncHookJSONOutput) MarshalJSON() ([]byte, error) {
	m := map[string]any{"async": true}
	if o.AsyncTimeout != nil {
		m["asyncTimeout"] = *o.AsyncTimeout
	}

	return json.Marshal(m)
}

// PermissionDecision is a PreToolUse hook's verdict on the pending tool call.
// It is a defined type (string underlying) so untyped literals still assign,
// but misspelled decisions fail at compile time when the constants are used.
type PermissionDecision string

// Permission decision values.
const (
	PermissionAllow PermissionDecision = "allow"
	PermissionDeny  PermissionDecision = "deny"
	PermissionAsk   PermissionDecision = "ask"
)

// PreToolUseHookSpecificOutput is set on SyncHookJSONOutput.HookSpecificOutput
// for PreToolUse hooks to influence the permission decision.
type PreToolUseHookSpecificOutput struct {
	HookEventName            Event              `json:"hookEventName"`
	PermissionDecision       PermissionDecision `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string             `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             json.RawMessage    `json:"updatedInput,omitempty"`
	AdditionalContext        string             `json:"additionalContext,omitempty"`
}

// PostToolUseHookSpecificOutput replaces tool output after execution.
type PostToolUseHookSpecificOutput struct {
	HookEventName        Event           `json:"hookEventName"`
	AdditionalContext    string          `json:"additionalContext,omitempty"`
	UpdatedToolOutput    json.RawMessage `json:"updatedToolOutput,omitempty"`
	UpdatedMCPToolOutput json.RawMessage `json:"updatedMCPToolOutput,omitempty"`
}

// UserPromptSubmitHookSpecificOutput is set on
// SyncHookJSONOutput.HookSpecificOutput for UserPromptSubmit hooks to inject
// additional context alongside the user's prompt.
type UserPromptSubmitHookSpecificOutput struct {
	HookEventName     Event  `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}
