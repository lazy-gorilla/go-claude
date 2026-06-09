package conversation

import "encoding/json"

// DeferredToolUse describes a tool call deferred for later resolution.
type DeferredToolUse struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ResultMessage is the terminal frame of a turn. Optional fields are pointers
// or raw values so an absent field is distinguishable from a zero value.
type ResultMessage struct {
	Subtype           string           `json:"subtype"`
	DurationMs        int              `json:"duration_ms"`
	DurationAPIMs     int              `json:"duration_api_ms"`
	IsError           bool             `json:"is_error"`
	NumTurns          int              `json:"num_turns"`
	SessionID         string           `json:"session_id"`
	StopReason        *string          `json:"stop_reason"`
	TotalCostUSD      *float64         `json:"total_cost_usd"`
	Usage             json.RawMessage  `json:"usage"`
	ModelUsage        json.RawMessage  `json:"modelUsage"`
	PermissionDenials json.RawMessage  `json:"permission_denials"`
	Result            *string          `json:"result"`
	StructuredOutput  json.RawMessage  `json:"structured_output"`
	DeferredToolUse   *DeferredToolUse `json:"deferred_tool_use"`
	Errors            json.RawMessage  `json:"errors"`
	APIErrorStatus    json.RawMessage  `json:"api_error_status"`
	UUID              *string          `json:"uuid"`
}
