package control

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lazy-gorilla/go-claude/hook"
	"github.com/lazy-gorilla/go-claude/permission"
	"github.com/samber/lo"
)

// spawnInbound launches a goroutine to handle one inbound control_request and
// registers its cancel func under the request_id so a control_cancel_request can
// abort it. On cancellation NO response is written, matching the Python SDK.
func (e *Engine) spawnInbound(ctx context.Context, raw json.RawMessage) {
	var req inboundControlRequest
	if err := json.Unmarshal(raw, &req); err != nil || req.RequestID == "" {
		return
	}

	hctx, cancel := context.WithCancel(ctx)

	// The closed check, WaitGroup.Add, and inflight registration form one
	// critical section: Close sets closed then drains inflight under the same
	// lock before calling handlersWG.Wait, so a spawn either lands fully before
	// the drain (and gets cancelled + awaited) or observes closed and aborts.
	// Splitting them allows Add to race Wait from a zero counter, which panics.
	e.inflightMu.Lock()
	if e.closed.Load() {
		e.inflightMu.Unlock()
		cancel()

		return
	}

	e.inflight[req.RequestID] = cancel
	e.handlersWG.Add(1)
	e.inflightMu.Unlock()

	go func() {
		defer e.handlersWG.Done()
		defer cancel()
		defer e.clearInflight(req.RequestID)

		e.handleInbound(hctx, req)
	}()
}

func (e *Engine) clearInflight(id string) {
	e.inflightMu.Lock()
	delete(e.inflight, id)
	e.inflightMu.Unlock()
}

// handleInbound dispatches one inbound request by subtype, writing either a
// success control_response carrying the handler's result or an error
// control_response. A cancelled context suppresses the response entirely.
func (e *Engine) handleInbound(ctx context.Context, req inboundControlRequest) {
	var st subtypeEnvelope
	if err := json.Unmarshal(req.Request, &st); err != nil {
		e.writeInboundError(ctx, req.RequestID, "invalid control request body")

		return
	}

	data, err := e.dispatchInbound(ctx, st.Subtype, req.Request)
	if ctx.Err() != nil {
		// Request was cancelled via control_cancel_request; the CLI abandoned
		// it, so write nothing.
		return
	}

	if err != nil {
		e.writeInboundError(ctx, req.RequestID, err.Error())

		return
	}

	e.writeInboundSuccess(ctx, req.RequestID, data)
}

// dispatchInbound routes one inbound subtype to its handler and returns the
// response_data map to embed in the success response.
func (e *Engine) dispatchInbound(
	ctx context.Context,
	subtype string,
	body json.RawMessage,
) (map[string]any, error) {
	switch subtype {
	case subtypeCanUseTool:
		return e.handleCanUseTool(ctx, body)
	case subtypeHookCallback:
		return e.handleHookCallback(ctx, body)
	case subtypeMcpMessage:
		return e.handleMcpMessage(ctx, body)
	default:
		return nil, &ProtocolError{Msg: "Unsupported control request subtype: " + subtype}
	}
}

// handleCanUseTool runs the permission callback and renders the wire response.
func (e *Engine) handleCanUseTool(ctx context.Context, body json.RawMessage) (map[string]any, error) {
	var req canUseToolRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, &ProtocolError{Msg: "invalid can_use_tool request"}
	}

	if e.cfg.CanUseTool == nil {
		return nil, &ProtocolError{Msg: "canUseTool callback is not provided"}
	}

	pc := permission.ToolPermissionContext{
		Suggestions:    decodeSuggestions(req.PermissionSuggestions),
		ToolUseID:      req.ToolUseID,
		AgentID:        req.AgentID,
		BlockedPath:    req.BlockedPath,
		DecisionReason: req.DecisionReason,
		Title:          req.Title,
		DisplayName:    req.DisplayName,
		Description:    req.Description,
	}

	result, err := e.cfg.CanUseTool(ctx, req.ToolName, req.Input, pc)
	if err != nil {
		return nil, err
	}

	return permissionWireResponse(result, req.Input)
}

// permissionWireResponse renders a permission Result into the control_response
// payload the CLI expects. For an allow with no rewrite, updatedInput falls
// back to the tool's original input, matching the Python SDK. It lives here —
// not in the permission vocabulary package — because it is control-protocol
// encoding and this is its only caller.
func permissionWireResponse(r permission.Result, originalInput json.RawMessage) (map[string]any, error) {
	switch v := r.(type) {
	case *permission.ResultAllow:
		in := v.UpdatedInput
		if in == nil {
			in = originalInput
		}

		out := map[string]any{
			"behavior":     "allow",
			"updatedInput": in,
		}

		if v.UpdatedPermissions != nil {
			out["updatedPermissions"] = lo.Map(v.UpdatedPermissions,
				func(p permission.Update, _ int) map[string]any { return p.ToDict() })
		}

		return out, nil
	case *permission.ResultDeny:
		out := map[string]any{
			"behavior": "deny",
			"message":  v.Message,
		}
		if v.Interrupt {
			out["interrupt"] = true
		}

		return out, nil
	default:
		return nil, fmt.Errorf("unknown permission result type %T", r)
	}
}

// decodeSuggestions parses the permission_suggestions array into
// PermissionUpdate values. It is the inverse of PermissionUpdate.ToDict, reading
// the same control-protocol keys (type, destination, rules, behavior, mode,
// directories). Unparseable entries are skipped.
func decodeSuggestions(raw json.RawMessage) []permission.Update {
	if len(raw) == 0 {
		return nil
	}

	var items []suggestionWire
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}

	return lo.Map(items, func(it suggestionWire, _ int) permission.Update { return it.toUpdate() })
}

// suggestionWire mirrors the control-protocol shape of one permission
// suggestion (the inverse of PermissionUpdate.ToDict).
type suggestionWire struct {
	Type        string               `json:"type"`
	Destination string               `json:"destination"`
	Behavior    string               `json:"behavior"`
	Mode        string               `json:"mode"`
	Rules       []suggestionRuleWire `json:"rules"`
	Directories []string             `json:"directories"`
}

// suggestionRuleWire is one rule entry inside a permission suggestion.
type suggestionRuleWire struct {
	ToolName    string  `json:"toolName"`
	RuleContent *string `json:"ruleContent"`
}

func (s suggestionWire) toUpdate() permission.Update {
	up := permission.Update{
		Type:        s.Type,
		Behavior:    s.Behavior,
		Mode:        s.Mode,
		Directories: s.Directories,
		Destination: s.Destination,
	}
	// Preserve nil for absent/empty rules: CanUseTool callbacks may
	// distinguish Suggestions[i].Rules == nil, and lo.Map always allocates.
	if len(s.Rules) > 0 {
		up.Rules = lo.Map(s.Rules, func(r suggestionRuleWire, _ int) permission.RuleValue {
			return permission.RuleValue{ToolName: r.ToolName, RuleContent: r.RuleContent}
		})
	}

	return up
}

// handleHookCallback runs the matched hook callback and marshals its output.
func (e *Engine) handleHookCallback(ctx context.Context, body json.RawMessage) (map[string]any, error) {
	var req hookCallbackRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, &ProtocolError{Msg: "invalid hook_callback request"}
	}

	rh, ok := e.registeredHooks[req.CallbackID]
	if !ok {
		return nil, &ProtocolError{Msg: "No hook callback found for ID: " + req.CallbackID}
	}

	input := hook.Input{Raw: req.Input}
	decodeHookEventName(&input)

	out, err := rh.Callback(ctx, input, req.ToolUseID, hook.Context{})
	if err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, &ProtocolError{Msg: "marshal hook output", Err: err}
	}

	var m map[string]any
	if err := json.Unmarshal(encoded, &m); err != nil {
		return nil, &ProtocolError{Msg: "decode hook output", Err: err}
	}

	return m, nil
}

// decodeHookEventName extracts hook_event_name and session_id from the raw hook
// input so the callback can route by event without re-decoding.
func decodeHookEventName(input *hook.Input) {
	var w struct {
		HookEventName string `json:"hook_event_name"`
		SessionID     string `json:"session_id"`
	}
	if err := json.Unmarshal(input.Raw, &w); err != nil {
		return
	}

	input.HookEventName = w.HookEventName
	input.SessionID = w.SessionID
}

// handleMcpMessage routes a JSON-RPC message to the named SDK MCP server and
// wraps the response under "mcp_response", matching the Python control protocol.
func (e *Engine) handleMcpMessage(ctx context.Context, body json.RawMessage) (map[string]any, error) {
	var req mcpMessageRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, &ProtocolError{Msg: "invalid mcp_message request"}
	}

	if req.ServerName == "" || len(req.Message) == 0 {
		return nil, &ProtocolError{Msg: "Missing server_name or message for MCP request"}
	}

	server, ok := e.sdkServers[req.ServerName]
	if !ok {
		return map[string]any{"mcp_response": mcpServerNotFound(req.Message, req.ServerName)}, nil
	}

	resp, err := server.Handle(ctx, req.Message)
	if err != nil {
		return nil, err
	}

	return map[string]any{"mcp_response": json.RawMessage(resp)}, nil
}

// mcpServerNotFound builds the JSON-RPC -32601 error response for an unknown SDK
// MCP server name, mirroring the Python _handle_sdk_mcp_request fallback.
func mcpServerNotFound(message json.RawMessage, name string) json.RawMessage {
	var w struct {
		ID json.RawMessage `json:"id"`
	}

	_ = json.Unmarshal(message, &w)

	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      jsonOrNull(w.ID),
		"error": map[string]any{
			"code":    -32601,
			"message": "Server '" + name + "' not found",
		},
	}

	out, _ := json.Marshal(resp)

	return out
}

func jsonOrNull(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}

	return raw
}

// writeInboundSuccess writes a success control_response carrying response_data.
func (e *Engine) writeInboundSuccess(ctx context.Context, requestID string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}

	encoded, err := json.Marshal(data)
	if err != nil {
		e.writeInboundError(ctx, requestID, "marshal response data")

		return
	}

	env := controlResponseEnvelope{
		Type: typeControlResponse,
		Response: controlResponse{
			Subtype:   respSubtypeSuccess,
			RequestID: requestID,
			Response:  encoded,
		},
	}

	e.writeEnvelope(ctx, env)
}

// writeInboundError writes an error control_response.
func (e *Engine) writeInboundError(ctx context.Context, requestID, message string) {
	env := controlResponseEnvelope{
		Type: typeControlResponse,
		Response: controlResponse{
			Subtype:   respSubtypeError,
			RequestID: requestID,
			Error:     message,
		},
	}

	e.writeEnvelope(ctx, env)
}

func (e *Engine) writeEnvelope(ctx context.Context, env controlResponseEnvelope) {
	payload, err := json.Marshal(env)
	if err != nil {
		return
	}

	_ = e.tr.Write(ctx, append(payload, '\n'))
}
