package claude_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	claude "github.com/lazy-gorilla/go-claude"
	"github.com/lazy-gorilla/go-claude/claudetest"
)

// TestStreamSeqStopsAtResult confirms the range-over iterator yields exactly
// the turn's messages and consumes the terminal EOF.
func TestStreamSeqStopsAtResult(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	tr.EmitAssistantText("s1", "a")
	tr.EmitAssistantText("s1", "b")
	tr.EmitResult("s1")

	var kinds []string

	for msg, err := range stream.Seq() {
		if err != nil {
			t.Fatalf("Seq error: %v", err)
		}

		switch msg.(type) {
		case *claude.AssistantMessage:
			kinds = append(kinds, "assistant")
		case *claude.ResultMessage:
			kinds = append(kinds, "result")
		default:
			kinds = append(kinds, "other")
		}
	}

	want := "assistant,assistant,result"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("Seq yielded %q, want %q", got, want)
	}
}

// TestQueryTextPrefersResultText confirms QueryText returns the result's text
// over accumulated assistant text when both are present.
func TestQueryTextPrefersResultText(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	tr.EmitAssistantText("s1", "thinking out loud")
	tr.Emit(`{"type":"result","subtype":"success","session_id":"s1",` +
		`"is_error":false,"num_turns":1,"duration_ms":1,"result":"4"}`)

	got, err := claude.QueryText(context.Background(), "2+2?", claude.WithTransport(tr))
	if err != nil {
		t.Fatalf("QueryText: %v", err)
	}

	if got != "4" {
		t.Fatalf("QueryText = %q, want %q", got, "4")
	}
}

// TestQueryTextReportsTurnFailure confirms an is_error result surfaces as a
// *TurnError that matches ErrClaudeSDK and retains the full ResultMessage —
// not as empty text or an anonymous error.
func TestQueryTextReportsTurnFailure(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	tr.Emit(`{"type":"result","subtype":"error_during_execution","session_id":"s1",` +
		`"is_error":true,"num_turns":1,"duration_ms":1}`)

	_, err := claude.QueryText(context.Background(), "hi", claude.WithTransport(tr))
	if err == nil || !strings.Contains(err.Error(), "error_during_execution") {
		t.Fatalf("QueryText error = %v, want turn failure mentioning subtype", err)
	}

	var te *claude.TurnError
	if !errors.As(err, &te) {
		t.Fatalf("QueryText error = %T, want *TurnError", err)
	}

	if te.Result == nil || te.Result.Subtype != "error_during_execution" || te.Result.SessionID != "s1" {
		t.Fatalf("TurnError.Result = %+v, want full failed ResultMessage", te.Result)
	}

	if !errors.Is(err, claude.ErrClaudeSDK) {
		t.Fatal("TurnError must report through ErrClaudeSDK")
	}
}

// TestGetMCPStatusDecodes confirms the mcp_status response decodes into the
// typed McpStatusResponse over the control protocol.
func TestGetMCPStatusDecodes(t *testing.T) {
	c, _ := connectedClient(t)

	status, err := c.GetMCPStatus(context.Background())
	if err != nil {
		t.Fatalf("GetMCPStatus: %v", err)
	}

	if status == nil {
		t.Fatal("GetMCPStatus returned nil response")
	}
}

// TestCloseUnblocksPendingRecv confirms Close ends a stream whose consumer is
// parked in Recv, rather than leaving it hanging.
func TestCloseUnblocksPendingRecv(t *testing.T) {
	c, _ := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	recvDone := make(chan error, 1)

	go func() {
		_, err := stream.Recv()
		recvDone <- err
	}()

	// Give Recv a moment to park, then tear down.
	time.Sleep(20 * time.Millisecond)

	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-recvDone:
		if err != io.EOF && err != nil && !errors.Is(err, claude.ErrClaudeSDK) {
			t.Fatalf("Recv after Close = %v, want io.EOF or SDK error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Recv still blocked after Close")
	}
}

// TestRecvContextCancelDoesNotPoisonStream pins the non-poisoning contract:
// a cancelled RecvContext abandons only that wait; the stream keeps working.
func TestRecvContextCancelDoesNotPoisonStream(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := stream.RecvContext(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("RecvContext(cancelled) = %v, want context.Canceled", err)
	}

	tr.EmitAssistantText("s1", "still alive")
	tr.EmitResult("s1")

	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv after cancelled RecvContext: %v", err)
	}

	am, ok := msg.(*claude.AssistantMessage)
	if !ok || am.Text() != "still alive" {
		t.Fatalf("stream lost a message after cancellation: %T %v", msg, err)
	}
}

// TestSeqContextStopsOnCancel confirms SeqContext yields ctx.Err() once and
// stops, leaving the stream valid.
func TestSeqContextStopsOnCancel(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tr.EmitAssistantText("s1", "one")

	var got []error

	for msg, err := range stream.SeqContext(ctx) {
		if err == nil {
			if am, ok := msg.(*claude.AssistantMessage); ok && am.Text() == "one" {
				cancel() // cancel after the first delivered message
			}

			continue
		}

		got = append(got, err)
	}

	if len(got) != 1 || !errors.Is(got[0], context.Canceled) {
		t.Fatalf("SeqContext errors = %v, want one context.Canceled", got)
	}
}

// TestFinalDrainsToResult pins Final's three outcomes: success, failed turn
// (result returned ALONGSIDE *TurnError), and stream death.
func TestFinalDrainsToResult(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		c, tr := connectedClient(t)

		stream, _ := c.Query(context.Background(), "hi")
		tr.EmitAssistantText("s1", "answer")
		tr.EmitResult("s1")

		res, err := stream.Final()
		if err != nil || res == nil || res.SessionID != "s1" {
			t.Fatalf("Final = (%+v, %v), want success result", res, err)
		}
	})

	t.Run("failed-turn", func(t *testing.T) {
		c, tr := connectedClient(t)

		stream, _ := c.Query(context.Background(), "hi")
		tr.Emit(`{"type":"result","subtype":"error_max_budget","session_id":"s1",` +
			`"is_error":true,"num_turns":1,"duration_ms":1,"total_cost_usd":0.5}`)

		res, err := stream.Final()

		var te *claude.TurnError
		if !errors.As(err, &te) {
			t.Fatalf("Final error = %v, want *TurnError", err)
		}

		if res == nil || res.TotalCostUSD == nil || *res.TotalCostUSD != 0.5 {
			t.Fatalf("Final must return the failed result alongside the error: %+v", res)
		}
	})

	t.Run("stream-death", func(t *testing.T) {
		c, tr := connectedClient(t)

		stream, _ := c.Query(context.Background(), "hi")
		tr.FailWith(&claude.ProcessError{Msg: "command failed", ExitCode: 2})

		res, err := stream.Final()

		var pe *claude.ProcessError
		if res != nil || !errors.As(err, &pe) {
			t.Fatalf("Final = (%+v, %v), want (nil, *ProcessError)", res, err)
		}
	})
}

// TestStreamStatsPairing exercises the passive tool_use/tool_result counters.
func TestStreamStatsPairing(t *testing.T) {
	c, tr := connectedClient(t)

	stream, _ := c.Query(context.Background(), "hi")

	tr.Emit(`{"type":"assistant","session_id":"s1","message":{"model":"m","content":[
		{"type":"tool_use","id":"tu1","name":"Read","input":{}},
		{"type":"tool_use","id":"tu2","name":"Bash","input":{}}
	]}}`)
	tr.Emit(`{"type":"user","session_id":"s1","message":{"content":[
		{"type":"tool_result","tool_use_id":"tu1","content":"ok"}
	]}}`)
	tr.EmitResult("s1")

	for range stream.Seq() {
	}

	stats := stream.Stats()
	if stats.ToolsRequested != 2 || stats.ToolsCompleted != 1 || !stats.SawResult {
		t.Fatalf("stats = %+v, want 2 requested / 1 completed / result seen", stats)
	}

	if len(stats.PendingToolIDs) != 1 || stats.PendingToolIDs[0] != "tu2" {
		t.Fatalf("pending = %v, want [tu2]", stats.PendingToolIDs)
	}
}

// TestQueryBlocksFramesTypedContent confirms the typed sender writes the
// correct wire envelope and rejects output-only blocks.
func TestQueryBlocksFramesTypedContent(t *testing.T) {
	c, tr := connectedClient(t)
	ctx := context.Background()

	ok := true
	if _, err := c.QueryBlocks(
		ctx,
		&claude.TextBlock{Text: "look at this"},
		&claude.ToolResultBlock{ToolUseID: "tu9", Content: json.RawMessage(`"done"`), IsError: &ok},
		&claude.RawBlock{Type: "image", Raw: json.RawMessage(`{"type":"image","source":{"data":"x"}}`)},
	); err != nil {
		t.Fatalf("QueryBlocks: %v", err)
	}

	writes := tr.Writes()
	last := writes[len(writes)-1]

	var frame struct {
		Type    string `json:"type"`
		Message struct {
			Content []map[string]any `json:"content"`
		} `json:"message"`
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(last, &frame); err != nil {
		t.Fatalf("frame: %v (%s)", err, last)
	}

	if frame.Type != "user" || frame.SessionID != "default" || len(frame.Message.Content) != 3 {
		t.Fatalf("envelope wrong: %s", last)
	}

	if frame.Message.Content[0]["type"] != "text" ||
		frame.Message.Content[1]["type"] != "tool_result" ||
		frame.Message.Content[2]["type"] != "image" {
		t.Fatalf("content discriminators wrong: %s", last)
	}

	// Output-only blocks are rejected before any write.
	before := len(tr.Writes())

	_, err := c.QueryBlocks(ctx, &claude.ThinkingBlock{Thinking: "hmm"})

	var cfgErr *claude.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("QueryBlocks(thinking) = %v, want *ConfigError", err)
	}

	if len(tr.Writes()) != before {
		t.Fatal("rejected QueryBlocks must not write to the transport")
	}
}

// TestWithClientLifecycle confirms the context-manager helper always closes:
// on success, on fn error, and skips fn when Connect fails.
func TestWithClientLifecycle(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	ran := false
	err := claude.WithClient(context.Background(), func(c *claude.Client) error {
		ran = true

		if _, qErr := c.Query(context.Background(), "hi"); qErr != nil {
			return qErr
		}

		return nil
	}, claude.WithTransport(tr))
	if err != nil || !ran {
		t.Fatalf("WithClient = %v (ran=%v), want nil and fn run", err, ran)
	}

	// fn error propagates.
	boom := errors.New("boom")

	err = claude.WithClient(context.Background(), func(*claude.Client) error {
		return boom
	}, claude.WithTransport(claudetest.NewFakeTransport()))
	if !errors.Is(err, boom) {
		t.Fatalf("WithClient fn error = %v, want boom", err)
	}

	// Invalid options fail before fn runs.
	ran = false

	err = claude.WithClient(context.Background(), func(*claude.Client) error {
		ran = true

		return nil
	}, claude.WithCanUseTool(func(_ context.Context, _ string, _ json.RawMessage, _ claude.ToolPermissionContext) (claude.PermissionResult, error) {
		return &claude.PermissionResultAllow{}, nil
	}), claude.WithPermissionPromptToolName("stdio"))
	if err == nil || ran {
		t.Fatalf("WithClient with invalid options = %v (ran=%v), want error and fn skipped", err, ran)
	}
}

// TestNewToolForDerivesSchemaAndTypesArgs confirms the generic tool builder
// derives the schema from the args struct and hands the handler typed args,
// answering malformed input with an isError result instead of failing.
func TestNewToolForDerivesSchemaAndTypesArgs(t *testing.T) {
	type AddArgs struct {
		A float64 `json:"a" jsonschema:"description=first addend"`
		B float64 `json:"b"`
	}

	add, err := claude.NewToolFor("add", "Add two numbers",
		func(_ context.Context, args AddArgs) (*claude.ToolResult, error) {
			return claude.TextResult(strconv.FormatFloat(args.A+args.B, 'g', -1, 64)), nil
		})
	if err != nil {
		t.Fatalf("NewToolFor: %v", err)
	}

	if add.Description != "Add two numbers" {
		t.Fatalf("description = %q", add.Description)
	}

	var schemaDoc struct {
		Type       string `json:"type"`
		Required   []string
		Properties map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(add.InputSchema, &schemaDoc); err != nil {
		t.Fatalf("schema not JSON: %v", err)
	}

	if schemaDoc.Type != "object" || schemaDoc.Properties["a"].Type != "number" ||
		schemaDoc.Properties["a"].Description != "first addend" {
		t.Fatalf("derived schema wrong: %s", add.InputSchema)
	}

	// Typed dispatch.
	res, err := add.Handler(context.Background(), json.RawMessage(`{"a":2,"b":3}`))
	if err != nil || res.IsError {
		t.Fatalf("handler = (%+v, %v), want success", res, err)
	}

	// Malformed args become an isError result, not a Go error.
	res, err = add.Handler(context.Background(), json.RawMessage(`{"a":"NaN-ish"}`))
	if err != nil || !res.IsError {
		t.Fatalf("malformed args = (%+v, %v), want isError result", res, err)
	}
}

// TestQueryStructuredDecodesTypedOutput drives QueryStructured end-to-end
// through the fake transport.
func TestQueryStructuredDecodesTypedOutput(t *testing.T) {
	type Verdict struct {
		Risk    string   `json:"risk"`
		Reasons []string `json:"reasons"`
	}

	t.Run("happy-path", func(t *testing.T) {
		tr := claudetest.NewFakeTransport()
		tr.Emit(`{"type":"result","subtype":"success","session_id":"s1","is_error":false,` +
			`"num_turns":1,"duration_ms":1,"structured_output":{"risk":"low","reasons":["small diff"]}}`)

		v, res, err := claude.QueryStructured[Verdict](context.Background(), "assess", claude.WithTransport(tr))
		if err != nil {
			t.Fatalf("QueryStructured: %v", err)
		}

		if v.Risk != "low" || len(v.Reasons) != 1 || res == nil || res.SessionID != "s1" {
			t.Fatalf("decoded = %+v res = %+v", v, res)
		}
	})

	t.Run("rejects-caller-output-format", func(t *testing.T) {
		_, _, err := claude.QueryStructured[Verdict](context.Background(), "x",
			claude.WithTransport(claudetest.NewFakeTransport()),
			claude.WithOutputFormat(claude.JSONSchemaOutput(json.RawMessage(`{}`))))

		var cfgErr *claude.ConfigError
		if !errors.As(err, &cfgErr) {
			t.Fatalf("err = %v, want *ConfigError", err)
		}
	})

	t.Run("missing-output", func(t *testing.T) {
		tr := claudetest.NewFakeTransport()
		tr.EmitResult("s1")

		_, res, err := claude.QueryStructured[Verdict](context.Background(), "x", claude.WithTransport(tr))
		if !errors.Is(err, claude.ErrNoStructuredOutput) {
			t.Fatalf("err = %v, want ErrNoStructuredOutput", err)
		}

		if !errors.Is(err, claude.ErrClaudeSDK) {
			t.Fatal("ErrNoStructuredOutput must report through ErrClaudeSDK")
		}

		if res == nil {
			t.Fatal("result must be returned alongside the error")
		}
	})
}
