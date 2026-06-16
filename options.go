package claude

import (
	"encoding/json"

	"github.com/lazy-gorilla/go-claude/config"
)

// Options is the ClaudeAgentOptions aggregate: every query option for a Claude
// SDK session. Construct it with NewOptions plus With* functional options, or
// build the struct literal directly.
type Options = config.Options

// Option mutates an Options during NewOptions.
type Option = config.Option

// NewOptions builds an Options, applies the functional options in order, and
// runs cross-field validation.
func NewOptions(opts ...Option) (*Options, error) {
	return config.NewOptions(opts...)
}

// --- Supporting option types ------------------------------------------------

// SettingSource names a filesystem settings layer the CLI may load.
type SettingSource = config.SettingSource

// Setting source literals.
const (
	SourceUser    = config.SourceUser
	SourceProject = config.SourceProject
	SourceLocal   = config.SourceLocal
)

// SdkBeta names a beta feature header.
type SdkBeta = config.SdkBeta

// BetaContext1M enables the 1M-token context window (Sonnet 4/4.5 only).
const BetaContext1M = config.BetaContext1M

// Skills is the tri-state skills selector for the main session.
type Skills = config.Skills

// SkillsUnset is the default tri-state: no SDK skills auto-configuration.
func SkillsUnset() Skills { return config.SkillsUnset() }

// SkillsNone suppresses every skill from the model's listing.
func SkillsNone() Skills { return config.SkillsNone() }

// SkillsAll enables every discovered skill.
func SkillsAll() Skills { return config.SkillsAll() }

// SkillsNamed enables only the listed skills.
func SkillsNamed(names ...string) Skills { return config.SkillsNamed(names...) }

// ToolsSelection is the base built-in tool set for Options.Tools.
type ToolsSelection = config.ToolsSelection

// ToolsList selects an explicit set of built-in tool names (empty disables all).
func ToolsList(names ...string) *ToolsSelection { return config.ToolsList(names...) }

// ToolsPresetClaudeCode selects the "claude_code" tools preset.
func ToolsPresetClaudeCode() *ToolsSelection { return config.ToolsPresetClaudeCode() }

// OutputFormat is the structured-output configuration for Options.OutputFormat.
type OutputFormat = config.OutputFormat

// JSONSchemaOutput constructs an OutputFormat of type "json_schema".
func JSONSchemaOutput(schema json.RawMessage) *OutputFormat { return config.JSONSchemaOutput(schema) }

// SystemPrompt is the sealed union for Options.SystemPrompt.
type SystemPrompt = config.SystemPrompt

// SystemPromptString is a fully custom system prompt supplied verbatim.
type SystemPromptString = config.SystemPromptString

// SystemPromptPreset selects a built-in preset, optionally appending custom
// instructions.
type SystemPromptPreset = config.SystemPromptPreset

// SystemPromptFile loads the system prompt from a file path.
type SystemPromptFile = config.SystemPromptFile

// ThinkingConfig is the sealed union for Options.Thinking.
type ThinkingConfig = config.ThinkingConfig

// ThinkingConfigAdaptive lets Claude decide when and how much to think.
type ThinkingConfigAdaptive = config.ThinkingConfigAdaptive

// ThinkingConfigEnabled sets a fixed thinking-token budget.
type ThinkingConfigEnabled = config.ThinkingConfigEnabled

// ThinkingConfigDisabled turns off extended thinking.
type ThinkingConfigDisabled = config.ThinkingConfigDisabled

// EffortLevel guides how much effort Claude puts into its response.
type EffortLevel = config.EffortLevel

// Effort level literals.
const (
	EffortLow       = config.EffortLow
	EffortMedium    = config.EffortMedium
	EffortHigh      = config.EffortHigh
	EffortXHigh     = config.EffortXHigh
	EffortMax       = config.EffortMax
	EffortUltracode = config.EffortUltracode
)

// ThinkingDisplay controls whether thinking text is summarized or omitted.
type ThinkingDisplay = config.ThinkingDisplay

// Thinking display literals.
const (
	ThinkingDisplaySummarized = config.ThinkingDisplaySummarized
	ThinkingDisplayOmitted    = config.ThinkingDisplayOmitted
)

// AgentMemory selects which memory scope a programmatically-defined agent reads.
type AgentMemory = config.AgentMemory

// Agent memory scope literals.
const (
	AgentMemoryUser    = config.AgentMemoryUser
	AgentMemoryProject = config.AgentMemoryProject
	AgentMemoryLocal   = config.AgentMemoryLocal
)

// AgentDefinition programmatically defines a custom subagent.
type AgentDefinition = config.AgentDefinition

// SandboxSettings configures how Claude Code sandboxes bash commands.
type SandboxSettings = config.SandboxSettings

// SandboxNetworkConfig is the network section of SandboxSettings.
type SandboxNetworkConfig = config.SandboxNetworkConfig

// SandboxIgnoreViolations lists violations to ignore in the sandbox.
type SandboxIgnoreViolations = config.SandboxIgnoreViolations

// SdkPluginConfig loads a local plugin for the session.
type SdkPluginConfig = config.SdkPluginConfig

// LocalPlugin constructs an SdkPluginConfig of type "local" for the given path.
func LocalPlugin(path string) SdkPluginConfig { return config.LocalPlugin(path) }

// --- Functional option setters ----------------------------------------------

// WithAllowedTools sets the auto-allowed tool names.
func WithAllowedTools(tools ...string) Option { return config.WithAllowedTools(tools...) }

// WithDisallowedTools sets the disallowed tool names.
func WithDisallowedTools(tools ...string) Option { return config.WithDisallowedTools(tools...) }

// WithTools sets the base built-in tool selection.
func WithTools(sel *ToolsSelection) Option { return config.WithTools(sel) }

// WithSystemPrompt sets the system-prompt union.
func WithSystemPrompt(sp SystemPrompt) Option { return config.WithSystemPrompt(sp) }

// WithMCPServers sets the MCP server configurations.
func WithMCPServers(servers map[string]McpServerConfig) Option { return config.WithMCPServers(servers) }

// WithStrictMCPConfig toggles --strict-mcp-config.
func WithStrictMCPConfig(v bool) Option { return config.WithStrictMCPConfig(v) }

// WithPermissionMode sets the global permission mode.
func WithPermissionMode(m PermissionMode) Option { return config.WithPermissionMode(m) }

// WithPermissionPromptToolName routes permission prompts through an MCP tool.
func WithPermissionPromptToolName(name string) Option {
	return config.WithPermissionPromptToolName(name)
}

// WithCanUseTool sets the custom permission callback.
func WithCanUseTool(cb CanUseTool) Option { return config.WithCanUseTool(cb) }

// WithContinueConversation toggles continuing the most recent conversation.
func WithContinueConversation(v bool) Option { return config.WithContinueConversation(v) }

// WithResume sets the session ID to resume.
func WithResume(sessionID string) Option { return config.WithResume(sessionID) }

// WithSessionID forces a specific session ID.
func WithSessionID(id string) Option { return config.WithSessionID(id) }

// WithForkSession toggles forking a resumed session.
func WithForkSession(v bool) Option { return config.WithForkSession(v) }

// WithMaxTurns caps conversation turns.
func WithMaxTurns(n int) Option { return config.WithMaxTurns(n) }

// WithMaxBudgetUSD caps spend in USD.
func WithMaxBudgetUSD(usd float64) Option { return config.WithMaxBudgetUSD(usd) }

// WithModel sets the Claude model.
func WithModel(model string) Option { return config.WithModel(model) }

// WithFallbackModel sets the fallback model.
func WithFallbackModel(model string) Option { return config.WithFallbackModel(model) }

// WithBetas sets the beta feature headers.
func WithBetas(betas ...SdkBeta) Option { return config.WithBetas(betas...) }

// WithCWD sets the working directory.
func WithCWD(dir string) Option { return config.WithCWD(dir) }

// WithAddDirs sets additional accessible directories.
func WithAddDirs(dirs ...string) Option { return config.WithAddDirs(dirs...) }

// WithEnv sets extra environment variables.
func WithEnv(env map[string]string) Option { return config.WithEnv(env) }

// WithUser sets the subprocess user identifier.
func WithUser(user string) Option { return config.WithUser(user) }

// WithSettings sets the settings JSON string or file path.
func WithSettings(settings string) Option { return config.WithSettings(settings) }

// WithSandbox sets the sandbox configuration.
func WithSandbox(s *SandboxSettings) Option { return config.WithSandbox(s) }

// WithSettingSources sets the filesystem settings layers (nil = all, empty =
// isolation, a list = subset).
func WithSettingSources(sources []SettingSource) Option { return config.WithSettingSources(sources) }

// WithHooks sets the lifecycle hooks.
func WithHooks(hooks map[HookEvent][]HookMatcher) Option { return config.WithHooks(hooks) }

// WithAgents sets the programmatic agent definitions.
func WithAgents(agents map[string]AgentDefinition) Option { return config.WithAgents(agents) }

// WithPlugins sets the local plugins.
func WithPlugins(plugins ...SdkPluginConfig) Option { return config.WithPlugins(plugins...) }

// WithSkills sets the tri-state skills selector.
func WithSkills(s Skills) Option { return config.WithSkills(s) }

// WithThinking sets the thinking config.
func WithThinking(t ThinkingConfig) Option { return config.WithThinking(t) }

// WithMaxThinkingTokens sets the deprecated thinking budget.
func WithMaxThinkingTokens(n int) Option { return config.WithMaxThinkingTokens(n) }

// WithEffort sets the response effort level.
func WithEffort(e EffortLevel) Option { return config.WithEffort(e) }

// WithIncludePartialMessages toggles --include-partial-messages.
func WithIncludePartialMessages(v bool) Option { return config.WithIncludePartialMessages(v) }

// WithIncludeHookEvents toggles --include-hook-events.
func WithIncludeHookEvents(v bool) Option { return config.WithIncludeHookEvents(v) }

// WithExtraArgs sets raw extra CLI flags.
func WithExtraArgs(args map[string]*string) Option { return config.WithExtraArgs(args) }

// WithMaxBufferSize caps stdout buffering.
func WithMaxBufferSize(n int) Option { return config.WithMaxBufferSize(n) }

// WithStderr sets the stderr line callback.
func WithStderr(cb func(string)) Option { return config.WithStderr(cb) }

// WithSessionStore sets the transcript-mirror store.
func WithSessionStore(store SessionStore) Option { return config.WithSessionStore(store) }

// WithSessionStoreFlush sets the mirror flush mode.
func WithSessionStoreFlush(m SessionStoreFlushMode) Option { return config.WithSessionStoreFlush(m) }

// WithOutputFormat sets the structured-output configuration.
func WithOutputFormat(f *OutputFormat) Option { return config.WithOutputFormat(f) }

// WithEnableFileCheckpointing toggles file checkpointing.
func WithEnableFileCheckpointing(v bool) Option { return config.WithEnableFileCheckpointing(v) }

// WithCLIPath overrides the CLI executable path.
func WithCLIPath(path string) Option { return config.WithCLIPath(path) }

// WithStrictVersionCheck makes a below-minimum CLI version a connect error
// (*VersionMismatchError) instead of a non-fatal warning.
func WithStrictVersionCheck(v bool) Option { return config.WithStrictVersionCheck(v) }

// WithTransport overrides the default subprocess transport with a custom
// Transport implementation. The supplied transport is used as-is: Connect
// connects it, the engine reads/writes frames over it, and Close closes it.
// Use it to drive the SDK against a fake CLI in tests (see the claudetest
// package) or to reach a remote claude process.
func WithTransport(tr Transport) Option { return config.WithTransport(tr) }
