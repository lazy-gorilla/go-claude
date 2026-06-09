// Package control implements the bidirectional control protocol the SDK speaks
// with the claude CLI over a transport.Transport. The Engine multiplexes one
// stdout stream into four lanes — control responses (correlated to outbound
// requests), inbound control requests (permission, hook, and MCP callbacks),
// control cancellations, and ordinary conversation messages — while peeling
// transcript_mirror frames off to a session batcher. It mirrors the Python
// SDK's Query class. It depends inward on transport, config, conversation,
// permission, hook, mcp, session, and errs.
package control

import "encoding/json"

// Wire message type literals on the top-level "type" field of every frame the
// CLI emits or the SDK sends.
const (
	typeControlRequest       = "control_request"
	typeControlResponse      = "control_response"
	typeControlCancelRequest = "control_cancel_request"
	typeTranscriptMirror     = "transcript_mirror"
	typeResult               = "result"
	typeSystem               = "system"
)

// Control request subtypes. These are the "subtype" of the inner request object
// for both outbound requests (SDK→CLI) and inbound requests (CLI→SDK).
const (
	subtypeInitialize        = "initialize"
	subtypeInterrupt         = "interrupt"
	subtypeSetPermissionMode = "set_permission_mode"
	subtypeSetModel          = "set_model"
	subtypeCanUseTool        = "can_use_tool"
	subtypeHookCallback      = "hook_callback"
	subtypeMcpMessage        = "mcp_message"
	subtypeMcpStatus         = "mcp_status"
	subtypeMcpReconnect      = "mcp_reconnect"
	subtypeMcpToggle         = "mcp_toggle"
	subtypeGetContextUsage   = "get_context_usage"
	subtypeGetServerInfo     = "get_server_info"
	subtypeStopTask          = "stop_task"
	subtypeRewindFiles       = "rewind_files"
)

// Control response subtypes on the inner response object.
const (
	respSubtypeSuccess = "success"
	respSubtypeError   = "error"
)

// controlRequestEnvelope is one outbound control_request frame: a unique
// request_id plus an opaque request body whose "subtype" routes the CLI.
type controlRequestEnvelope struct {
	Type      string         `json:"type"`
	RequestID string         `json:"request_id"`
	Request   map[string]any `json:"request"`
}

// controlResponseEnvelope is one control_response frame. For outbound requests
// the CLI sends this back; for inbound requests the SDK sends it. Response is
// present on success; Error on failure.
type controlResponseEnvelope struct {
	Type     string          `json:"type"`
	Response controlResponse `json:"response"`
}

// controlResponse is the inner response object correlated by RequestID.
type controlResponse struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Response  json.RawMessage `json:"response,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// inboundControlRequest is one inbound control_request frame from the CLI. The
// Request body's "subtype" selects the handler; the remaining keys are decoded
// per subtype.
type inboundControlRequest struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"`
	Request   json.RawMessage `json:"request"`
}

// canUseToolRequest is the inbound can_use_tool request body.
type canUseToolRequest struct {
	Subtype               string          `json:"subtype"`
	ToolName              string          `json:"tool_name"`
	Input                 json.RawMessage `json:"input"`
	PermissionSuggestions json.RawMessage `json:"permission_suggestions"`
	ToolUseID             string          `json:"tool_use_id"`
	AgentID               string          `json:"agent_id"`
	BlockedPath           string          `json:"blocked_path"`
	DecisionReason        string          `json:"decision_reason"`
	Title                 string          `json:"title"`
	DisplayName           string          `json:"display_name"`
	Description           string          `json:"description"`
}

// hookCallbackRequest is the inbound hook_callback request body.
type hookCallbackRequest struct {
	Subtype    string          `json:"subtype"`
	CallbackID string          `json:"callback_id"`
	Input      json.RawMessage `json:"input"`
	ToolUseID  *string         `json:"tool_use_id"`
}

// mcpMessageRequest is the inbound mcp_message request body. Message is a
// JSON-RPC envelope routed to the named SDK MCP server.
type mcpMessageRequest struct {
	Subtype    string          `json:"subtype"`
	ServerName string          `json:"server_name"`
	Message    json.RawMessage `json:"message"`
}

// subtypeEnvelope peeks the "subtype" of an inbound request body.
type subtypeEnvelope struct {
	Subtype string `json:"subtype"`
}

// typeEnvelope peeks the top-level "type" of any frame.
type typeEnvelope struct {
	Type string `json:"type"`
}

// transcriptMirrorFrame is the SessionStore write-path frame peeled off stdout.
type transcriptMirrorFrame struct {
	FilePath string            `json:"filePath"`
	Entries  []json.RawMessage `json:"entries"`
}

// resultFrame is the minimal shape the read loop needs from a result message to
// track the last error text and fire the first-result signal.
type resultFrame struct {
	IsError bool     `json:"is_error"`
	Subtype string   `json:"subtype"`
	Errors  []string `json:"errors"`
}
