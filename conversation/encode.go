package conversation

import (
	"encoding/json"
	"fmt"
)

// EncodeUserBlocks renders content blocks into the wire content array of a
// user message, restoring the "type" discriminators the decode-only union
// drops. Accepted blocks: *TextBlock, *ImageBlock, *ToolResultBlock, and
// *RawBlock (passed through verbatim, e.g. for block types the SDK does not
// model). Output-only blocks — *ThinkingBlock, *ToolUseBlock,
// *ServerToolUseBlock, *ServerToolResultBlock — are rejected: the CLI only
// ever emits them.
func EncodeUserBlocks(blocks []ContentBlock) (json.RawMessage, error) {
	items := make([]json.RawMessage, 0, len(blocks))

	for i, b := range blocks {
		item, err := encodeUserBlock(b)
		if err != nil {
			return nil, fmt.Errorf("content block %d: %w", i, err)
		}

		items = append(items, item)
	}

	return json.Marshal(items)
}

// encodeUserBlock renders one sendable block with its wire discriminator.
func encodeUserBlock(b ContentBlock) (json.RawMessage, error) {
	switch v := b.(type) {
	case *TextBlock:
		return json.Marshal(struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{Type: "text", Text: v.Text})
	case *ImageBlock:
		return json.Marshal(struct {
			Type   string      `json:"type"`
			Source ImageSource `json:"source"`
		}{Type: "image", Source: v.Source})
	case *ToolResultBlock:
		return json.Marshal(struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content,omitempty"`
			IsError   *bool           `json:"is_error,omitempty"`
		}{Type: "tool_result", ToolUseID: v.ToolUseID, Content: v.Content, IsError: v.IsError})
	case *RawBlock:
		if len(v.Raw) == 0 {
			return nil, fmt.Errorf("RawBlock has empty Raw payload")
		}

		return v.Raw, nil
	case *ThinkingBlock, *ToolUseBlock, *ServerToolUseBlock, *ServerToolResultBlock:
		return nil, fmt.Errorf("%T is output-only and cannot be sent", b)
	default:
		return nil, fmt.Errorf("unsupported content block type %T", b)
	}
}
