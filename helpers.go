package claude

// WithSystemPromptText sets a fully custom system prompt from a plain string,
// the common case of WithSystemPrompt(&SystemPromptString{Text: …}).
func WithSystemPromptText(text string) Option {
	return WithSystemPrompt(&SystemPromptString{Text: text})
}

// TextContent builds the MCP text content item {"type":"text","text":…} that
// tool handlers return inside ToolResult.Content.
func TextContent(text string) map[string]any {
	return map[string]any{"type": "text", "text": text}
}

// TextResult builds a ToolResult carrying a single text content item — the
// overwhelmingly common return shape for SDK MCP tool handlers.
//
//	return claude.TextResult("4"), nil
func TextResult(text string) *ToolResult {
	return &ToolResult{Content: []any{TextContent(text)}}
}

// ErrorResult builds a ToolResult carrying a single text content item with the
// MCP isError flag set, reporting a tool-level failure to the model without
// failing the control round-trip.
func ErrorResult(text string) *ToolResult {
	return &ToolResult{Content: []any{TextContent(text)}, IsError: true}
}
