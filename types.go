package claude

import (
	"context"
	"encoding/json"

	"github.com/lazy-gorilla/go-claude/conversation"
	"github.com/lazy-gorilla/go-claude/hook"
	"github.com/lazy-gorilla/go-claude/mcpserver"
	"github.com/lazy-gorilla/go-claude/permission"
	"github.com/lazy-gorilla/go-claude/session"
)

// --- Messages (the sealed Message union) ------------------------------------

// Message is the sealed union of top-level messages the CLI emits. Consume via
// a type switch on the concrete pointer types (*UserMessage, *AssistantMessage,
// *SystemMessage, *ResultMessage, *StreamEvent).
type Message = conversation.Message

// UserMessage is a user turn.
type UserMessage = conversation.UserMessage

// AssistantMessage is an assistant turn carrying content blocks.
type AssistantMessage = conversation.AssistantMessage

// SystemMessage is a system frame whose Subtype re-routes interpretation.
type SystemMessage = conversation.SystemMessage

// ResultMessage is the terminal frame of a turn.
type ResultMessage = conversation.ResultMessage

// Usage is the aggregate token accounting for a turn (snake_case wire form).
type Usage = conversation.Usage

// ModelUsage is one per-model accounting entry (camelCase wire form — the CLI
// emits a different shape than the top-level usage object).
type ModelUsage = conversation.ModelUsage

// StreamEvent is a partial-message update delivered when partial messages are
// enabled.
type StreamEvent = conversation.StreamEvent

// DeferredToolUse describes a tool call deferred for later resolution.
type DeferredToolUse = conversation.DeferredToolUse

// --- Content blocks (the sealed ContentBlock union) -------------------------

// ContentBlock is the sealed union of blocks inside a message's content array.
type ContentBlock = conversation.ContentBlock

// TextBlock is a plain text content block.
type TextBlock = conversation.TextBlock

// ImageBlock is an image content block inside a user message.
type ImageBlock = conversation.ImageBlock

// ImageSource is the payload of an ImageBlock — a base64-encoded image and
// its media type.
type ImageSource = conversation.ImageSource

// ThinkingBlock carries the model's reasoning and its signature.
type ThinkingBlock = conversation.ThinkingBlock

// ToolUseBlock is a request by the model to invoke a tool.
type ToolUseBlock = conversation.ToolUseBlock

// ToolResultBlock carries the result of a tool invocation.
type ToolResultBlock = conversation.ToolResultBlock

// ServerToolUseBlock is a server-executed tool invocation (web search, etc.).
type ServerToolUseBlock = conversation.ServerToolUseBlock

// ServerToolResultBlock carries the result of a server-side tool.
type ServerToolResultBlock = conversation.ServerToolResultBlock

// RawBlock preserves content blocks whose type the SDK does not model yet.
type RawBlock = conversation.RawBlock

// ServerToolName enumerates the server-side tools the CLI may surface.
type ServerToolName = conversation.ServerToolName

// Server-side tool name literals.
const (
	ServerToolAdvisor                 = conversation.ServerToolAdvisor
	ServerToolWebSearch               = conversation.ServerToolWebSearch
	ServerToolWebFetch                = conversation.ServerToolWebFetch
	ServerToolCodeExecution           = conversation.ServerToolCodeExecution
	ServerToolBashCodeExecution       = conversation.ServerToolBashCodeExecution
	ServerToolTextEditorCodeExecution = conversation.ServerToolTextEditorCodeExecution
	ServerToolSearchRegex             = conversation.ServerToolSearchRegex
	ServerToolSearchBM25              = conversation.ServerToolSearchBM25
)

// --- Permission round-trip --------------------------------------------------

// PermissionMode is the global tool-permission policy. The empty string means
// unset.
type PermissionMode = permission.Mode

// Permission mode literals.
const (
	ModeDefault           = permission.ModeDefault
	ModeAcceptEdits       = permission.ModeAcceptEdits
	ModePlan              = permission.ModePlan
	ModeBypassPermissions = permission.ModeBypassPermissions
	ModeDontAsk           = permission.ModeDontAsk
	ModeAuto              = permission.ModeAuto
)

// PermissionBehavior is the effect a permission rule grants.
type PermissionBehavior = permission.Behavior

// Permission behavior literals.
const (
	BehaviorAllow = permission.BehaviorAllow
	BehaviorDeny  = permission.BehaviorDeny
	BehaviorAsk   = permission.BehaviorAsk
)

// CanUseTool is the permission callback invoked when the CLI classifies a tool
// as "ask". It is mutually exclusive with Options.PermissionPromptToolName and
// requires streaming mode (use Client, not the one-shot Query, for a string
// prompt with CanUseTool — see Client.Connect).
type CanUseTool = permission.CanUseTool

// ToolPermissionContext carries the metadata the CLI attaches to a can_use_tool
// request.
type ToolPermissionContext = permission.ToolPermissionContext

// PermissionResult is the sealed result of a permission decision.
type PermissionResult = permission.Result

// PermissionResultAllow allows the tool call, optionally rewriting its input
// and attaching persistent permission updates.
type PermissionResultAllow = permission.ResultAllow

// PermissionResultDeny blocks the tool call and optionally interrupts the turn.
type PermissionResultDeny = permission.ResultDeny

// PermissionUpdate is a tagged permission mutation that rides on an allow
// decision ("allow + remember").
type PermissionUpdate = permission.Update

// PermissionRuleValue names a tool and an optional rule-content matcher.
type PermissionRuleValue = permission.RuleValue

// PermissionUpdateType discriminates the kinds of permission mutation.
type PermissionUpdateType = permission.UpdateType

// Permission update type literals.
const (
	UpdateAddRules          = permission.UpdateAddRules
	UpdateReplaceRules      = permission.UpdateReplaceRules
	UpdateRemoveRules       = permission.UpdateRemoveRules
	UpdateSetMode           = permission.UpdateSetMode
	UpdateAddDirectories    = permission.UpdateAddDirectories
	UpdateRemoveDirectories = permission.UpdateRemoveDirectories
)

// PermissionUpdateDestination is where a permission update is persisted.
type PermissionUpdateDestination = permission.UpdateDestination

// Permission update destination literals.
const (
	DestUserSettings    = permission.DestUserSettings
	DestProjectSettings = permission.DestProjectSettings
	DestLocalSettings   = permission.DestLocalSettings
	DestSession         = permission.DestSession
)

// --- Hooks ------------------------------------------------------------------

// HookEvent is a lifecycle event name.
type HookEvent = hook.Event

// Hook event literals.
const (
	HookPreToolUse         = hook.PreToolUse
	HookPostToolUse        = hook.PostToolUse
	HookPostToolUseFailure = hook.PostToolUseFailure
	HookUserPromptSubmit   = hook.UserPromptSubmit
	HookStop               = hook.Stop
	HookSubagentStop       = hook.SubagentStop
	HookPreCompact         = hook.PreCompact
	HookNotification       = hook.Notification
	HookSubagentStart      = hook.SubagentStart
	HookPermissionRequest  = hook.PermissionRequest
)

// HookMatcher subscribes callbacks to an event. A nil Matcher matches every
// invocation; otherwise it is a tool-name glob (e.g. "Write|Edit").
type HookMatcher = hook.Matcher

// HookCallback runs for a matched hook event and returns the directive the CLI
// should apply.
type HookCallback = hook.Callback

// HookContext carries hook invocation metadata.
type HookContext = hook.Context

// HookInput is the payload delivered to a hook callback. Typed per-event fields
// are decoded on demand from Raw via Decode.
type HookInput = hook.Input

// HookJSONOutput is the sealed return of a hook callback: either a synchronous
// directive or an async deferral.
type HookJSONOutput = hook.JSONOutput

// SyncHookJSONOutput is the immediate hook directive form.
type SyncHookJSONOutput = hook.SyncHookJSONOutput

// AsyncHookJSONOutput defers the hook for a later result.
type AsyncHookJSONOutput = hook.AsyncHookJSONOutput

// PreToolUseHookSpecificOutput influences the permission decision from a
// PreToolUse hook.
type PreToolUseHookSpecificOutput = hook.PreToolUseHookSpecificOutput

// PostToolUseHookSpecificOutput replaces tool output after execution.
type PostToolUseHookSpecificOutput = hook.PostToolUseHookSpecificOutput

// --- MCP --------------------------------------------------------------------

// McpServerConfig is the sealed union of MCP server configurations.
type McpServerConfig = mcpserver.ServerConfig

// McpStdioServerConfig launches an MCP server as a subprocess over stdio.
type McpStdioServerConfig = mcpserver.StdioServerConfig

// McpSSEServerConfig connects to a remote MCP server via Server-Sent Events.
type McpSSEServerConfig = mcpserver.SSEServerConfig

// McpHttpServerConfig connects to a remote MCP server via HTTP (streamable).
type McpHttpServerConfig = mcpserver.HTTPServerConfig

// McpSdkServerConfig registers an in-process SDK MCP server.
type McpSdkServerConfig = mcpserver.SDKServerConfig

// SdkMcpTool is the definition of a single in-process MCP tool.
type SdkMcpTool = mcpserver.SdkMcpTool

// ToolOption is a functional option for NewTool.
type ToolOption = mcpserver.ToolOption

// ToolResult is the value returned by a tool handler.
type ToolResult = mcpserver.ToolResult

// McpServerStatus is the per-server entry inside a McpStatusResponse.
type McpServerStatus = mcpserver.ServerStatus

// McpStatusResponse is the top-level response from the mcp_status control
// request.
type McpStatusResponse = mcpserver.StatusResponse

// McpServerInfo carries the server name and version from the MCP initialize
// handshake.
type McpServerInfo = mcpserver.ServerInfo

// McpToolInfo describes a single tool reported by an MCP server in a status
// response.
type McpToolInfo = mcpserver.ToolInfo

// McpToolAnnotations holds optional semantic annotations for an MCP tool.
type McpToolAnnotations = mcpserver.ToolAnnotations

// McpServerConnectionStatus is the current connection state of an MCP server.
type McpServerConnectionStatus = mcpserver.ServerConnectionStatus

// MCP server connection status literals.
const (
	StatusConnected = mcpserver.StatusConnected
	StatusFailed    = mcpserver.StatusFailed
	StatusNeedsAuth = mcpserver.StatusNeedsAuth
	StatusPending   = mcpserver.StatusPending
	StatusDisabled  = mcpserver.StatusDisabled
)

// NewTool constructs a SdkMcpTool from a name and handler, applying any options.
func NewTool(
	name string,
	handler func(ctx context.Context, args json.RawMessage) (*ToolResult, error),
	opts ...ToolOption,
) (*SdkMcpTool, error) {
	return mcpserver.NewTool(name, handler, opts...)
}

// NewToolFor constructs a SdkMcpTool whose JSON Schema is derived from T by
// reflection and whose handler receives typed, already-unmarshaled args —
// no hand-written schema strings, no manual json.Unmarshal:
//
//	type AddArgs struct {
//	    A float64 `json:"a" jsonschema:"description=first addend"`
//	    B float64 `json:"b"`
//	}
//
//	add, err := claude.NewToolFor("add", "Add two numbers",
//	    func(ctx context.Context, args AddArgs) (*claude.ToolResult, error) {
//	        return claude.TextResult(fmt.Sprintf("%g", args.A+args.B)), nil
//	    })
//
// Malformed model arguments are answered with an isError tool result naming
// the problem so the model can self-correct. NewTool remains the raw escape
// hatch for hand-written schemas.
func NewToolFor[T any](
	name, description string,
	handler func(ctx context.Context, args T) (*ToolResult, error),
	opts ...ToolOption,
) (*SdkMcpTool, error) {
	return mcpserver.ToolFor(name, description, handler, opts...)
}

// WithToolDescription sets the tool description.
func WithToolDescription(d string) ToolOption {
	return mcpserver.WithDescription(d)
}

// WithToolInputSchema sets the tool's JSON Schema (must be valid JSON).
func WithToolInputSchema(schema json.RawMessage) ToolOption {
	return mcpserver.WithInputSchema(schema)
}

// CreateSdkMcpServer builds an in-process SDK MCP server from a name, version,
// and tool set, mirroring the Python create_sdk_mcp_server.
func CreateSdkMcpServer(name, version string, tools []*SdkMcpTool) *McpSdkServerConfig {
	return mcpserver.CreateSdkMcpServer(name, version, tools)
}

// --- Sessions ---------------------------------------------------------------

// SessionStore is the base adapter for mirroring session transcripts to
// external storage. Only Append and Load are required; the remaining
// capabilities are separate optional interfaces probed at runtime.
type SessionStore = session.Store

// ListableStore enumerates sessions for a project_key with their modification
// times.
type ListableStore = session.ListableStore

// SummarizableStore returns the incrementally-maintained summaries for all
// sessions in one call.
type SummarizableStore = session.SummarizableStore

// DeletableStore deletes a session, cascading to subkeys for a main transcript.
type DeletableStore = session.DeletableStore

// SubkeyListableStore lists all subpath keys under a session.
type SubkeyListableStore = session.SubkeyListableStore

// SessionKey identifies a session transcript or subagent transcript in a store.
type SessionKey = session.Key

// SessionListSubkeysKey is the key argument to SubkeyListableStore.ListSubkeys.
type SessionListSubkeysKey = session.ListSubkeysKey

// SessionStoreEntry is one JSONL transcript line as a permissive pass-through
// blob.
type SessionStoreEntry = session.StoreEntry

// SessionStoreListEntry is one entry returned by ListableStore.ListSessions.
type SessionStoreListEntry = session.StoreListEntry

// SessionSummaryEntry is an incrementally-maintained session summary.
type SessionSummaryEntry = session.SummaryEntry

// SessionStoreFlushMode controls when transcript-mirror entries are flushed.
type SessionStoreFlushMode = session.StoreFlushMode

// Session-store flush mode literals.
const (
	FlushBatched = session.FlushBatched
	FlushEager   = session.FlushEager
)

// SDKSessionInfo is session metadata returned by the listing functions.
type SDKSessionInfo = session.SDKSessionInfo

// SessionMessage is a user or assistant message from a session transcript.
type SessionMessage = session.Message

// ForkSessionResult is the result of a fork operation.
type ForkSessionResult = session.ForkSessionResult

// ImportOptions configures ImportSessionToStore.
type ImportOptions = session.ImportOptions

// MirrorErrorCallback is invoked when a mirror batch is dropped after retries.
type MirrorErrorCallback = session.MirrorErrorCallback

// InMemorySessionStore is the reference SessionStore for testing and
// development.
type InMemorySessionStore = session.InMemorySessionStore

// NewInMemorySessionStore returns an empty InMemorySessionStore implementing
// every optional capability interface.
func NewInMemorySessionStore() *InMemorySessionStore {
	return session.NewInMemorySessionStore()
}

// ProjectKeyForDirectory derives the SessionStore project_key for a directory,
// matching the CLI's project directory naming.
func ProjectKeyForDirectory(dir string) string {
	return session.ProjectKeyForDirectory(dir)
}

// ListSessions lists the local Claude Code session history for a directory,
// newest first, by scanning ~/.claude/projects/<project_key>/*.jsonl (honoring
// CLAUDE_CONFIG_DIR). A missing project directory yields an empty slice, not an
// error. Use limit/offset to page; pass limit nil for all.
func ListSessions(directory string, limit *int, offset int) ([]SDKSessionInfo, error) {
	return session.ListSessions(directory, limit, offset)
}

// GetSessionInfo reads metadata for a single local session transcript,
// returning nil when it does not exist or is metadata-only.
func GetSessionInfo(directory, sessionID string) (*SDKSessionInfo, error) {
	return session.GetSessionInfo(directory, sessionID)
}

// GetSessionMessages reads a local session transcript and returns its main
// conversation chain as user/assistant messages, applying offset/limit.
func GetSessionMessages(directory, sessionID string, limit *int, offset int) ([]SessionMessage, error) {
	return session.GetSessionMessages(directory, sessionID, limit, offset)
}

// FoldSessionSummary folds a batch of appended entries into the running summary
// for key. Stores call it from inside Append.
func FoldSessionSummary(prev *SessionSummaryEntry, key SessionKey, entries []SessionStoreEntry) SessionSummaryEntry {
	return session.FoldSessionSummary(prev, key, entries)
}

// ImportSessionToStore replays a local session transcript into a SessionStore.
func ImportSessionToStore(ctx context.Context, store SessionStore, sessionID string, opts ImportOptions) error {
	return session.ImportSessionToStore(ctx, store, sessionID, opts)
}

// ListSessionsFromStore lists sessions from a SessionStore, sorted by
// LastModified descending.
func ListSessionsFromStore(ctx context.Context, store SessionStore, directory string, limit *int, offset int) ([]SDKSessionInfo, error) {
	return session.ListSessionsFromStore(ctx, store, directory, limit, offset)
}

// GetSessionInfoFromStore reads metadata for a single session from a store.
func GetSessionInfoFromStore(ctx context.Context, store SessionStore, sessionID, directory string) (*SDKSessionInfo, error) {
	return session.GetSessionInfoFromStore(ctx, store, sessionID, directory)
}

// GetSessionMessagesFromStore reads a session's conversation messages from a
// store.
func GetSessionMessagesFromStore(ctx context.Context, store SessionStore, sessionID, directory string, limit *int, offset int) ([]SessionMessage, error) {
	return session.GetSessionMessagesFromStore(ctx, store, sessionID, directory, limit, offset)
}

// ListSubagentsFromStore lists subagent IDs for a session from a store.
func ListSubagentsFromStore(ctx context.Context, store SessionStore, sessionID, directory string) ([]string, error) {
	return session.ListSubagentsFromStore(ctx, store, sessionID, directory)
}

// GetSubagentMessagesFromStore reads a subagent's conversation messages from a
// store.
func GetSubagentMessagesFromStore(ctx context.Context, store SessionStore, sessionID, agentID, directory string, limit *int, offset int) ([]SessionMessage, error) {
	return session.GetSubagentMessagesFromStore(ctx, store, sessionID, agentID, directory, limit, offset)
}

// RenameSessionViaStore renames a session by appending a custom-title entry to
// a SessionStore.
func RenameSessionViaStore(ctx context.Context, store SessionStore, sessionID, title, directory string) error {
	return session.RenameSessionViaStore(ctx, store, sessionID, title, directory)
}

// TagSessionViaStore tags (or clears) a session via a SessionStore.
func TagSessionViaStore(ctx context.Context, store SessionStore, sessionID, tag string, clear bool, directory string) error {
	return session.TagSessionViaStore(ctx, store, sessionID, tag, clear, directory)
}

// DeleteSessionViaStore deletes a session from a store (no-op for append-only
// backends).
func DeleteSessionViaStore(ctx context.Context, store SessionStore, sessionID, directory string) error {
	return session.DeleteSessionViaStore(ctx, store, sessionID, directory)
}

// ForkSessionViaStore forks a session into a new branch with fresh UUIDs via a
// store.
func ForkSessionViaStore(ctx context.Context, store SessionStore, sessionID, directory, upToID, title string) (ForkSessionResult, error) {
	return session.ForkSessionViaStore(ctx, store, sessionID, directory, upToID, title)
}
