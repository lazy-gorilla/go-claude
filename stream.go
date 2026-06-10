package claude

import (
	"context"
	"io"
	"iter"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/chai-rs/go-claude/conversation"
	"github.com/chai-rs/go-claude/internal/control"
	"github.com/chai-rs/go-claude/internal/sessionrt"
)

// MessageStream is a pull-based stream of conversation messages from one turn.
// Recv yields each message in order and returns io.EOF after the terminal
// ResultMessage (which is itself yielded first), mirroring the Python
// receive_response() iterator. The stream is backed by the engine's single
// multiplexed channel, so consuming it also drives streaming-input replies.
type MessageStream struct {
	engine *control.Engine
	ch     <-chan conversation.Message
	done   bool

	// owner is the Client a one-shot Query() created to back this stream;
	// Close tears it down. It is nil for a stream returned by Client.Query
	// (the caller owns that Client).
	owner *Client

	// statsMu guards the passive tool-pairing counters below; Stats may be
	// called from a goroutine other than the consumer's.
	statsMu        sync.Mutex
	toolsRequested int
	toolsCompleted int
	pendingTools   map[string]struct{}
	sawResult      bool
}

// newMessageStream builds a MessageStream over the engine's message channel.
func newMessageStream(engine *control.Engine) *MessageStream {
	return &MessageStream{engine: engine, ch: engine.ReadMessages()}
}

// Recv returns the next message. It returns io.EOF once the terminal
// ResultMessage has been delivered (the ResultMessage IS returned before EOF,
// matching the Python receive_response contract). If the stream ends without a
// result because the session died — the CLI exited non-zero (*ProcessError), a
// frame failed to decode (*CLIJSONDecodeError), or a known message type was
// malformed (*MessageParseError) — that error is returned instead of io.EOF.
func (s *MessageStream) Recv() (Message, error) {
	return s.RecvContext(context.Background())
}

// RecvContext is Recv with a cancellation point: it returns ctx.Err() when ctx
// ends before the next message arrives. Cancellation abandons the wait ONLY —
// the turn keeps running, the stream stays valid (a later Recv or RecvContext
// resumes exactly where it left off, losing no messages), and Close is still
// required to tear the session down.
func (s *MessageStream) RecvContext(ctx context.Context) (Message, error) {
	if s.done {
		return nil, io.EOF
	}

	select {
	case msg, ok := <-s.ch:
		if !ok {
			s.done = true

			if err := s.engine.Err(); err != nil {
				return nil, err
			}

			return nil, io.EOF
		}

		s.observe(msg)

		if _, isResult := msg.(*conversation.ResultMessage); isResult {
			s.done = true
		}

		return msg, nil
	case <-ctx.Done():
		// done is deliberately NOT set: cancellation must not poison the
		// stream for subsequent receives.
		return nil, ctx.Err()
	}
}

// Seq returns a range-over iterator over the stream, yielding each (message,
// error) pair until the terminal ResultMessage or stream close. The io.EOF that
// Recv returns to mark end-of-stream is consumed by the iterator and never
// yielded — iteration simply stops. A non-EOF error is yielded once and stops
// iteration.
func (s *MessageStream) Seq() iter.Seq2[Message, error] {
	return s.SeqContext(context.Background())
}

// SeqContext is Seq with a cancellation point: when ctx ends, the iterator
// yields (nil, ctx.Err()) once and stops. As with RecvContext, cancellation
// abandons iteration only — the stream remains valid for later consumption.
func (s *MessageStream) SeqContext(ctx context.Context) iter.Seq2[Message, error] {
	return func(yield func(Message, error) bool) {
		for {
			msg, err := s.RecvContext(ctx)
			if err == io.EOF {
				return
			}

			if !yield(msg, err) {
				return
			}

			if err != nil {
				return
			}
		}
	}
}

// Final drains the stream to the terminal ResultMessage and returns it. On a
// failed turn (ResultMessage.IsError) the result is returned NON-nil alongside
// the *TurnError, so cost, usage, and session fields stay readable without
// errors.As digging. A stream that dies before the result returns (nil, err)
// with the fatal stream error; a stream that closes cleanly without a result
// returns (nil, io.EOF).
func (s *MessageStream) Final() (*ResultMessage, error) {
	return s.FinalContext(context.Background())
}

// FinalContext is Final with a cancellation point (see RecvContext for the
// cancellation semantics).
func (s *MessageStream) FinalContext(ctx context.Context) (*ResultMessage, error) {
	for {
		msg, err := s.RecvContext(ctx)
		if err != nil {
			return nil, err
		}

		if rm, ok := msg.(*conversation.ResultMessage); ok {
			return rm, rm.Err()
		}
	}
}

// StreamStats is a snapshot of the tool-call pairing observed on a stream:
// tool_use blocks seen in assistant messages versus tool_result blocks seen in
// user messages. An interrupted or truncated turn shows up as non-empty
// PendingToolIDs with SawResult false.
type StreamStats struct {
	// ToolsRequested counts tool_use blocks observed.
	ToolsRequested int
	// ToolsCompleted counts tool_result blocks observed.
	ToolsCompleted int
	// PendingToolIDs lists tool_use IDs with no matching tool_result yet,
	// sorted for determinism.
	PendingToolIDs []string
	// SawResult reports whether the terminal ResultMessage has been observed.
	SawResult bool
}

// Stats reports the tool-call pairing observed so far. Counters update
// passively as messages pass through Recv/RecvContext; the call is cheap and
// safe from any goroutine.
func (s *MessageStream) Stats() StreamStats {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()

	pending := make([]string, 0, len(s.pendingTools))
	for id := range s.pendingTools {
		pending = append(pending, id)
	}

	sort.Strings(pending)

	return StreamStats{
		ToolsRequested: s.toolsRequested,
		ToolsCompleted: s.toolsCompleted,
		PendingToolIDs: pending,
		SawResult:      s.sawResult,
	}
}

// observe updates the passive pairing counters for one delivered message.
func (s *MessageStream) observe(msg conversation.Message) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()

	switch m := msg.(type) {
	case *conversation.AssistantMessage:
		for _, b := range m.Content {
			if tu, ok := b.(*conversation.ToolUseBlock); ok {
				s.toolsRequested++

				if s.pendingTools == nil {
					s.pendingTools = map[string]struct{}{}
				}

				s.pendingTools[tu.ID] = struct{}{}
			}
		}
	case *conversation.UserMessage:
		for _, b := range m.Content {
			if tr, ok := b.(*conversation.ToolResultBlock); ok {
				s.toolsCompleted++
				delete(s.pendingTools, tr.ToolUseID)
			}
		}
	case *conversation.ResultMessage:
		s.sawResult = true
	}
}

// Close releases the resources backing the stream. For a one-shot Query stream
// it closes the owning Client (reaping the subprocess and cleaning up any
// materialized resume dir); for a Client.Query stream it is a no-op because the
// caller owns the Client and closes it directly.
func (s *MessageStream) Close() error {
	if s.owner != nil {
		owner := s.owner
		s.owner = nil

		return owner.Close()
	}

	return nil
}

// projectsDirForMirror resolves the on-disk projects directory the
// transcript-mirror batcher maps filePath frames against. When a resume was
// materialized into a temp config dir, the CLI writes transcripts under
// <ConfigDir>/projects; otherwise it is <CLAUDE_CONFIG_DIR|~/.claude>/projects.
func projectsDirForMirror(materialized *sessionrt.MaterializedResume) string {
	if materialized != nil {
		return filepath.Join(materialized.ConfigDir, "projects")
	}

	configDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if configDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			configDir = filepath.Join(home, ".claude")
		} else {
			configDir = ".claude"
		}
	}

	return filepath.Join(configDir, "projects")
}
