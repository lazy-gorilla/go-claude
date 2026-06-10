package hook

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrUnknownHookEvent is returned by Input.Typed when HookEventName names no
// known event. Input.Raw remains usable for manual decoding.
var ErrUnknownHookEvent = errors.New("unknown hook event")

// InputPayload is the sealed union of typed per-event hook inputs returned by
// Input.Typed. Every variant embeds InputBase.
type InputPayload interface{ isHookInput() }

// InputBase carries the fields common to every hook event payload.
type InputBase struct {
	// SessionID identifies the session the hook fired in.
	SessionID string `json:"session_id"`
	// TranscriptPath is the on-disk path of the session transcript.
	TranscriptPath string `json:"transcript_path"`
	// Cwd is the working directory the CLI is running in.
	Cwd string `json:"cwd"`
	// PermissionMode is the active permission mode, when the CLI reports one.
	PermissionMode *string `json:"permission_mode,omitempty"`
}

// PreToolUseHookInput is the PreToolUse payload: the tool call about to run.
type PreToolUseHookInput struct {
	InputBase

	// ToolName names the tool about to run.
	ToolName string `json:"tool_name"`
	// ToolInput is the tool's raw input JSON.
	ToolInput json.RawMessage `json:"tool_input"`
}

// PostToolUseHookInput is the PostToolUse payload: a completed tool call and
// its response.
type PostToolUseHookInput struct {
	InputBase

	// ToolName names the tool that ran.
	ToolName string `json:"tool_name"`
	// ToolInput is the tool's raw input JSON.
	ToolInput json.RawMessage `json:"tool_input"`
	// ToolResponse is the tool's raw response JSON.
	ToolResponse json.RawMessage `json:"tool_response"`
}

// PostToolUseFailureHookInput is the PostToolUseFailure payload: a tool call
// that errored, with the failure carried in ToolResponse.
type PostToolUseFailureHookInput struct {
	InputBase

	// ToolName names the tool that failed.
	ToolName string `json:"tool_name"`
	// ToolInput is the tool's raw input JSON.
	ToolInput json.RawMessage `json:"tool_input"`
	// ToolResponse is the raw failure response JSON.
	ToolResponse json.RawMessage `json:"tool_response"`
}

// UserPromptSubmitHookInput is the UserPromptSubmit payload: the prompt the
// user just submitted.
type UserPromptSubmitHookInput struct {
	InputBase

	// Prompt is the submitted prompt text.
	Prompt string `json:"prompt"`
}

// StopHookInput is the Stop payload, fired when the main agent finishes.
type StopHookInput struct {
	InputBase

	// StopHookActive reports whether a stop hook already continued the turn,
	// guarding against continuation loops.
	StopHookActive bool `json:"stop_hook_active"`
}

// SubagentStopHookInput is the SubagentStop payload, fired when a subagent
// finishes.
type SubagentStopHookInput struct {
	InputBase

	// StopHookActive reports whether a stop hook already continued the turn,
	// guarding against continuation loops.
	StopHookActive bool `json:"stop_hook_active"`
}

// PreCompactHookInput is the PreCompact payload, fired before transcript
// compaction.
type PreCompactHookInput struct {
	InputBase

	// Trigger is what initiated compaction: "manual" or "auto".
	Trigger string `json:"trigger"`
	// CustomInstructions is the user-supplied compaction guidance, if any.
	CustomInstructions string `json:"custom_instructions"`
}

// NotificationHookInput is the Notification payload: a message the CLI is
// surfacing to the user.
type NotificationHookInput struct {
	InputBase

	// Message is the notification body.
	Message string `json:"message"`
	// Title is the notification title, when set.
	Title string `json:"title"`
}

// SubagentStartHookInput is the SubagentStart payload, fired when a subagent
// begins.
type SubagentStartHookInput struct {
	InputBase

	// AgentID identifies the started subagent instance.
	AgentID string `json:"agent_id"`
	// AgentType names the subagent definition that was launched.
	AgentType string `json:"agent_type"`
}

// PermissionRequestHookInput is the PermissionRequest payload: a tool call
// awaiting a permission decision.
type PermissionRequestHookInput struct {
	InputBase

	// ToolName names the tool awaiting permission.
	ToolName string `json:"tool_name"`
	// ToolInput is the tool's raw input JSON.
	ToolInput json.RawMessage `json:"tool_input"`
	// PermissionSuggestions is the raw JSON of the CLI's suggested
	// permission updates.
	PermissionSuggestions json.RawMessage `json:"permission_suggestions"`
}

func (*PreToolUseHookInput) isHookInput()         {}
func (*PostToolUseHookInput) isHookInput()        {}
func (*PostToolUseFailureHookInput) isHookInput() {}
func (*UserPromptSubmitHookInput) isHookInput()   {}
func (*StopHookInput) isHookInput()               {}
func (*SubagentStopHookInput) isHookInput()       {}
func (*PreCompactHookInput) isHookInput()         {}
func (*NotificationHookInput) isHookInput()       {}
func (*SubagentStartHookInput) isHookInput()      {}
func (*PermissionRequestHookInput) isHookInput()  {}

// Typed decodes Raw into the per-event struct selected by HookEventName. An
// event name outside the known set returns an error wrapping
// ErrUnknownHookEvent; Raw stays usable via Decode either way.
func (h Input) Typed() (InputPayload, error) {
	var payload InputPayload

	switch Event(h.HookEventName) {
	case PreToolUse:
		payload = &PreToolUseHookInput{}
	case PostToolUse:
		payload = &PostToolUseHookInput{}
	case PostToolUseFailure:
		payload = &PostToolUseFailureHookInput{}
	case UserPromptSubmit:
		payload = &UserPromptSubmitHookInput{}
	case Stop:
		payload = &StopHookInput{}
	case SubagentStop:
		payload = &SubagentStopHookInput{}
	case PreCompact:
		payload = &PreCompactHookInput{}
	case Notification:
		payload = &NotificationHookInput{}
	case SubagentStart:
		payload = &SubagentStartHookInput{}
	case PermissionRequest:
		payload = &PermissionRequestHookInput{}
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownHookEvent, h.HookEventName)
	}

	if err := json.Unmarshal(h.Raw, payload); err != nil {
		return nil, err
	}

	return payload, nil
}
