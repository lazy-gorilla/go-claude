package claude_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// TestErrorSentinelsReportThroughClaudeSDK confirms every re-exported error
// type reports through claude.ErrClaudeSDK via errors.Is, matching the Python
// SDK's ClaudeSDKError base class.
func TestErrorSentinelsReportThroughClaudeSDK(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"CLINotFound", &claude.CLINotFoundError{Msg: "x"}},
		{"CLIConnection", &claude.CLIConnectionError{Msg: "x"}},
		{"Process", &claude.ProcessError{Msg: "x", ExitCode: 1}},
		{"CLIJSONDecode", &claude.CLIJSONDecodeError{Line: "x"}},
		{"MessageParse", &claude.MessageParseError{Msg: "x"}},
		{"ControlProtocol", &claude.ControlProtocolError{Msg: "x"}},
		{"Config", &claude.ConfigError{Msg: "x"}},
		{"Validation", &claude.ValidationError{Msg: "x"}},
		{"Session", &claude.SessionError{Msg: "x"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(tc.err, claude.ErrClaudeSDK) {
				t.Fatalf("%T does not report through ErrClaudeSDK", tc.err)
			}
		})
	}
}

// TestNewClientValidatesOptions confirms the mutually-exclusive permission
// options are rejected at construction with a *ConfigError.
func TestNewClientValidatesOptions(t *testing.T) {
	_, err := claude.NewClient(
		claude.WithCanUseTool(func(_ context.Context, _ string, _ json.RawMessage, _ claude.ToolPermissionContext) (claude.PermissionResult, error) {
			return &claude.PermissionResultAllow{}, nil
		}),
		claude.WithPermissionPromptToolName("stdio"),
	)
	if err == nil {
		t.Fatal("expected validation error for can_use_tool + permission_prompt_tool_name")
	}

	var cfgErr *claude.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}

	if !errors.Is(err, claude.ErrClaudeSDK) {
		t.Fatal("ConfigError must report through ErrClaudeSDK")
	}
}

// TestQueryRejectsCanUseTool confirms the one-shot Query refuses a CanUseTool
// callback (which requires streaming mode) before spawning anything.
func TestQueryRejectsCanUseTool(t *testing.T) {
	_, err := claude.Query(
		context.Background(),
		"hi",
		claude.WithCanUseTool(func(_ context.Context, _ string, _ json.RawMessage, _ claude.ToolPermissionContext) (claude.PermissionResult, error) {
			return &claude.PermissionResultAllow{}, nil
		}),
	)
	if err == nil {
		t.Fatal("expected Query to reject can_use_tool in one-shot mode")
	}

	var cfgErr *claude.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
}

// TestUnconnectedClientGuards confirms control operations on an unconnected
// client return a *CLIConnectionError rather than panicking.
func TestUnconnectedClientGuards(t *testing.T) {
	c, err := claude.NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()

	if _, err := c.Query(ctx, "hi"); !isConnErr(t, err) {
		t.Fatal("Query should fail when not connected")
	}

	if err := c.Send(ctx, json.RawMessage(`{"type":"user"}`)); !isConnErr(t, err) {
		t.Fatal("Send should fail when not connected")
	}

	if err := c.Interrupt(ctx); !isConnErr(t, err) {
		t.Fatal("Interrupt should fail when not connected")
	}

	if err := c.SetPermissionMode(ctx, claude.ModeDefault); !isConnErr(t, err) {
		t.Fatal("SetPermissionMode should fail when not connected")
	}

	if _, err := c.GetMCPStatus(ctx); !isConnErr(t, err) {
		t.Fatal("GetMCPStatus should fail when not connected")
	}

	if info := c.GetServerInfo(); info != nil {
		t.Fatal("GetServerInfo should be nil before Connect")
	}
}

// TestCloseIsIdempotent confirms Close on an unconnected client is a safe no-op.
func TestCloseIsIdempotent(t *testing.T) {
	c, err := claude.NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if err := c.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}

	if err := c.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// TestReExportedConstructorsRoundTrip exercises the re-exported MCP and option
// constructors so the public surface stays wired to the internals.
func TestReExportedConstructorsRoundTrip(t *testing.T) {
	tool, err := claude.NewTool(
		"greet",
		func(_ context.Context, _ json.RawMessage) (*claude.ToolResult, error) {
			return &claude.ToolResult{Content: []any{map[string]any{"type": "text", "text": "hi"}}}, nil
		},
		claude.WithToolDescription("greets"),
		claude.WithToolInputSchema(json.RawMessage(`{"type":"object"}`)),
	)
	if err != nil {
		t.Fatalf("NewTool: %v", err)
	}

	if tool.Name != "greet" || tool.Description != "greets" {
		t.Fatalf("tool not configured: %+v", tool)
	}

	server := claude.CreateSdkMcpServer("calc", "1.0.0", []*claude.SdkMcpTool{tool})
	if server.Type != "sdk" || server.Name != "calc" || len(server.Tools) != 1 {
		t.Fatalf("server not configured: %+v", server)
	}

	opts, err := claude.NewOptions(
		claude.WithModel("claude-sonnet-4-5"),
		claude.WithMCPServers(map[string]claude.McpServerConfig{"calc": server}),
		claude.WithSkills(claude.SkillsAll()),
		claude.WithPermissionMode(claude.ModeAcceptEdits),
	)
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	if opts.Model != "claude-sonnet-4-5" || opts.PermissionMode != claude.ModeAcceptEdits {
		t.Fatalf("options not configured: %+v", opts)
	}
}

// TestProjectKeyForDirectoryDeterministic confirms the re-exported project-key
// helper is stable for a directory.
func TestProjectKeyForDirectoryDeterministic(t *testing.T) {
	a := claude.ProjectKeyForDirectory("/tmp/example/project")
	b := claude.ProjectKeyForDirectory("/tmp/example/project")

	if a == "" || a != b {
		t.Fatalf("project key not deterministic: %q vs %q", a, b)
	}
}

// TestSessionStoreFreeFunctions exercises the re-exported store-backed helpers
// against the in-memory store to confirm the public wrappers reach the
// internals.
func TestSessionStoreFreeFunctions(t *testing.T) {
	ctx := context.Background()
	store := claude.NewInMemorySessionStore()
	dir := "/tmp/claude-public-test"

	sessionID := "11111111-2222-4333-8444-555555555555"
	key := claude.SessionKey{ProjectKey: claude.ProjectKeyForDirectory(dir), SessionID: sessionID}

	entry := json.RawMessage(`{"type":"user","uuid":"u1","sessionId":"` + sessionID +
		`","timestamp":"2024-01-01T00:00:00.000Z","message":{"role":"user","content":"hello world"}}`)
	if err := store.Append(ctx, key, []claude.SessionStoreEntry{entry}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	if err := claude.RenameSessionViaStore(ctx, store, sessionID, "Renamed", dir); err != nil {
		t.Fatalf("RenameSessionViaStore: %v", err)
	}

	infos, err := claude.ListSessionsFromStore(ctx, store, dir, nil, 0)
	if err != nil {
		t.Fatalf("ListSessionsFromStore: %v", err)
	}

	if len(infos) != 1 || infos[0].SessionID != sessionID {
		t.Fatalf("ListSessionsFromStore = %+v, want one entry for %s", infos, sessionID)
	}

	if infos[0].Summary != "Renamed" {
		t.Fatalf("summary = %q, want Renamed (custom title wins)", infos[0].Summary)
	}
}

func isConnErr(t *testing.T, err error) bool {
	t.Helper()

	if err == nil {
		return false
	}

	var connErr *claude.CLIConnectionError

	return errors.As(err, &connErr)
}
