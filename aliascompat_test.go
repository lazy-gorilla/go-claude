package claude_test

import (
	"errors"
	"reflect"
	"testing"

	claude "github.com/lazy-gorilla/go-claude"
	"github.com/lazy-gorilla/go-claude/config"
	"github.com/lazy-gorilla/go-claude/conversation"
	"github.com/lazy-gorilla/go-claude/hook"
	"github.com/lazy-gorilla/go-claude/mcpserver"
	"github.com/lazy-gorilla/go-claude/permission"
	"github.com/lazy-gorilla/go-claude/sdkerr"
	"github.com/lazy-gorilla/go-claude/session"
	"github.com/lazy-gorilla/go-claude/transport"
)

// Compile-time pins: every root alias must remain identical to its public
// package target. A failure here means a restructure broke type identity —
// which is an API break even though aliases are "transparent".
var (
	_ claude.ResultMessage    = conversation.ResultMessage{}
	_ claude.AssistantMessage = conversation.AssistantMessage{}
	_ claude.UserMessage      = conversation.UserMessage{}
	_ claude.SystemMessage    = conversation.SystemMessage{}
	_ claude.StreamEvent      = conversation.StreamEvent{}
	_ claude.TextBlock        = conversation.TextBlock{}
	_ claude.ImageBlock       = conversation.ImageBlock{}
	_ claude.ImageSource      = conversation.ImageSource{}
	_ claude.ThinkingBlock    = conversation.ThinkingBlock{}
	_ claude.ToolUseBlock     = conversation.ToolUseBlock{}
	_ claude.ToolResultBlock  = conversation.ToolResultBlock{}
	_ claude.RawBlock         = conversation.RawBlock{}
	_ claude.Usage            = conversation.Usage{}
	_ claude.ModelUsage       = conversation.ModelUsage{}

	_ claude.Options = config.Options{}

	_ claude.HookMatcher = hook.Matcher{}
	_ claude.HookInput   = hook.Input{}

	_ claude.PermissionResultAllow = permission.ResultAllow{}
	_ claude.PermissionResultDeny  = permission.ResultDeny{}
	_ claude.PermissionUpdate      = permission.Update{}

	_ claude.SdkMcpTool         = mcpserver.SdkMcpTool{}
	_ claude.McpSdkServerConfig = mcpserver.SDKServerConfig{}
	_ claude.McpStatusResponse  = mcpserver.StatusResponse{}
	_ claude.ToolResult         = mcpserver.ToolResult{}

	_ claude.SessionKey        = session.Key{}
	_ claude.SDKSessionInfo    = session.SDKSessionInfo{}
	_ claude.SessionMessage    = session.Message{}
	_ claude.SessionStoreEntry = session.StoreEntry(nil)

	_ claude.Transport = transport.Transport(nil)

	_ error = (*claude.ProcessError)(nil)
	_ error = (*claude.CLINotFoundError)(nil)
	_ error = (*claude.CLIConnectionError)(nil)
	_ error = (*claude.CLIJSONDecodeError)(nil)
	_ error = (*claude.MessageParseError)(nil)
	_ error = (*claude.TurnError)(nil)
	_ error = (*claude.ControlProtocolError)(nil)
	_ error = (*claude.ConfigError)(nil)
	_ error = (*claude.ValidationError)(nil)
	_ error = (*claude.SessionError)(nil)
)

// TestSentinelIdentity confirms the root sentinel is the same runtime instance
// as the sdkerr one, so errors.Is chains built before the restructure hold.
func TestSentinelIdentity(t *testing.T) {
	if !errors.Is(claude.ErrClaudeSDK, sdkerr.ErrClaudeSDK) {
		t.Fatal("claude.ErrClaudeSDK must be the sdkerr.ErrClaudeSDK instance")
	}

	if claude.ErrClaudeSDK != sdkerr.ErrClaudeSDK {
		t.Fatal("sentinels must be the identical var, not merely equivalent")
	}
}

// TestAliasTypeIdentity spot-checks reflect-level identity through the alias.
func TestAliasTypeIdentity(t *testing.T) {
	if reflect.TypeOf(claude.ResultMessage{}) != reflect.TypeOf(conversation.ResultMessage{}) {
		t.Fatal("claude.ResultMessage and conversation.ResultMessage diverged")
	}

	if reflect.TypeOf(claude.Options{}) != reflect.TypeOf(config.Options{}) {
		t.Fatal("claude.Options and config.Options diverged")
	}
}
