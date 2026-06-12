package conversation

import "encoding/json"

// ContentBlock is the sealed union of blocks inside a message's content array.
// Consume via a type switch on the concrete pointer types.
type ContentBlock interface{ isContentBlock() }

// TextBlock is a plain text content block.
type TextBlock struct {
	Text string `json:"text"`
}

// ThinkingBlock carries the model's reasoning and its signature.
type ThinkingBlock struct {
	Thinking  string `json:"thinking"`
	Signature string `json:"signature"`
}

// ToolUseBlock is a request by the model to invoke a tool.
type ToolUseBlock struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ToolResultBlock carries the result of a tool invocation. Content is the raw
// wire value (string or array of blocks); IsError is nil when unset.
type ToolResultBlock struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   *bool           `json:"is_error,omitempty"`
}

// DecodeInput unmarshals the tool call's Input into v — typically one of the
// toolinput package's structs:
//
//	var bash toolinput.Bash
//	if err := tu.DecodeInput(&bash); err == nil { ... bash.Command ... }
func (b *ToolUseBlock) DecodeInput(v any) error {
	return json.Unmarshal(b.Input, v)
}

// ImageSource is the payload of an ImageBlock — a base64-encoded image and its
// media type, mirroring the Anthropic API image source object.
type ImageSource struct {
	Type      string `json:"type"`       // "base64"
	MediaType string `json:"media_type"` // e.g. "image/png"
	Data      string `json:"data"`       // base64-encoded bytes
}

// ImageBlock is an image content block inside a user message. The SDK encodes
// it on send (EncodeUserBlocks) and decodes it back from transcripts; the CLI
// never emits images in assistant output.
type ImageBlock struct {
	Source ImageSource `json:"source"`
}

// ServerToolName enumerates the server-side tools the CLI may surface.
type ServerToolName = string

// Server-side tool-name values.
const (
	ServerToolAdvisor                 ServerToolName = "advisor"
	ServerToolWebSearch               ServerToolName = "web_search"
	ServerToolWebFetch                ServerToolName = "web_fetch"
	ServerToolCodeExecution           ServerToolName = "code_execution"
	ServerToolBashCodeExecution       ServerToolName = "bash_code_execution"
	ServerToolTextEditorCodeExecution ServerToolName = "text_editor_code_execution"
	ServerToolSearchRegex             ServerToolName = "tool_search_tool_regex"
	ServerToolSearchBM25              ServerToolName = "tool_search_tool_bm25"
)

// ServerToolUseBlock is a server-executed tool invocation (web search, etc.).
type ServerToolUseBlock struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ServerToolResultBlock carries the result of a server-side tool.
type ServerToolResultBlock struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content,omitempty"`
}

// DecodeInput unmarshals the server tool call's Input into v.
func (b *ServerToolUseBlock) DecodeInput(v any) error {
	return json.Unmarshal(b.Input, v)
}

// RawBlock preserves content blocks whose type the SDK does not model yet,
// so future CLI versions never break parsing (forward compatibility).
type RawBlock struct {
	Type string
	Raw  json.RawMessage
}

func (*TextBlock) isContentBlock()             {}
func (*ImageBlock) isContentBlock()            {}
func (*ThinkingBlock) isContentBlock()         {}
func (*ToolUseBlock) isContentBlock()          {}
func (*ToolResultBlock) isContentBlock()       {}
func (*ServerToolUseBlock) isContentBlock()    {}
func (*ServerToolResultBlock) isContentBlock() {}
func (*RawBlock) isContentBlock()              {}
