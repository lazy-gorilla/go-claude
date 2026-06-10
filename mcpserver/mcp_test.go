package mcpserver

import (
	"context"
	"encoding/json"
	"testing"
)

// echoHandler returns a ToolResult whose content echoes the raw args back as text.
func echoHandler(_ context.Context, args json.RawMessage) (*ToolResult, error) {
	return &ToolResult{
		Content: []any{map[string]any{"type": "text", "text": string(args)}},
	}, nil
}

// errorHandler is a handler that signals a domain error via IsError.
func errorHandler(_ context.Context, _ json.RawMessage) (*ToolResult, error) {
	return &ToolResult{
		Content: []any{map[string]any{"type": "text", "text": "something went wrong"}},
		IsError: true,
	}, nil
}

func buildServer(t *testing.T) *SDKServerConfig {
	t.Helper()

	echo, err := NewTool(
		"echo",
		echoHandler,
		WithDescription("Echoes arguments"),
		WithInputSchema(json.RawMessage(`{"type":"object","properties":{"msg":{"type":"string"}}}`)),
	)
	if err != nil {
		t.Fatalf("NewTool: %v", err)
	}

	errTool, err := NewTool("fail", errorHandler)
	if err != nil {
		t.Fatalf("NewTool fail: %v", err)
	}

	return CreateSdkMcpServer("test-server", "0.1.0", []*SdkMcpTool{echo, errTool})
}

// rpc is a helper that marshals a JSON-RPC request and calls Handle.
func rpc(
	t *testing.T,
	s *SDKServerConfig,
	id any,
	method string,
	params any,
) map[string]any {
	t.Helper()

	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		req["params"] = params
	}

	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	out, err := s.Handle(context.Background(), raw)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	var resp map[string]any
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	return resp
}

// TestInitialize verifies the MCP initialize handshake response.
func TestInitialize(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 1, "initialize", nil)

	if resp["error"] != nil {
		t.Fatalf("unexpected error: %v", resp["error"])
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object: %T", resp["result"])
	}

	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("protocolVersion = %v, want 2024-11-05", result["protocolVersion"])
	}

	info, ok := result["serverInfo"].(map[string]any)
	if !ok {
		t.Fatalf("serverInfo missing or wrong type")
	}

	if info["name"] != "test-server" {
		t.Errorf("serverInfo.name = %v, want test-server", info["name"])
	}

	if info["version"] != "0.1.0" {
		t.Errorf("serverInfo.version = %v, want 0.1.0", info["version"])
	}
}

// TestToolsList verifies the tools/list response contains registered tools.
func TestToolsList(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 2, "tools/list", nil)

	if resp["error"] != nil {
		t.Fatalf("unexpected error: %v", resp["error"])
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object")
	}

	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("tools is not an array: %T", result["tools"])
	}

	if len(tools) != 2 {
		t.Fatalf("len(tools) = %d, want 2", len(tools))
	}

	first, ok := tools[0].(map[string]any)
	if !ok {
		t.Fatalf("first tool is not object")
	}

	if first["name"] != "echo" {
		t.Errorf("tools[0].name = %v, want echo", first["name"])
	}

	if first["description"] != "Echoes arguments" {
		t.Errorf("tools[0].description = %v, want 'Echoes arguments'", first["description"])
	}
}

// TestToolsCall verifies a successful tool invocation.
func TestToolsCall(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 3, "tools/call", map[string]any{
		"name":      "echo",
		"arguments": map[string]any{"msg": "hello"},
	})

	if resp["error"] != nil {
		t.Fatalf("unexpected error: %v", resp["error"])
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object")
	}

	content, ok := result["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("content missing or empty")
	}

	item, ok := content[0].(map[string]any)
	if !ok {
		t.Fatalf("content[0] is not object")
	}

	if item["type"] != "text" {
		t.Errorf("content[0].type = %v, want text", item["type"])
	}
}

// TestToolsCallIsError verifies isError propagates in the result.
func TestToolsCallIsError(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 4, "tools/call", map[string]any{
		"name":      "fail",
		"arguments": map[string]any{},
	})

	if resp["error"] != nil {
		t.Fatalf("unexpected JSON-RPC error: %v", resp["error"])
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object")
	}

	if result["isError"] != true {
		t.Errorf("isError = %v, want true", result["isError"])
	}
}

// TestToolsCallUnknownTool verifies -32601 is returned for missing tools.
func TestToolsCallUnknownTool(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 5, "tools/call", map[string]any{
		"name":      "nonexistent",
		"arguments": map[string]any{},
	})

	errObj, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got result=%v", resp["result"])
	}

	code := errObj["code"].(float64)
	if int(code) != codeMethodNotFound {
		t.Errorf("error.code = %v, want %d", code, codeMethodNotFound)
	}
}

// TestUnknownMethod verifies -32601 is returned for unrecognised RPC methods.
func TestUnknownMethod(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 6, "prompts/list", nil)

	errObj, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object")
	}

	code := errObj["code"].(float64)
	if int(code) != codeMethodNotFound {
		t.Errorf("error.code = %v, want %d", code, codeMethodNotFound)
	}
}

// TestNotificationsInitialized verifies acknowledgement with empty result.
func TestNotificationsInitialized(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, nil, "notifications/initialized", nil)

	if resp["error"] != nil {
		t.Fatalf("unexpected error: %v", resp["error"])
	}
}

// TestToolResultMarshal verifies IsError=false omits the field, true includes it.
func TestToolResultMarshal(t *testing.T) {
	tests := []struct {
		name    string
		tr      *ToolResult
		wantKey bool
	}{
		{
			name:    "no error",
			tr:      &ToolResult{Content: []any{"x"}, IsError: false},
			wantKey: false,
		},
		{
			name:    "is error",
			tr:      &ToolResult{Content: []any{"x"}, IsError: true},
			wantKey: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.tr)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}

			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}

			_, has := m["isError"]
			if has != tc.wantKey {
				t.Errorf("isError present=%v, want %v", has, tc.wantKey)
			}
		})
	}
}

// TestToolsListDefaultInputSchema verifies a tool built without an input
// schema reports the minimal object schema in tools/list — the MCP spec
// requires inputSchema on every tool.
func TestToolsListDefaultInputSchema(t *testing.T) {
	s := buildServer(t)
	resp := rpc(t, s, 7, "tools/list", nil)

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object")
	}

	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 2 {
		t.Fatalf("tools = %#v, want 2 entries", result["tools"])
	}

	explicit := tools[0].(map[string]any)
	schema, ok := explicit["inputSchema"].(map[string]any)
	if !ok {
		t.Fatalf("explicit inputSchema missing: %#v", explicit)
	}

	if _, ok := schema["properties"]; !ok {
		t.Errorf("explicit schema lost properties: %#v", schema)
	}

	schemaless := tools[1].(map[string]any)
	def, ok := schemaless["inputSchema"].(map[string]any)
	if !ok {
		t.Fatalf("inputSchema missing on schema-less tool: %#v", schemaless)
	}

	if def["type"] != "object" {
		t.Errorf("default schema type = %v, want object", def["type"])
	}
}

// TestToolsCallNilResultContent verifies a handler returning (nil, nil) yields
// an empty content array, never null — the MCP wire format requires an array.
func TestToolsCallNilResultContent(t *testing.T) {
	tool, err := NewTool("nilret",
		func(_ context.Context, _ json.RawMessage) (*ToolResult, error) {
			return nil, nil
		})
	if err != nil {
		t.Fatalf("NewTool: %v", err)
	}

	s := CreateSdkMcpServer("nil-server", "0.0.1", []*SdkMcpTool{tool})
	resp := rpc(t, s, 8, "tools/call", map[string]any{
		"name":      "nilret",
		"arguments": map[string]any{},
	})

	if resp["error"] != nil {
		t.Fatalf("unexpected error: %v", resp["error"])
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object")
	}

	content, ok := result["content"].([]any)
	if !ok {
		t.Fatalf("content = %#v (%T), want array", result["content"], result["content"])
	}

	if len(content) != 0 {
		t.Errorf("len(content) = %d, want 0", len(content))
	}
}

// TestToolResultMarshalNilContent verifies nil Content marshals as an empty
// array, matching the MCP wire format.
func TestToolResultMarshalNilContent(t *testing.T) {
	b, err := json.Marshal(&ToolResult{})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	content, ok := m["content"].([]any)
	if !ok {
		t.Fatalf("content = %#v (%T), want array", m["content"], m["content"])
	}

	if len(content) != 0 {
		t.Errorf("len(content) = %d, want 0", len(content))
	}
}

// TestCreateSdkMcpServer verifies the constructor sets all fields correctly.
func TestCreateSdkMcpServer(t *testing.T) {
	tool, _ := NewTool("t", func(_ context.Context, _ json.RawMessage) (*ToolResult, error) {
		return nil, nil
	})

	s := CreateSdkMcpServer("my-server", "2.0.0", []*SdkMcpTool{tool})

	if s.Type != "sdk" {
		t.Errorf("Type = %q, want sdk", s.Type)
	}

	if s.Name != "my-server" {
		t.Errorf("Name = %q, want my-server", s.Name)
	}

	if s.Version != "2.0.0" {
		t.Errorf("Version = %q, want 2.0.0", s.Version)
	}

	if len(s.Tools) != 1 {
		t.Errorf("len(Tools) = %d, want 1", len(s.Tools))
	}
}
