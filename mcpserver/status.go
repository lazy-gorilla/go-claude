package mcpserver

// ServerConnectionStatus is the current connection state of an MCP server.
// Values are the exact wire literals the CLI emits.
type ServerConnectionStatus = string

const (
	// StatusConnected means the MCP server handshake completed successfully.
	StatusConnected ServerConnectionStatus = "connected"

	// StatusFailed means the server failed to start or connect.
	StatusFailed ServerConnectionStatus = "failed"

	// StatusNeedsAuth means the server requires user authentication.
	StatusNeedsAuth ServerConnectionStatus = "needs-auth"

	// StatusPending means the server is still starting up.
	StatusPending ServerConnectionStatus = "pending"

	// StatusDisabled means the server has been disabled by the user.
	StatusDisabled ServerConnectionStatus = "disabled"
)

// ServerInfo carries the server name and version received during the MCP
// initialize handshake. Only present when the server is connected.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ToolAnnotations holds optional semantic annotations for an MCP tool.
// Wire format uses camelCase, matching the CLI JSON output.
type ToolAnnotations struct {
	ReadOnly    bool `json:"readOnly,omitempty"`
	Destructive bool `json:"destructive,omitempty"`
	OpenWorld   bool `json:"openWorld,omitempty"`
}

// ToolInfo describes a single tool reported by an MCP server in a status
// response.
type ToolInfo struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

// ServerStatus is the per-server entry inside a StatusResponse. It
// mirrors the Python SDK's ServerStatus TypedDict with camelCase wire keys.
type ServerStatus struct {
	// Name is the server name as configured.
	Name string `json:"name"`

	// Status is the current connection status.
	Status ServerConnectionStatus `json:"status"`

	// ServerInfo is available when status is "connected".
	ServerInfo *ServerInfo `json:"serverInfo,omitempty"`

	// Error holds an error message when status is "failed".
	Error string `json:"error,omitempty"`

	// Config holds the server configuration. Use json.RawMessage so the
	// varied config shapes (stdio/sse/http/sdk) are preserved verbatim.
	Config interface{} `json:"config,omitempty"`

	// Scope is the configuration scope (project, user, local, etc.).
	Scope string `json:"scope,omitempty"`

	// Tools lists the tools exposed by this server (available when connected).
	Tools []ToolInfo `json:"tools,omitempty"`
}

// StatusResponse is the top-level response from the mcp_status control
// request. It wraps the server list under the "mcpServers" key, matching the
// CLI wire format and the Python SDK's StatusResponse TypedDict.
type StatusResponse struct {
	McpServers []ServerStatus `json:"mcpServers"`
}
