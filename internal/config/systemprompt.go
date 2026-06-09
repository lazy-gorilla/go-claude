// Package config owns the ClaudeAgentOptions aggregate: every query option, the
// functional-option setters, cross-field validation, the exhaustive CLI-flag
// rendering (ToFlags), and the initialize control-request payload. It depends
// on the inner bounded contexts (errs, conversation, permission, hook, mcp,
// session) and on nothing in the outer transport/client layers.
package config

// SystemPrompt is the sealed union for Options.SystemPrompt, mirroring Python's
// str | SystemPromptPreset | SystemPromptFile. Consume via a type switch on the
// concrete pointer types. A nil SystemPrompt means "no system prompt" and
// renders --system-prompt "" (empty), matching the Python SDK.
type SystemPrompt interface{ isSystemPrompt() }

// SystemPromptString is a fully custom system prompt supplied verbatim.
type SystemPromptString struct {
	// Text is the custom system prompt sent via --system-prompt.
	Text string
}

// SystemPromptPreset selects a built-in preset, optionally appending custom
// instructions. ExcludeDynamicSections strips per-user dynamic sections so the
// prompt stays static and cacheable across users; it rides on the initialize
// payload (excludeDynamicSections), not a CLI flag.
type SystemPromptPreset struct {
	// Preset is the preset name; the only supported value is "claude_code".
	Preset string
	// Append, when non-nil, is appended to the preset via --append-system-prompt.
	Append *string
	// ExcludeDynamicSections, when non-nil, is forwarded to the initialize
	// request as excludeDynamicSections.
	ExcludeDynamicSections *bool
}

// SystemPromptFile loads the system prompt from a file path, rendered as
// --system-prompt-file.
type SystemPromptFile struct {
	// Path is the file path passed to --system-prompt-file.
	Path string
}

func (*SystemPromptString) isSystemPrompt() {}
func (*SystemPromptPreset) isSystemPrompt() {}
func (*SystemPromptFile) isSystemPrompt()   {}
