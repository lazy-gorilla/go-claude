package conversation

import "encoding/json"

// ParseMessage turns one CLI NDJSON frame into a typed Message. An unknown
// top-level type returns (nil, nil) so future CLI versions stay forward
// compatible; only a malformed known type yields a *MessageParseError.
func ParseMessage(raw json.RawMessage) (Message, error) {
	var env struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, &MessageParseError{Msg: "invalid message envelope", Data: raw}
	}

	switch env.Type {
	case "assistant":
		return parseAssistant(raw)
	case "user":
		return parseUser(raw)
	case "system":
		return parseSystem(raw)
	case "result":
		return parseResult(raw)
	case "stream_event":
		return parseStreamEvent(raw)
	default:
		return nil, nil
	}
}

type apiEnvelope struct {
	Message struct {
		Model   string            `json:"model"`
		Content json.RawMessage   `json:"content"`
		Blocks  []json.RawMessage `json:"-"`
	} `json:"message"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	SessionID       string  `json:"session_id"`
	UUID            string  `json:"uuid"`
}

func parseAssistant(raw json.RawMessage) (Message, error) {
	var w apiEnvelope
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, &MessageParseError{Msg: "invalid assistant message", Data: raw}
	}

	var items []json.RawMessage
	if len(w.Message.Content) > 0 {
		if err := json.Unmarshal(w.Message.Content, &items); err != nil {
			return nil, &MessageParseError{Msg: "invalid assistant content", Data: raw}
		}
	}

	blocks, err := parseBlocks(items)
	if err != nil {
		return nil, err
	}

	return &AssistantMessage{
		Content:         blocks,
		Model:           w.Message.Model,
		ParentToolUseID: w.ParentToolUseID,
		SessionID:       w.SessionID,
		UUID:            w.UUID,
	}, nil
}

func parseUser(raw json.RawMessage) (Message, error) {
	var w apiEnvelope
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, &MessageParseError{Msg: "invalid user message", Data: raw}
	}

	msg := &UserMessage{
		ParentToolUseID: w.ParentToolUseID,
		SessionID:       w.SessionID,
		UUID:            w.UUID,
	}

	c := w.Message.Content
	switch {
	case len(c) == 0:
	case c[0] == '"':
		if err := json.Unmarshal(c, &msg.Text); err != nil {
			return nil, &MessageParseError{Msg: "invalid user content string", Data: raw}
		}
	case c[0] == '[':
		var items []json.RawMessage
		if err := json.Unmarshal(c, &items); err != nil {
			return nil, &MessageParseError{Msg: "invalid user content array", Data: raw}
		}

		blocks, err := parseBlocks(items)
		if err != nil {
			return nil, err
		}

		msg.Content = blocks
	}

	return msg, nil
}

func parseSystem(raw json.RawMessage) (Message, error) {
	var w struct {
		Subtype   string `json:"subtype"`
		SessionID string `json:"session_id"`
		UUID      string `json:"uuid"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, &MessageParseError{Msg: "invalid system message", Data: raw}
	}

	return &SystemMessage{
		Subtype:   w.Subtype,
		SessionID: w.SessionID,
		UUID:      w.UUID,
		Data:      raw,
	}, nil
}

func parseResult(raw json.RawMessage) (Message, error) {
	var m ResultMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, &MessageParseError{Msg: "invalid result message", Data: raw}
	}

	return &m, nil
}

func parseStreamEvent(raw json.RawMessage) (Message, error) {
	var m StreamEvent
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, &MessageParseError{Msg: "invalid stream event", Data: raw}
	}

	return &m, nil
}

func parseBlocks(items []json.RawMessage) ([]ContentBlock, error) {
	blocks := make([]ContentBlock, 0, len(items))
	for _, it := range items {
		var bt struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(it, &bt); err != nil {
			return nil, &MessageParseError{Msg: "invalid content block", Data: it}
		}

		block, err := parseBlock(bt.Type, it)
		if err != nil {
			return nil, err
		}

		blocks = append(blocks, block)
	}

	return blocks, nil
}

func parseBlock(blockType string, it json.RawMessage) (ContentBlock, error) {
	switch blockType {
	case "text":
		var b TextBlock
		return decodeBlock(&b, it)
	case "image":
		var b ImageBlock
		return decodeBlock(&b, it)
	case "thinking":
		var b ThinkingBlock
		return decodeBlock(&b, it)
	case "tool_use":
		var b ToolUseBlock
		return decodeBlock(&b, it)
	case "tool_result":
		var b ToolResultBlock
		return decodeBlock(&b, it)
	case "server_tool_use":
		var b ServerToolUseBlock
		return decodeBlock(&b, it)
	case "web_search_tool_result", "code_execution_tool_result", "server_tool_result":
		var b ServerToolResultBlock
		return decodeBlock(&b, it)
	default:
		return &RawBlock{Type: blockType, Raw: it}, nil
	}
}

func decodeBlock[T ContentBlock](b T, it json.RawMessage) (ContentBlock, error) {
	if err := json.Unmarshal(it, b); err != nil {
		return nil, &MessageParseError{Msg: "invalid content block body", Data: it}
	}

	return b, nil
}
