package config

import (
	"github.com/lazy-gorilla/go-claude/hook"
	"github.com/lazy-gorilla/go-claude/mcpserver"
	"github.com/lazy-gorilla/go-claude/permission"
	"github.com/lazy-gorilla/go-claude/session"
)

// SettingSource names a filesystem settings layer the CLI may load. Values are
// the exact wire literals.
type SettingSource = string

// SettingSource values (filesystem settings layers).
const (
	SourceUser    SettingSource = "user"
	SourceProject SettingSource = "project"
	SourceLocal   SettingSource = "local"
)

// SdkBeta names a beta feature header. Values are the exact wire literals.
type SdkBeta = string

// BetaContext1M enables the 1M-token context window (Sonnet 4/4.5 only).
const BetaContext1M SdkBeta = "context-1m-2025-08-07"

// skillsAll is the sentinel Skills value meaning "enable every discovered
// skill", mirroring Python's Literal["all"].
const skillsAll = "all"

// Skills is the tri-state skills selector for the main session, mirroring
// Python's list[str] | Literal["all"] | None. Build it with the constructors:
//
//   - zero value / SkillsUnset(): nil — no SDK auto-configuration (NOT "off").
//   - SkillsNone():               [] — suppress every skill from the listing.
//   - SkillsAll():                "all" — enable every discovered skill.
//   - SkillsNamed(...):           a named allowlist.
//
// The three reachable states are distinguished by set + all + names.
type Skills struct {
	set   bool
	all   bool
	names []string
}

// SkillsUnset is the default tri-state: no SDK skills auto-configuration.
func SkillsUnset() Skills { return Skills{} }

// SkillsNone suppresses every skill from the model's listing (the [] state).
func SkillsNone() Skills { return Skills{set: true, names: []string{}} }

// SkillsAll enables every discovered skill (the "all" state).
func SkillsAll() Skills { return Skills{set: true, all: true} }

// SkillsNamed enables only the listed skills. Names match the SKILL.md name /
// directory name, or "plugin:skill" for plugin-qualified skills.
func SkillsNamed(names ...string) Skills {
	return Skills{set: true, names: names}
}

// IsSet reports whether Skills carries an explicit selection (not the unset
// default).
func (s Skills) IsSet() bool { return s.set }

// IsAll reports whether Skills is the "all" sentinel.
func (s Skills) IsAll() bool { return s.all }

// Names returns the named allowlist (nil for unset/all). For SkillsNone the
// slice is empty and non-nil.
func (s Skills) Names() []string { return s.names }

// Options is the ClaudeAgentOptions aggregate: every query option for a Claude
// SDK session. Construct it with NewOptions plus With* functional options, or
// build the struct literal directly. Slice/map/pointer fields use Go zero
// values for "unset"; the tri-state SettingSources and Skills fields carry
// their own absent/empty/list semantics (see their docs).
type Options struct {
	// AllowedTools are tool names auto-allowed without prompting. Rendered as
	// --allowedTools (comma-joined).
	AllowedTools []string

	// DisallowedTools are tool names removed from the model's context.
	// Rendered as --disallowedTools (comma-joined).
	DisallowedTools []string

	// Tools is the base set of built-in tools. nil omits --tools; an empty
	// non-nil slice renders --tools "" (disable all); a list renders the
	// comma-joined names; ToolsPreset renders --tools default.
	Tools *ToolsSelection

	// SystemPrompt is the sealed system-prompt union; nil renders
	// --system-prompt "" (matching the Python SDK).
	SystemPrompt SystemPrompt

	// MCPServers maps server name to configuration. SDK servers are sent
	// in-process; the rest are forwarded via --mcp-config.
	MCPServers map[string]mcpserver.ServerConfig

	// StrictMCPConfig, when true, renders --strict-mcp-config.
	StrictMCPConfig bool

	// PermissionMode is the global tool-permission policy; "" omits.
	PermissionMode permission.Mode

	// PermissionPromptToolName routes permission prompts through an MCP tool;
	// "" omits. Mutually exclusive with CanUseTool.
	PermissionPromptToolName string

	// CanUseTool is the custom permission callback. Mutually exclusive with
	// PermissionPromptToolName.
	CanUseTool permission.CanUseTool

	// ContinueConversation continues the most recent conversation. Mutually
	// exclusive with Resume.
	ContinueConversation bool

	// Resume is a session ID to resume; "" omits.
	Resume string

	// SessionID forces a specific (UUID) session ID; "" omits.
	SessionID string

	// ForkSession forks a resumed session to a new ID. Use with Resume.
	ForkSession bool

	// MaxTurns caps conversation turns; nil omits.
	MaxTurns *int

	// MaxBudgetUSD caps spend in USD; nil omits.
	MaxBudgetUSD *float64

	// Model is the Claude model to use; "" uses the CLI default.
	Model string

	// FallbackModel is used if the primary model fails; "" omits.
	FallbackModel string

	// Betas enables beta features (comma-joined into --betas).
	Betas []SdkBeta

	// CWD is the working directory for the session; "" uses the process cwd.
	CWD string

	// AddDirs are additional accessible directories; each renders a repeated
	// --add-dir.
	AddDirs []string

	// Env are extra environment variables for the CLI subprocess.
	Env map[string]string

	// User is an optional user identifier for the subprocess.
	User string

	// Settings is a settings JSON string or file path; "" omits. Merged with
	// Sandbox into the --settings value.
	Settings string

	// Sandbox is the bash sandbox configuration; nil omits. When set it is
	// merged into the --settings JSON under "sandbox".
	Sandbox *SandboxSettings

	// SettingSources controls which filesystem settings layers load. nil loads
	// ALL sources (CLI default); a non-nil empty slice disables filesystem
	// settings (isolation mode); a list loads only the named subset.
	SettingSources []SettingSource

	// Hooks maps a lifecycle event to its matchers. Sent on initialize, not a
	// CLI flag.
	Hooks map[hook.Event][]hook.Matcher

	// Agents maps agent name to definition. Sent on initialize, not a CLI flag.
	Agents map[string]AgentDefinition

	// Plugins are local plugins; each renders a repeated --plugin-dir.
	Plugins []SdkPluginConfig

	// Skills is the tri-state main-session skills selector. When set to "all"
	// or a list it also injects the Skill tool into AllowedTools and defaults
	// SettingSources to {user, project} (see ToFlags).
	Skills Skills

	// Thinking is the sealed thinking config; nil falls back to
	// MaxThinkingTokens.
	Thinking ThinkingConfig

	// MaxThinkingTokens is the deprecated thinking budget; used only when
	// Thinking is nil. nil omits.
	MaxThinkingTokens *int

	// Effort guides response effort; "" omits.
	Effort EffortLevel

	// IncludePartialMessages renders --include-partial-messages.
	IncludePartialMessages bool

	// IncludeHookEvents renders --include-hook-events.
	IncludeHookEvents bool

	// ExtraArgs are raw CLI flags. A nil value renders a boolean flag (--key);
	// a non-nil value renders --key <value>.
	ExtraArgs map[string]*string

	// MaxBufferSize caps stdout buffering; nil uses the transport default.
	MaxBufferSize *int

	// Stderr is a callback for the subprocess's stderr lines.
	Stderr func(string)

	// SessionStore mirrors transcripts to external storage; nil omits. When
	// set it renders --session-mirror.
	SessionStore session.Store

	// SessionStoreFlush controls mirror flush timing; "" means batched.
	SessionStoreFlush session.StoreFlushMode

	// OutputFormat is the structured-output configuration (e.g.
	// {"type":"json_schema","schema":{...}}); nil omits. When the type is
	// "json_schema" the schema renders --json-schema.
	OutputFormat *OutputFormat

	// EnableFileCheckpointing enables file checkpointing. It is wired via the
	// CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING env var by the transport, not a
	// CLI flag. Mutually exclusive with SessionStore.
	EnableFileCheckpointing bool

	// CLIPath overrides the resolved CLI executable path; "" auto-resolves.
	CLIPath string

	// StrictVersionCheck upgrades the pre-spawn `claude -v` probe from a
	// non-fatal warning to a *VersionMismatchError when the CLI is older than
	// the minimum supported version. Probe failures (missing binary, timeout)
	// never block connect in either mode.
	StrictVersionCheck bool

	// Transport overrides the subprocess transport with a caller-supplied
	// implementation (any value implementing the root package's Transport
	// interface). Typed as any because config cannot import the transport
	// package; the client asserts the concrete interface at Connect. Used for
	// testing against a fake CLI and for custom remote transports.
	Transport any
}

// Option mutates an Options during NewOptions. It returns an error to support
// validating setters.
type Option func(*Options) error

// NewOptions builds an Options, applies the supplied functional options in
// order, and runs cross-field validation. It mirrors constructing
// ClaudeAgentOptions and then validating the mutual constraints.
func NewOptions(opts ...Option) (*Options, error) {
	o := &Options{}
	for _, fn := range opts {
		if err := fn(o); err != nil {
			return nil, err
		}
	}

	if err := o.validate(); err != nil {
		return nil, err
	}

	return o, nil
}

// WithAllowedTools sets the auto-allowed tool names.
func WithAllowedTools(tools ...string) Option {
	return func(o *Options) error { o.AllowedTools = tools; return nil }
}

// WithDisallowedTools sets the disallowed tool names.
func WithDisallowedTools(tools ...string) Option {
	return func(o *Options) error { o.DisallowedTools = tools; return nil }
}

// WithTools sets the base built-in tool selection.
func WithTools(sel *ToolsSelection) Option {
	return func(o *Options) error { o.Tools = sel; return nil }
}

// WithSystemPrompt sets the system-prompt union.
func WithSystemPrompt(sp SystemPrompt) Option {
	return func(o *Options) error { o.SystemPrompt = sp; return nil }
}

// WithMCPServers sets the MCP server configurations.
func WithMCPServers(servers map[string]mcpserver.ServerConfig) Option {
	return func(o *Options) error { o.MCPServers = servers; return nil }
}

// WithStrictMCPConfig toggles --strict-mcp-config.
func WithStrictMCPConfig(v bool) Option {
	return func(o *Options) error { o.StrictMCPConfig = v; return nil }
}

// WithPermissionMode sets the global permission mode.
func WithPermissionMode(m permission.Mode) Option {
	return func(o *Options) error { o.PermissionMode = m; return nil }
}

// WithPermissionPromptToolName routes permission prompts through an MCP tool.
func WithPermissionPromptToolName(name string) Option {
	return func(o *Options) error { o.PermissionPromptToolName = name; return nil }
}

// WithCanUseTool sets the custom permission callback.
func WithCanUseTool(cb permission.CanUseTool) Option {
	return func(o *Options) error { o.CanUseTool = cb; return nil }
}

// WithContinueConversation toggles continuing the most recent conversation.
func WithContinueConversation(v bool) Option {
	return func(o *Options) error { o.ContinueConversation = v; return nil }
}

// WithResume sets the session ID to resume.
func WithResume(sessionID string) Option {
	return func(o *Options) error { o.Resume = sessionID; return nil }
}

// WithSessionID forces a specific session ID.
func WithSessionID(id string) Option {
	return func(o *Options) error { o.SessionID = id; return nil }
}

// WithForkSession toggles forking a resumed session.
func WithForkSession(v bool) Option {
	return func(o *Options) error { o.ForkSession = v; return nil }
}

// WithMaxTurns caps conversation turns.
func WithMaxTurns(n int) Option {
	return func(o *Options) error { o.MaxTurns = &n; return nil }
}

// WithMaxBudgetUSD caps spend in USD.
func WithMaxBudgetUSD(usd float64) Option {
	return func(o *Options) error { o.MaxBudgetUSD = &usd; return nil }
}

// WithModel sets the Claude model.
func WithModel(model string) Option {
	return func(o *Options) error { o.Model = model; return nil }
}

// WithFallbackModel sets the fallback model.
func WithFallbackModel(model string) Option {
	return func(o *Options) error { o.FallbackModel = model; return nil }
}

// WithBetas sets the beta feature headers.
func WithBetas(betas ...SdkBeta) Option {
	return func(o *Options) error { o.Betas = betas; return nil }
}

// WithCWD sets the working directory.
func WithCWD(dir string) Option {
	return func(o *Options) error { o.CWD = dir; return nil }
}

// WithAddDirs sets additional accessible directories.
func WithAddDirs(dirs ...string) Option {
	return func(o *Options) error { o.AddDirs = dirs; return nil }
}

// WithEnv sets extra environment variables.
func WithEnv(env map[string]string) Option {
	return func(o *Options) error { o.Env = env; return nil }
}

// WithUser sets the subprocess user identifier.
func WithUser(user string) Option {
	return func(o *Options) error { o.User = user; return nil }
}

// WithSettings sets the settings JSON string or file path.
func WithSettings(settings string) Option {
	return func(o *Options) error { o.Settings = settings; return nil }
}

// WithSandbox sets the sandbox configuration.
func WithSandbox(s *SandboxSettings) Option {
	return func(o *Options) error { o.Sandbox = s; return nil }
}

// WithSettingSources sets the filesystem settings layers. Pass nil for ALL
// (CLI default), an empty slice for isolation, or a named subset.
func WithSettingSources(sources []SettingSource) Option {
	return func(o *Options) error { o.SettingSources = sources; return nil }
}

// WithHooks sets the lifecycle hooks.
func WithHooks(hooks map[hook.Event][]hook.Matcher) Option {
	return func(o *Options) error { o.Hooks = hooks; return nil }
}

// WithAgents sets the programmatic agent definitions.
func WithAgents(agents map[string]AgentDefinition) Option {
	return func(o *Options) error { o.Agents = agents; return nil }
}

// WithPlugins sets the local plugins.
func WithPlugins(plugins ...SdkPluginConfig) Option {
	return func(o *Options) error { o.Plugins = plugins; return nil }
}

// WithSkills sets the tri-state skills selector.
func WithSkills(s Skills) Option {
	return func(o *Options) error { o.Skills = s; return nil }
}

// WithThinking sets the thinking config.
func WithThinking(t ThinkingConfig) Option {
	return func(o *Options) error { o.Thinking = t; return nil }
}

// WithMaxThinkingTokens sets the deprecated thinking budget.
func WithMaxThinkingTokens(n int) Option {
	return func(o *Options) error { o.MaxThinkingTokens = &n; return nil }
}

// WithEffort sets the response effort level.
func WithEffort(e EffortLevel) Option {
	return func(o *Options) error { o.Effort = e; return nil }
}

// WithIncludePartialMessages toggles --include-partial-messages.
func WithIncludePartialMessages(v bool) Option {
	return func(o *Options) error { o.IncludePartialMessages = v; return nil }
}

// WithIncludeHookEvents toggles --include-hook-events.
func WithIncludeHookEvents(v bool) Option {
	return func(o *Options) error { o.IncludeHookEvents = v; return nil }
}

// WithExtraArgs sets raw extra CLI flags.
func WithExtraArgs(args map[string]*string) Option {
	return func(o *Options) error { o.ExtraArgs = args; return nil }
}

// WithMaxBufferSize caps stdout buffering.
func WithMaxBufferSize(n int) Option {
	return func(o *Options) error { o.MaxBufferSize = &n; return nil }
}

// WithStderr sets the stderr line callback.
func WithStderr(cb func(string)) Option {
	return func(o *Options) error { o.Stderr = cb; return nil }
}

// WithSessionStore sets the transcript-mirror store.
func WithSessionStore(store session.Store) Option {
	return func(o *Options) error { o.SessionStore = store; return nil }
}

// WithSessionStoreFlush sets the mirror flush mode.
func WithSessionStoreFlush(m session.StoreFlushMode) Option {
	return func(o *Options) error { o.SessionStoreFlush = m; return nil }
}

// WithOutputFormat sets the structured-output configuration.
func WithOutputFormat(f *OutputFormat) Option {
	return func(o *Options) error { o.OutputFormat = f; return nil }
}

// WithEnableFileCheckpointing toggles file checkpointing.
func WithEnableFileCheckpointing(v bool) Option {
	return func(o *Options) error { o.EnableFileCheckpointing = v; return nil }
}

// WithCLIPath overrides the CLI executable path.
func WithCLIPath(path string) Option {
	return func(o *Options) error { o.CLIPath = path; return nil }
}

// WithStrictVersionCheck makes a below-minimum CLI version a connect error
// instead of a warning.
func WithStrictVersionCheck(v bool) Option {
	return func(o *Options) error { o.StrictVersionCheck = v; return nil }
}

// WithTransport overrides the subprocess transport (a value implementing the
// root package's Transport interface; asserted at Connect).
func WithTransport(tr any) Option {
	return func(o *Options) error { o.Transport = tr; return nil }
}
