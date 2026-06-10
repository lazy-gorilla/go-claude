package claude

import (
	"io"
	"iter"
	"os"
	"path/filepath"

	"github.com/chai-rs/go-claude/internal/control"
	"github.com/chai-rs/go-claude/internal/conversation"
	"github.com/chai-rs/go-claude/internal/session"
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
	if s.done {
		return nil, io.EOF
	}

	msg, ok := <-s.ch
	if !ok {
		s.done = true

		if err := s.engine.Err(); err != nil {
			return nil, err
		}

		return nil, io.EOF
	}

	if _, isResult := msg.(*conversation.ResultMessage); isResult {
		s.done = true
	}

	return msg, nil
}

// Seq returns a range-over iterator over the stream, yielding each (message,
// error) pair until the terminal ResultMessage or stream close. The io.EOF that
// Recv returns to mark end-of-stream is consumed by the iterator and never
// yielded — iteration simply stops. A non-EOF error is yielded once and stops
// iteration.
func (s *MessageStream) Seq() iter.Seq2[Message, error] {
	return func(yield func(Message, error) bool) {
		for {
			msg, err := s.Recv()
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
func projectsDirForMirror(materialized *session.MaterializedResume) string {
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
