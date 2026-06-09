package control

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"sync"
	"testing"
	"time"

	"github.com/thanatorn/claude-agent-sdk-go/internal/config"
	"github.com/thanatorn/claude-agent-sdk-go/internal/conversation"
	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
	"github.com/thanatorn/claude-agent-sdk-go/internal/hook"
	"github.com/thanatorn/claude-agent-sdk-go/internal/mcp"
	"github.com/thanatorn/claude-agent-sdk-go/internal/permission"
	"github.com/thanatorn/claude-agent-sdk-go/internal/transport"
)

// scriptedTransport is an in-memory transport.Transport for tests. The test
// feeds inbound frames via inject() and inspects outbound writes via waitWrite.
// reader() yields injected frames until the inbox is closed.
type scriptedTransport struct {
	mu       sync.Mutex
	inbox    chan json.RawMessage
	writes   chan json.RawMessage
	endInput bool
	closed   bool
}

func newScriptedTransport() *scriptedTransport {
	return &scriptedTransport{
		inbox:  make(chan json.RawMessage, 64),
		writes: make(chan json.RawMessage, 64),
	}
}

func (s *scriptedTransport) Connect(context.Context) error { return nil }

func (s *scriptedTransport) Write(_ context.Context, p []byte) error {
	cp := make([]byte, len(p))
	copy(cp, p)
	s.writes <- json.RawMessage(cp)

	return nil
}

func (s *scriptedTransport) ReadMessages() iter.Seq2[json.RawMessage, error] {
	return func(yield func(json.RawMessage, error) bool) {
		for frame := range s.inbox {
			if !yield(frame, nil) {
				return
			}
		}
	}
}

func (s *scriptedTransport) EndInput() error {
	s.mu.Lock()
	s.endInput = true
	s.mu.Unlock()

	return nil
}

func (s *scriptedTransport) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.closed {
		s.closed = true
		close(s.inbox)
	}

	return nil
}

func (s *scriptedTransport) inject(frame any) {
	raw, err := json.Marshal(frame)
	if err != nil {
		panic(err)
	}

	s.inbox <- json.RawMessage(raw)
}

// nextWrite returns the next outbound frame, decoded into a generic map.
func (s *scriptedTransport) nextWrite(t *testing.T) map[string]any {
	t.Helper()

	select {
	case raw := <-s.writes:
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("decode write: %v", err)
		}

		return m
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for outbound write")

		return nil
	}
}

func newEngineForTest(t *testing.T, cfg *config.Options) (*Engine, *scriptedTransport) {
	t.Helper()

	tr := newScriptedTransport()
	e := NewEngine(tr, cfg)
	e.Start(context.Background())

	return e, tr
}

// respondSuccess injects a success control_response for the request_id found on
// the most recent outbound control_request map.
func respondSuccess(tr *scriptedTransport, requestID string, response map[string]any) {
	tr.inject(map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": requestID,
			"response":   response,
		},
	})
}

func TestInitializeHandshake(t *testing.T) {
	t.Parallel()

	cfg := &config.Options{}
	e, tr := newEngineForTest(t, cfg)

	var (
		gotResult json.RawMessage
		initErr   error
		wg        sync.WaitGroup
	)

	wg.Add(1)

	go func() {
		defer wg.Done()

		gotResult, initErr = e.Initialize(context.Background())
	}()

	req := tr.nextWrite(t)
	if req["type"] != "control_request" {
		t.Fatalf("expected control_request, got %v", req["type"])
	}

	inner, _ := req["request"].(map[string]any)
	if inner["subtype"] != "initialize" {
		t.Fatalf("expected initialize subtype, got %v", inner["subtype"])
	}

	requestID, _ := req["request_id"].(string)
	respondSuccess(tr, requestID, map[string]any{"commands": []any{"a"}})

	wg.Wait()

	if initErr != nil {
		t.Fatalf("initialize error: %v", initErr)
	}

	if gotResult == nil {
		t.Fatal("expected cached init result")
	}

	if string(e.GetServerInfo()) != string(gotResult) {
		t.Fatal("GetServerInfo should return cached init result")
	}

	_ = e.Close(context.Background())
}

func TestRequestIDFormat(t *testing.T) {
	t.Parallel()

	cfg := &config.Options{}
	e, tr := newEngineForTest(t, cfg)

	go func() { _, _ = e.Initialize(context.Background()) }()

	req := tr.nextWrite(t)
	id, _ := req["request_id"].(string)
	// req_<counter>_<8 hex chars>
	if len(id) < len("req_1_")+8 || id[:4] != "req_" {
		t.Fatalf("bad request_id format: %q", id)
	}

	_ = e.Close(context.Background())
}

func TestInboundCanUseToolRoutedToCallback(t *testing.T) {
	t.Parallel()

	var (
		gotTool  string
		gotInput json.RawMessage
	)

	cfg := &config.Options{
		CanUseTool: func(
			_ context.Context,
			toolName string,
			input json.RawMessage,
			_ permission.ToolPermissionContext,
		) (permission.Result, error) {
			gotTool = toolName
			gotInput = input

			return &permission.ResultAllow{}, nil
		},
	}

	e, tr := newEngineForTest(t, cfg)

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_req_1",
		"request": map[string]any{
			"subtype":   "can_use_tool",
			"tool_name": "Write",
			"input":     map[string]any{"path": "/tmp/x"},
		},
	})

	resp := tr.nextWrite(t)
	if resp["type"] != "control_response" {
		t.Fatalf("expected control_response, got %v", resp["type"])
	}

	inner, _ := resp["response"].(map[string]any)
	if inner["subtype"] != "success" {
		t.Fatalf("expected success, got %v: %+v", inner["subtype"], inner)
	}

	if inner["request_id"] != "cli_req_1" {
		t.Fatalf("request_id mismatch: %v", inner["request_id"])
	}

	body, _ := inner["response"].(map[string]any)
	if body["behavior"] != "allow" {
		t.Fatalf("expected allow behavior, got %v", body["behavior"])
	}

	// allow with no rewrite echoes original input.
	updated, _ := body["updatedInput"].(map[string]any)
	if updated["path"] != "/tmp/x" {
		t.Fatalf("expected original input echoed, got %v", updated)
	}

	if gotTool != "Write" {
		t.Fatalf("callback tool = %q", gotTool)
	}

	if string(gotInput) == "" {
		t.Fatal("callback input empty")
	}

	_ = e.Close(context.Background())
}

func TestInboundCanUseToolMissingCallbackErrors(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_req_2",
		"request": map[string]any{
			"subtype":   "can_use_tool",
			"tool_name": "Write",
			"input":     map[string]any{},
		},
	})

	resp := tr.nextWrite(t)
	inner, _ := resp["response"].(map[string]any)
	if inner["subtype"] != "error" {
		t.Fatalf("expected error response, got %v", inner["subtype"])
	}

	_ = e.Close(context.Background())
}

func TestControlCancelSuppressesResponse(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	entered := make(chan struct{})

	cfg := &config.Options{
		CanUseTool: func(
			ctx context.Context,
			_ string,
			input json.RawMessage,
			_ permission.ToolPermissionContext,
		) (permission.Result, error) {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}

			return &permission.ResultAllow{}, nil
		},
	}

	e, tr := newEngineForTest(t, cfg)

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_req_3",
		"request": map[string]any{
			"subtype":   "can_use_tool",
			"tool_name": "Bash",
			"input":     map[string]any{},
		},
	})

	<-entered

	tr.inject(map[string]any{
		"type":       "control_cancel_request",
		"request_id": "cli_req_3",
	})

	// No response should be written for a cancelled request.
	select {
	case w := <-tr.writes:
		t.Fatalf("expected no write after cancel, got %s", string(w))
	case <-time.After(300 * time.Millisecond):
	}

	close(release)
	_ = e.Close(context.Background())
}

func TestOutboundInterruptCorrelatesByID(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	errc := make(chan error, 1)
	go func() { errc <- e.Interrupt(context.Background()) }()

	req := tr.nextWrite(t)
	inner, _ := req["request"].(map[string]any)
	if inner["subtype"] != "interrupt" {
		t.Fatalf("expected interrupt subtype, got %v", inner["subtype"])
	}

	id, _ := req["request_id"].(string)

	// Inject a response for a DIFFERENT id first: must not resolve.
	respondSuccess(tr, "wrong_id", map[string]any{})
	select {
	case <-errc:
		t.Fatal("interrupt resolved on wrong request_id")
	case <-time.After(150 * time.Millisecond):
	}

	respondSuccess(tr, id, map[string]any{})

	if err := <-errc; err != nil {
		t.Fatalf("interrupt error: %v", err)
	}

	_ = e.Close(context.Background())
}

func TestErrorResponseReturnsControlProtocolError(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	errc := make(chan error, 1)
	go func() { errc <- e.Interrupt(context.Background()) }()

	req := tr.nextWrite(t)
	id, _ := req["request_id"].(string)

	tr.inject(map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "error",
			"request_id": id,
			"error":      "boom",
		},
	})

	err := <-errc
	if err == nil {
		t.Fatal("expected error")
	}

	if !errors.Is(err, errs.ErrClaudeSDK) {
		t.Fatalf("error not ErrClaudeSDK: %v", err)
	}

	_ = e.Close(context.Background())
}

func TestMirrorFrameNeverReachesConsumers(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	// transcript_mirror with no batcher: silently dropped, not forwarded.
	tr.inject(map[string]any{
		"type":     "transcript_mirror",
		"filePath": "/p/s.jsonl",
		"entries":  []any{map[string]any{"uuid": "1"}},
	})

	// An assistant message after it must be the first thing consumers see.
	tr.inject(map[string]any{
		"type":       "assistant",
		"session_id": "s1",
		"uuid":       "u1",
		"message": map[string]any{
			"model":   "claude",
			"content": []any{map[string]any{"type": "text", "text": "hi"}},
		},
	})

	select {
	case msg := <-e.ReadMessages():
		if _, ok := msg.(*conversation.AssistantMessage); !ok {
			t.Fatalf("expected assistant message, got %T", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for forwarded message")
	}

	_ = e.Close(context.Background())
}

func TestUnknownMessageDroppedKnownForwarded(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	tr.inject(map[string]any{"type": "totally_unknown_frame", "x": 1})
	tr.inject(map[string]any{
		"type":       "system",
		"subtype":    "init",
		"session_id": "s1",
		"uuid":       "u1",
	})

	select {
	case msg := <-e.ReadMessages():
		if _, ok := msg.(*conversation.SystemMessage); !ok {
			t.Fatalf("expected system message, got %T", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}

	_ = e.Close(context.Background())
}

func TestInboundHookCallbackRouted(t *testing.T) {
	t.Parallel()

	cont := true
	matcher := hook.Matcher{
		Hooks: []hook.Callback{
			func(
				_ context.Context,
				input hook.Input,
				_ *string,
				_ hook.Context,
			) (hook.JSONOutput, error) {
				if input.HookEventName != "PreToolUse" {
					t.Errorf("expected PreToolUse, got %q", input.HookEventName)
				}

				return &hook.SyncHookJSONOutput{Continue: &cont}, nil
			},
		},
	}

	cfg := &config.Options{
		Hooks: map[hook.Event][]hook.Matcher{
			hook.PreToolUse: {matcher},
		},
	}

	e, tr := newEngineForTest(t, cfg)

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_hook_1",
		"request": map[string]any{
			"subtype":     "hook_callback",
			"callback_id": "hook_0",
			"input": map[string]any{
				"hook_event_name": "PreToolUse",
				"session_id":      "s1",
			},
		},
	})

	resp := tr.nextWrite(t)
	inner, _ := resp["response"].(map[string]any)
	if inner["subtype"] != "success" {
		t.Fatalf("expected success, got %v", inner["subtype"])
	}

	body, _ := inner["response"].(map[string]any)
	if body["continue"] != true {
		t.Fatalf("expected continue=true, got %+v", body)
	}

	_ = e.Close(context.Background())
}

func TestInboundMcpMessageRouted(t *testing.T) {
	t.Parallel()

	server := mcp.CreateSdkMcpServer("calc", "1.0.0", nil)
	cfg := &config.Options{
		MCPServers: map[string]mcp.ServerConfig{"calc": server},
	}

	e, tr := newEngineForTest(t, cfg)

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_mcp_1",
		"request": map[string]any{
			"subtype":     "mcp_message",
			"server_name": "calc",
			"message": map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/list",
			},
		},
	})

	resp := tr.nextWrite(t)
	inner, _ := resp["response"].(map[string]any)
	if inner["subtype"] != "success" {
		t.Fatalf("expected success, got %v", inner["subtype"])
	}

	body, _ := inner["response"].(map[string]any)
	if _, ok := body["mcp_response"]; !ok {
		t.Fatalf("expected mcp_response wrapper, got %+v", body)
	}

	_ = e.Close(context.Background())
}

func TestInboundMcpMessageUnknownServer(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	tr.inject(map[string]any{
		"type":       "control_request",
		"request_id": "cli_mcp_2",
		"request": map[string]any{
			"subtype":     "mcp_message",
			"server_name": "nope",
			"message": map[string]any{
				"jsonrpc": "2.0",
				"id":      7,
				"method":  "tools/list",
			},
		},
	})

	resp := tr.nextWrite(t)
	inner, _ := resp["response"].(map[string]any)
	// Unknown server is a success carrying a JSON-RPC error mcp_response.
	if inner["subtype"] != "success" {
		t.Fatalf("expected success wrapper, got %v", inner["subtype"])
	}

	body, _ := inner["response"].(map[string]any)
	mcpResp, _ := body["mcp_response"].(map[string]any)
	rpcErr, _ := mcpResp["error"].(map[string]any)
	if rpcErr["code"].(float64) != -32601 {
		t.Fatalf("expected -32601, got %v", rpcErr["code"])
	}

	_ = e.Close(context.Background())
}

func TestWaitForFirstResultBlocksWithHooks(t *testing.T) {
	t.Parallel()

	matcher := hook.Matcher{
		Hooks: []hook.Callback{
			func(context.Context, hook.Input, *string, hook.Context) (hook.JSONOutput, error) {
				return &hook.SyncHookJSONOutput{}, nil
			},
		},
	}
	cfg := &config.Options{
		Hooks: map[hook.Event][]hook.Matcher{hook.PreToolUse: {matcher}},
	}

	e, tr := newEngineForTest(t, cfg)

	if !e.HasHooks() {
		t.Fatal("HasHooks should be true")
	}

	done := make(chan struct{})
	go func() {
		_ = e.WaitForFirstResultAndEndInput(context.Background())
		close(done)
	}()

	// Should NOT end input before a result arrives.
	select {
	case <-done:
		t.Fatal("ended input before first result")
	case <-time.After(150 * time.Millisecond):
	}

	tr.inject(map[string]any{
		"type":       "result",
		"subtype":    "success",
		"session_id": "s1",
		"is_error":   false,
	})

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not end input after result")
	}

	tr.mu.Lock()
	ended := tr.endInput
	tr.mu.Unlock()

	if !ended {
		t.Fatal("EndInput not called")
	}

	_ = e.Close(context.Background())
}

func TestWaitForFirstResultImmediateWithoutHooksOrServers(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	if err := e.WaitForFirstResultAndEndInput(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tr.mu.Lock()
	ended := tr.endInput
	tr.mu.Unlock()

	if !ended {
		t.Fatal("EndInput should be called immediately")
	}

	_ = e.Close(context.Background())
}

func TestReplaceTerminalError(t *testing.T) {
	t.Parallel()

	e, tr := newEngineForTest(t, &config.Options{})

	// Feed an error result so the read loop records lastErrText.
	tr.inject(map[string]any{
		"type":       "result",
		"subtype":    "error_max_turns",
		"session_id": "s1",
		"is_error":   true,
		"errors":     []any{"too many turns"},
	})

	// Drain the forwarded result so we know the read loop processed it.
	select {
	case <-e.ReadMessages():
	case <-time.After(2 * time.Second):
		t.Fatal("result not forwarded")
	}

	got := e.ReplaceTerminalError(&transport.ProcessError{Msg: "command failed", ExitCode: 1})
	var cpe *ProtocolError
	if !errors.As(got, &cpe) {
		t.Fatalf("expected ProtocolError, got %T", got)
	}

	if cpe.Msg != "Claude Code returned an error result: too many turns" {
		t.Fatalf("unexpected message: %q", cpe.Msg)
	}

	_ = e.Close(context.Background())
}
