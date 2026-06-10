// Package mcp implements in-process SDK MCP servers and the JSON-RPC 2.0
// dispatch layer that bridges CLI control-protocol mcp_message frames to
// registered tool handlers. It mirrors the Python SDK's SdkMcpTool /
// create_sdk_mcp_server / _handle_sdk_mcp_request surface.
package mcpserver

import (
	"context"
	"encoding/json"
)

// ToolResult is the value returned by a tool handler. Content holds the
// response items (text, image, etc.) in their raw JSON form; IsError
// signals that the invocation itself failed (not a Go error — the handler
// ran, but reported a domain failure).
type ToolResult struct {
	// Content is a slice of MCP content items. Each item must be a
	// JSON-serializable value (e.g. map[string]any{"type":"text","text":"…"}).
	Content []any `json:"content"`

	// IsError, when true, causes the "isError" field to appear in the
	// JSON-RPC result, matching the Python SDK's "isError" wire key.
	IsError bool `json:"-"`
}

// MarshalJSON emits {content:[…], isError:true} only when IsError is set,
// matching the Python SDK wire format. A nil Content renders as an empty
// array, never null — the MCP wire format requires content to be an array.
func (r *ToolResult) MarshalJSON() ([]byte, error) {
	type plain struct {
		Content []any `json:"content"`
		IsError bool  `json:"isError,omitempty"`
	}

	content := r.Content
	if content == nil {
		content = []any{}
	}

	return json.Marshal(plain{Content: content, IsError: r.IsError})
}

// SdkMcpTool is the definition of a single in-process MCP tool. It mirrors
// Python's SdkMcpTool dataclass: name, description, input_schema, handler.
type SdkMcpTool struct {
	// Name is the unique tool identifier the CLI uses in tools/call requests.
	Name string

	// Description is a human-readable explanation surfaced to the model.
	Description string

	// InputSchema is the JSON Schema for the tool's arguments. Use
	// json.RawMessage so any valid schema literal can be supplied without
	// an intermediate struct.
	InputSchema json.RawMessage

	// Handler is called when the CLI invokes this tool. ctx carries
	// cancellation; args is the raw JSON object from the tools/call params.
	Handler func(ctx context.Context, args json.RawMessage) (*ToolResult, error)
}

// ToolOption is a functional option for NewTool.
type ToolOption func(*SdkMcpTool) error

// WithDescription sets the tool description.
func WithDescription(d string) ToolOption {
	return func(t *SdkMcpTool) error {
		t.Description = d
		return nil
	}
}

// WithInputSchema sets the JSON Schema. schema must be valid JSON.
func WithInputSchema(schema json.RawMessage) ToolOption {
	return func(t *SdkMcpTool) error {
		t.InputSchema = schema
		return nil
	}
}

// NewTool constructs a SdkMcpTool from a name and handler, applying any
// supplied options.
func NewTool(
	name string,
	handler func(ctx context.Context, args json.RawMessage) (*ToolResult, error),
	opts ...ToolOption,
) (*SdkMcpTool, error) {
	t := &SdkMcpTool{Name: name, Handler: handler}
	for _, o := range opts {
		if err := o(t); err != nil {
			return nil, err
		}
	}

	return t, nil
}
