package conversation

import "encoding/json"

// DeferredToolUse describes a tool call deferred for later resolution.
type DeferredToolUse struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// Usage is the aggregate token accounting for a turn. The wire form is the
// Anthropic API usage object (snake_case keys). Fields the SDK does not model
// (e.g. server_tool_use, service_tier) remain available in
// ResultMessage.RawUsage.
type Usage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

// ModelUsage is one per-model accounting entry. NOTE: the CLI emits these
// values in camelCase with a different field set than the top-level usage
// object — the two shapes are deliberately separate types.
type ModelUsage struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	WebSearchRequests        int     `json:"webSearchRequests"`
	CostUSD                  float64 `json:"costUSD"`
	ContextWindow            int     `json:"contextWindow"`
}

// ResultMessage is the terminal frame of a turn. Optional fields are pointers
// or raw values so an absent field is distinguishable from a zero value.
//
// Usage and ModelUsage are decoded leniently: an unrecognized wire shape
// leaves the typed fields zero while RawUsage/RawModelUsage keep the original
// bytes, so CLI format changes degrade instead of failing the parse.
type ResultMessage struct {
	Subtype           string                `json:"subtype"`
	DurationMs        int                   `json:"duration_ms"`
	DurationAPIMs     int                   `json:"duration_api_ms"`
	IsError           bool                  `json:"is_error"`
	NumTurns          int                   `json:"num_turns"`
	SessionID         string                `json:"session_id"`
	StopReason        *string               `json:"stop_reason"`
	TotalCostUSD      *float64              `json:"total_cost_usd"`
	Usage             Usage                 `json:"-"`
	ModelUsage        map[string]ModelUsage `json:"-"`
	RawUsage          json.RawMessage       `json:"usage"`
	RawModelUsage     json.RawMessage       `json:"modelUsage"`
	PermissionDenials json.RawMessage       `json:"permission_denials"`
	Result            *string               `json:"result"`
	StructuredOutput  json.RawMessage       `json:"structured_output"`
	DeferredToolUse   *DeferredToolUse      `json:"deferred_tool_use"`
	Errors            json.RawMessage       `json:"errors"`
	APIErrorStatus    json.RawMessage       `json:"api_error_status"`
	UUID              *string               `json:"uuid"`
}

// Err returns nil for a successful turn and a *TurnError carrying the full
// result when IsError is set, letting callers treat completed-but-failed turns
// as ordinary Go errors:
//
//	res, err := stream.Final()
//	if err != nil { ... } // *TurnError for a failed turn; res still non-nil
func (r *ResultMessage) Err() error {
	if !r.IsError {
		return nil
	}

	return &TurnError{Result: r}
}

// UnmarshalJSON decodes the wire frame, then best-effort populates the typed
// Usage/ModelUsage from the captured raw bytes. Typed-decode failures are not
// errors: the raw fields remain authoritative.
func (r *ResultMessage) UnmarshalJSON(b []byte) error {
	type plain ResultMessage

	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}

	*r = ResultMessage(p)

	if len(r.RawUsage) > 0 {
		if err := json.Unmarshal(r.RawUsage, &r.Usage); err != nil {
			r.Usage = Usage{}
		}
	}

	if len(r.RawModelUsage) > 0 {
		if err := json.Unmarshal(r.RawModelUsage, &r.ModelUsage); err != nil {
			// A failed decode can leave a partially-filled map; discard it so
			// callers never see junk entries.
			r.ModelUsage = nil
		}
	}

	return nil
}
