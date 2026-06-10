package permission

// ToolPermissionContext carries the metadata the CLI attaches to a can_use_tool
// request. Suggestions are ready-made "always allow" payloads for an
// allow-and-remember decision.
type ToolPermissionContext struct {
	Suggestions    []Update
	ToolUseID      string
	AgentID        string
	BlockedPath    string
	DecisionReason string
	Title          string
	DisplayName    string
	Description    string
}
