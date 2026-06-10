package conversation

import "strings"

// Text returns the message's plain text: every TextBlock concatenated in
// order. Thinking, tool-use, and other non-text blocks are skipped, so the
// result is what a user would read as "the answer" without writing the
// content-block type switch by hand.
func (m *AssistantMessage) Text() string {
	return joinTextBlocks(m.Content)
}

// joinTextBlocks concatenates the text of every TextBlock in blocks.
func joinTextBlocks(blocks []ContentBlock) string {
	var sb strings.Builder

	for _, b := range blocks {
		if tb, ok := b.(*TextBlock); ok {
			sb.WriteString(tb.Text)
		}
	}

	return sb.String()
}
