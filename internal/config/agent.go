package config

// AgentMemory selects which memory scope a programmatically-defined agent
// reads. Values are the exact wire literals; "" means unset.
type AgentMemory = string

// Agent memory-scope values.
const (
	AgentMemoryUser    AgentMemory = "user"
	AgentMemoryProject AgentMemory = "project"
	AgentMemoryLocal   AgentMemory = "local"
)

// AgentDefinition programmatically defines a custom subagent invokable via the
// Agent tool. It is sent on the initialize control request (never as a CLI
// flag), serialized with the exact camelCase keys the Python SDK emits and with
// every nil/unset field omitted. Description and Prompt are always present; the
// rest are pointers/slices so absent and zero are distinguishable.
type AgentDefinition struct {
	// Description and Prompt are required and always emitted.
	Description string
	Prompt      string
	// Tools is the allowed tool list; nil omits the field. Passing "Skill"
	// here is deprecated in the Python SDK — use Skills on Options instead.
	Tools []string
	// DisallowedTools removes tools from the agent's context; nil omits.
	DisallowedTools []string
	// Model is a model alias ("sonnet", "opus", "haiku", "inherit") or a full
	// model ID; nil omits.
	Model *string
	// Skills is the agent's skill allowlist; nil omits.
	Skills []string
	// Memory selects the memory scope ("user"/"project"/"local"); "" omits.
	Memory AgentMemory
	// MCPServers lists server names or inline {name: config} maps; nil omits.
	// Entries are pass-through (string or map) matching Python's
	// list[str | dict[str, Any]].
	MCPServers []any
	// InitialPrompt seeds the agent's first turn; nil omits.
	InitialPrompt *string
	// MaxTurns caps the agent's turns; nil omits.
	MaxTurns *int
	// Background runs the agent in the background; nil omits.
	Background *bool
	// Effort is an EffortLevel string or an int; nil omits. Pass a string
	// (EffortLevel) or an int to match Python's EffortLevel | int.
	Effort any
	// PermissionMode overrides the permission mode for this agent; "" omits.
	PermissionMode string
}

// toWire renders the AgentDefinition into the map sent on the initialize
// request, emitting the exact camelCase keys the Python SDK produces via
// asdict() and dropping every field that is nil/unset (Python's
// `v is not None` filter). Description and Prompt are always present.
func (a AgentDefinition) toWire() map[string]any {
	m := map[string]any{
		"description": a.Description,
		"prompt":      a.Prompt,
	}
	if a.Tools != nil {
		m["tools"] = a.Tools
	}

	if a.DisallowedTools != nil {
		m["disallowedTools"] = a.DisallowedTools
	}

	if a.Model != nil {
		m["model"] = *a.Model
	}

	if a.Skills != nil {
		m["skills"] = a.Skills
	}

	if a.Memory != "" {
		m["memory"] = a.Memory
	}

	if a.MCPServers != nil {
		m["mcpServers"] = a.MCPServers
	}

	if a.InitialPrompt != nil {
		m["initialPrompt"] = *a.InitialPrompt
	}

	if a.MaxTurns != nil {
		m["maxTurns"] = *a.MaxTurns
	}

	if a.Background != nil {
		m["background"] = *a.Background
	}

	if a.Effort != nil {
		m["effort"] = a.Effort
	}

	if a.PermissionMode != "" {
		m["permissionMode"] = a.PermissionMode
	}

	return m
}
