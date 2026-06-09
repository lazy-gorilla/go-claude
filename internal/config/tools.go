package config

import "encoding/json"

// ToolsSelection is the base built-in tool set for Options.Tools, mirroring
// Python's list[str] | ToolsPreset. A nil *ToolsSelection omits --tools
// entirely. Build it with ToolsList or ToolsPresetClaudeCode:
//
//   - ToolsList(): a (possibly empty) explicit name list. An empty list renders
//     --tools "" (disable all built-in tools); a list renders the comma-joined
//     names.
//   - ToolsPresetClaudeCode(): the "claude_code" preset, rendering --tools default.
type ToolsSelection struct {
	preset bool
	names  []string
}

// ToolsList selects an explicit set of built-in tool names. An empty (non-nil)
// list disables all built-in tools.
func ToolsList(names ...string) *ToolsSelection {
	if names == nil {
		names = []string{}
	}

	return &ToolsSelection{names: names}
}

// ToolsPresetClaudeCode selects the "claude_code" tools preset (renders
// --tools default).
func ToolsPresetClaudeCode() *ToolsSelection {
	return &ToolsSelection{preset: true}
}

// IsPreset reports whether the selection is the preset form.
func (t *ToolsSelection) IsPreset() bool { return t.preset }

// Names returns the explicit tool-name list (nil for the preset form).
func (t *ToolsSelection) Names() []string { return t.names }

// OutputFormat is the structured-output configuration for Options.OutputFormat,
// mirroring Python's dict[str, Any] (e.g. {"type":"json_schema","schema":{...}}).
// Type discriminates the shape; Schema is the raw JSON Schema rendered via
// --json-schema when Type is "json_schema".
type OutputFormat struct {
	// Type is the output-format discriminator (e.g. "json_schema").
	Type string
	// Schema is the raw JSON Schema; rendered via --json-schema for the
	// "json_schema" type.
	Schema json.RawMessage
}

// JSONSchemaOutput constructs an OutputFormat of type "json_schema".
func JSONSchemaOutput(schema json.RawMessage) *OutputFormat {
	return &OutputFormat{Type: "json_schema", Schema: schema}
}
