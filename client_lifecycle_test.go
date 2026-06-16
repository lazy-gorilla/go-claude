package claude_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	claude "github.com/lazy-gorilla/go-claude"
	"github.com/lazy-gorilla/go-claude/claudetest"
	"github.com/lazy-gorilla/go-claude/transport"
)

// The shared connectedClient helper and the ProcessError / Send-framing /
// control-method tests live in client_fake_test.go; this file holds the
// wire-frame, iterator, parsing, and option-mapping coverage.

// TestClientLifecycleWireFrames drives Connect → Query → stream → Close over
// the fake transport and asserts what actually hit the wire: the initialize
// control_request, then the framed user message with the defaulted session_id.
func TestClientLifecycleWireFrames(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	tr.EmitAssistantText("s1", "hello ")
	tr.EmitAssistantText("s1", "world")
	tr.EmitResult("s1")

	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv 1: %v", err)
	}

	am, ok := msg.(*claude.AssistantMessage)
	if !ok {
		t.Fatalf("Recv 1 = %T, want *AssistantMessage", msg)
	}

	if am.Text() != "hello " {
		t.Fatalf("Text() = %q, want %q", am.Text(), "hello ")
	}

	if _, err := stream.Recv(); err != nil {
		t.Fatalf("Recv 2: %v", err)
	}

	msg, err = stream.Recv()
	if err != nil {
		t.Fatalf("Recv 3: %v", err)
	}

	res, ok := msg.(*claude.ResultMessage)
	if !ok {
		t.Fatalf("Recv 3 = %T, want *ResultMessage", msg)
	}

	if res.IsError || res.SessionID != "s1" {
		t.Fatalf("result = %+v, want success for session s1", res)
	}

	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Recv after result = %v, want io.EOF", err)
	}

	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	writes := tr.Writes()
	if len(writes) < 2 {
		t.Fatalf("Writes = %d frames, want >= 2 (initialize + user message)", len(writes))
	}

	if !frameHas(writes[0], "type", "control_request") {
		t.Fatalf("first write = %s, want control_request", writes[0])
	}

	user := writes[len(writes)-1]
	if !frameHas(user, "type", "user") || !frameHas(user, "session_id", "default") {
		t.Fatalf("user frame = %s, want type=user session_id=default", user)
	}
}

// TestSeqStopsOnFatalError confirms the iterator yields a fatal stream error
// exactly once and then stops.
func TestSeqStopsOnFatalError(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	tr.FailWith(&transport.ProcessError{Msg: "command failed", ExitCode: 1})

	var got []error
	for _, err := range stream.Seq() {
		got = append(got, err)
	}

	if len(got) != 1 {
		t.Fatalf("Seq yielded %d items, want exactly the fatal error", len(got))
	}

	var pe *claude.ProcessError
	if !errors.As(got[0], &pe) {
		t.Fatalf("Seq error = %v, want *ProcessError", got[0])
	}
}

// TestQueryOneShotEndsInput confirms the package-level Query closes stdin
// after writing the prompt when no hooks or SDK MCP servers are configured.
func TestQueryOneShotEndsInput(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	stream, err := claude.Query(context.Background(), "hi", claude.WithTransport(tr))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	if !tr.InputEnded() {
		t.Fatal("one-shot Query must EndInput after writing the prompt")
	}

	tr.EmitAssistantText("s1", "4")
	tr.EmitResult("s1")

	for _, err := range stream.Seq() {
		if err != nil {
			t.Fatalf("Seq: %v", err)
		}
	}

	if err := stream.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// TestContentBlockVariantsParseThroughPublicAPI feeds every modeled content
// block through the wire path and asserts the concrete types surface, with
// unknown block types preserved rather than dropped.
func TestContentBlockVariantsParseThroughPublicAPI(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	tr.Emit(`{"type":"assistant","session_id":"s1","message":{"model":"m","content":[
		{"type":"text","text":"t"},
		{"type":"thinking","thinking":"th","signature":"sig"},
		{"type":"tool_use","id":"tu1","name":"Read","input":{"path":"x"}},
		{"type":"tool_result","tool_use_id":"tu1","content":"ok"},
		{"type":"server_tool_use","id":"st1","name":"web_search","input":{}}
	]}}`)
	tr.EmitResult("s1")

	msg, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}

	am, ok := msg.(*claude.AssistantMessage)
	if !ok {
		t.Fatalf("Recv = %T, want *AssistantMessage", msg)
	}

	if len(am.Content) != 5 {
		t.Fatalf("parsed %d blocks, want 5", len(am.Content))
	}

	if _, ok := am.Content[0].(*claude.TextBlock); !ok {
		t.Fatalf("block 0 = %T, want *TextBlock", am.Content[0])
	}

	if tb, ok := am.Content[1].(*claude.ThinkingBlock); !ok || tb.Thinking != "th" {
		t.Fatalf("block 1 = %T (%+v), want *ThinkingBlock{Thinking: th}", am.Content[1], am.Content[1])
	}

	if tu, ok := am.Content[2].(*claude.ToolUseBlock); !ok || tu.Name != "Read" {
		t.Fatalf("block 2 = %T, want *ToolUseBlock{Name: Read}", am.Content[2])
	}

	if _, ok := am.Content[3].(*claude.ToolResultBlock); !ok {
		t.Fatalf("block 3 = %T, want *ToolResultBlock", am.Content[3])
	}

	if _, ok := am.Content[4].(*claude.ServerToolUseBlock); !ok {
		t.Fatalf("block 4 = %T, want *ServerToolUseBlock", am.Content[4])
	}
}

// TestOptionWrappersReachConfig spot-checks that the public functional options
// land on the corresponding Options fields.
func TestOptionWrappersReachConfig(t *testing.T) {
	opts, err := claude.NewOptions(
		claude.WithAllowedTools("Read"),
		claude.WithDisallowedTools("Bash"),
		claude.WithSystemPromptText("be terse"),
		claude.WithPermissionMode(claude.ModePlan),
		claude.WithContinueConversation(true),
		claude.WithResume("sid"),
		claude.WithForkSession(true),
		claude.WithMaxTurns(3),
		claude.WithMaxBudgetUSD(1.5),
		claude.WithModel("m1"),
		claude.WithFallbackModel("m2"),
		claude.WithCWD("/tmp"),
		claude.WithAddDirs("/tmp/a"),
		claude.WithEnv(map[string]string{"K": "V"}),
		claude.WithUser("u"),
		claude.WithSettings(`{"x":1}`),
		claude.WithSettingSources([]claude.SettingSource{claude.SourceUser}),
		claude.WithMaxThinkingTokens(7),
		claude.WithEffort(claude.EffortHigh),
		claude.WithIncludePartialMessages(true),
		claude.WithIncludeHookEvents(true),
		claude.WithExtraArgs(map[string]*string{"flag": nil}),
		claude.WithMaxBufferSize(2048),
		claude.WithStrictMCPConfig(true),
		claude.WithEnableFileCheckpointing(true),
		claude.WithCLIPath("/bin/claude"),
		claude.WithSessionStoreFlush(claude.FlushEager),
	)
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	sp, ok := opts.SystemPrompt.(*claude.SystemPromptString)
	if !ok || sp.Text != "be terse" {
		t.Fatalf("SystemPrompt = %#v, want SystemPromptString{be terse}", opts.SystemPrompt)
	}

	checks := []struct {
		name string
		ok   bool
	}{
		{"AllowedTools", len(opts.AllowedTools) == 1 && opts.AllowedTools[0] == "Read"},
		{"DisallowedTools", len(opts.DisallowedTools) == 1},
		{"PermissionMode", opts.PermissionMode == claude.ModePlan},
		{"ContinueConversation", opts.ContinueConversation},
		{"Resume", opts.Resume == "sid"},
		{"ForkSession", opts.ForkSession},
		{"MaxTurns", opts.MaxTurns != nil && *opts.MaxTurns == 3},
		{"MaxBudgetUSD", opts.MaxBudgetUSD != nil && *opts.MaxBudgetUSD == 1.5},
		{"Model", opts.Model == "m1"},
		{"FallbackModel", opts.FallbackModel == "m2"},
		{"CWD", opts.CWD == "/tmp"},
		{"AddDirs", len(opts.AddDirs) == 1},
		{"Env", opts.Env["K"] == "V"},
		{"User", opts.User == "u"},
		{"Settings", strings.Contains(opts.Settings, `"x":1`)},
		{"SettingSources", len(opts.SettingSources) == 1},
		{"MaxThinkingTokens", opts.MaxThinkingTokens != nil && *opts.MaxThinkingTokens == 7},
		{"Effort", opts.Effort == claude.EffortHigh},
		{"IncludePartialMessages", opts.IncludePartialMessages},
		{"IncludeHookEvents", opts.IncludeHookEvents},
		{"ExtraArgs", len(opts.ExtraArgs) == 1},
		{"MaxBufferSize", opts.MaxBufferSize != nil && *opts.MaxBufferSize == 2048},
		{"StrictMCPConfig", opts.StrictMCPConfig},
		{"EnableFileCheckpointing", opts.EnableFileCheckpointing},
		{"CLIPath", opts.CLIPath == "/bin/claude"},
		{"SessionStoreFlush", opts.SessionStoreFlush == claude.FlushEager},
	}

	for _, c := range checks {
		if !c.ok {
			t.Errorf("option %s did not reach Options", c.name)
		}
	}
}

// TestWithTransportRejectsWrongType confirms the seam fails fast with a
// *ConfigError at Connect when the injected value is not a Transport.
func TestWithTransportRejectsWrongType(t *testing.T) {
	opts, err := claude.NewOptions()
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	opts.Transport = 42

	c, err := claude.NewClientWithOptions(opts)
	if err != nil {
		t.Fatalf("NewClientWithOptions: %v", err)
	}

	err = c.Connect(context.Background())

	var cfgErr *claude.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("Connect with bad transport = %v, want *ConfigError", err)
	}
}

// frameHas reports whether the frame's top-level string field equals want.
func frameHas(frame json.RawMessage, field, want string) bool {
	var m map[string]any
	if err := json.Unmarshal(frame, &m); err != nil {
		return false
	}

	s, _ := m[field].(string)

	return s == want
}
