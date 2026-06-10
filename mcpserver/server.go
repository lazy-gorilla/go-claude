package mcpserver

import "encoding/json"

// ServerConfig is the sealed union of MCP server configurations passed to
// ClaudeAgentOptions.McpServers. Consume via a type switch on the concrete
// pointer types. Values match the Python SDK ServerConfig union.
type ServerConfig interface{ isMcpServerConfig() }

// StdioServerConfig launches an MCP server as a subprocess communicating
// over stdin/stdout. Type field is optional for backwards compatibility with
// the Python SDK.
type StdioServerConfig struct {
	// Type is the optional discriminator; omit or set to "stdio".
	Type string `json:"type,omitempty"`

	// Command is the executable to run.
	Command string `json:"command"`

	// Args is the list of arguments passed to the command.
	Args []string `json:"args,omitempty"`

	// Env is a map of additional environment variables for the subprocess.
	Env map[string]string `json:"env,omitempty"`
}

// SSEServerConfig connects to a remote MCP server via Server-Sent Events.
type SSEServerConfig struct {
	// Type must be "sse".
	Type string `json:"type"`

	// URL is the SSE endpoint.
	URL string `json:"url"`

	// Headers are HTTP headers sent with every request.
	Headers map[string]string `json:"headers,omitempty"`
}

// HTTPServerConfig connects to a remote MCP server via HTTP (streamable).
type HTTPServerConfig struct {
	// Type must be "http".
	Type string `json:"type"`

	// URL is the HTTP endpoint.
	URL string `json:"url"`

	// Headers are HTTP headers sent with every request.
	Headers map[string]string `json:"headers,omitempty"`
}

// SDKServerConfig registers an in-process SDK MCP server. The CLI
// communicates with it via the mcp_message control-request subtype; no
// subprocess is spawned.
type SDKServerConfig struct {
	// Type must be "sdk".
	Type string `json:"type"`

	// Name is the server name reported during the MCP initialize handshake.
	Name string `json:"name"`

	// Version is the server version reported during the MCP initialize
	// handshake.
	Version string `json:"version"`

	// Tools is the ordered list of tool definitions this server exposes.
	Tools []*SdkMcpTool `json:"-"`
}

func (*StdioServerConfig) isMcpServerConfig() {}
func (*SSEServerConfig) isMcpServerConfig()   {}
func (*HTTPServerConfig) isMcpServerConfig()  {}
func (*SDKServerConfig) isMcpServerConfig()   {}

// CreateSdkMcpServer is the constructor function mirroring Python's
// create_sdk_mcp_server(name, version, tools). It returns a ready-to-use
// SDKServerConfig whose Type is always "sdk".
func CreateSdkMcpServer(name, version string, tools []*SdkMcpTool) *SDKServerConfig {
	return &SDKServerConfig{
		Type:    "sdk",
		Name:    name,
		Version: version,
		Tools:   tools,
	}
}

// toolIndex returns a map from tool name to *SdkMcpTool for O(1) dispatch.
func (s *SDKServerConfig) toolIndex() map[string]*SdkMcpTool {
	idx := make(map[string]*SdkMcpTool, len(s.Tools))
	for _, t := range s.Tools {
		idx[t.Name] = t
	}

	return idx
}

// defaultInputSchema is the minimal valid JSON Schema substituted for tools
// defined without one: the MCP spec requires inputSchema on every tool, so
// tools/list must never omit it.
const defaultInputSchema = `{"type":"object"}`

// toolsListResult builds the JSON-RPC tools/list result body. Every entry
// carries inputSchema (defaulted for schema-less tools) per the MCP spec.
func (s *SDKServerConfig) toolsListResult() (json.RawMessage, error) {
	type toolWire struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		InputSchema json.RawMessage `json:"inputSchema"`
	}

	items := make([]toolWire, 0, len(s.Tools))
	for _, t := range s.Tools {
		schema := t.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(defaultInputSchema)
		}

		items = append(items, toolWire{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}

	type result struct {
		Tools []toolWire `json:"tools"`
	}

	return json.Marshal(result{Tools: items})
}
