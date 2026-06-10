package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
)

// rpcRequest is the minimal JSON-RPC 2.0 envelope the CLI sends.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcError is the JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcResponse is the JSON-RPC 2.0 response envelope.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// JSON-RPC 2.0 error codes used by the Python SDK.
const (
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

func errResponse(id any, code int, msg string) json.RawMessage {
	r := rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	}
	b, _ := json.Marshal(r)

	return b
}

func okResponse(id any, result json.RawMessage) json.RawMessage {
	r := rpcResponse{JSONRPC: "2.0", ID: id, Result: result}
	b, _ := json.Marshal(r)

	return b
}

// callParams is the shape of tools/call params.
type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Handle dispatches a single JSON-RPC 2.0 message arriving from the CLI for
// this SDK MCP server. It supports:
//
//   - initialize          → returns server capabilities + serverInfo
//   - notifications/initialized → acknowledged with empty result
//   - tools/list          → returns the tool catalogue
//   - tools/call          → invokes the named tool handler
//
// Unknown methods return JSON-RPC error -32601 ("Method not found").
// Missing or unregistered tool names in tools/call return -32602 or -32601.
// Handler panics are caught and returned as -32603.
func (s *SDKServerConfig) Handle(
	ctx context.Context,
	message json.RawMessage,
) (json.RawMessage, error) {
	var req rpcRequest
	if err := json.Unmarshal(message, &req); err != nil {
		return errResponse(nil, codeInvalidParams, "invalid JSON-RPC message"), nil
	}

	switch req.Method {
	case "initialize":
		return s.handleInitialize(req.ID), nil

	case "notifications/initialized":
		b, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", Result: json.RawMessage("{}")})
		return b, nil

	case "tools/list":
		return s.handleToolsList(req.ID), nil

	case "tools/call":
		return s.handleToolsCall(ctx, req.ID, req.Params), nil

	default:
		return errResponse(
			req.ID,
			codeMethodNotFound,
			fmt.Sprintf("Method '%s' not found", req.Method),
		), nil
	}
}

func (s *SDKServerConfig) handleInitialize(id any) json.RawMessage {
	ver := s.Version
	if ver == "" {
		ver = "1.0.0"
	}

	type serverInfo struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}

	type caps struct {
		Tools map[string]any `json:"tools"`
	}

	type initResult struct {
		ProtocolVersion string     `json:"protocolVersion"`
		Capabilities    caps       `json:"capabilities"`
		ServerInfo      serverInfo `json:"serverInfo"`
	}

	res, _ := json.Marshal(initResult{
		ProtocolVersion: "2024-11-05",
		Capabilities:    caps{Tools: map[string]any{}},
		ServerInfo:      serverInfo{Name: s.Name, Version: ver},
	})

	return okResponse(id, res)
}

func (s *SDKServerConfig) handleToolsList(id any) json.RawMessage {
	res, err := s.toolsListResult()
	if err != nil {
		return errResponse(id, codeInternalError, err.Error())
	}

	return okResponse(id, res)
}

func (s *SDKServerConfig) handleToolsCall(
	ctx context.Context,
	id any,
	rawParams json.RawMessage,
) (out json.RawMessage) {
	// Recover from panicking handlers so the dispatch loop stays alive.
	defer func() {
		if r := recover(); r != nil {
			out = errResponse(id, codeInternalError, fmt.Sprintf("handler panic: %v", r))
		}
	}()

	if len(rawParams) == 0 {
		return errResponse(id, codeInvalidParams, "params required for tools/call")
	}

	var p callParams
	if err := json.Unmarshal(rawParams, &p); err != nil {
		return errResponse(id, codeInvalidParams, "invalid tools/call params")
	}

	if p.Name == "" {
		return errResponse(id, codeInvalidParams, "tools/call requires params.name")
	}

	idx := s.toolIndex()

	tool, ok := idx[p.Name]
	if !ok {
		return errResponse(
			id,
			codeMethodNotFound,
			fmt.Sprintf("Tool '%s' not found", p.Name),
		)
	}

	args := p.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	tr, err := tool.Handler(ctx, args)
	if err != nil {
		return errResponse(id, codeInternalError, err.Error())
	}

	if tr == nil {
		tr = &ToolResult{}
	}

	res, err := json.Marshal(tr)
	if err != nil {
		return errResponse(id, codeInternalError, "failed to marshal tool result")
	}

	return okResponse(id, res)
}
