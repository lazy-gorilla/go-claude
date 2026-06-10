// Package claudetest provides a scriptable in-memory Transport for testing
// code built on the claude SDK without spawning the real CLI. Inject it with
// claude.WithTransport, emit the frames a session would produce, and assert on
// what the SDK wrote:
//
//	tr := claudetest.NewFakeTransport()
//	c, _ := claude.NewClient(claude.WithTransport(tr))
//	_ = c.Connect(ctx)
//	tr.EmitAssistantText("s1", "hello")
//	tr.EmitResult("s1")
//	...
//
// The fake automatically answers control requests (initialize, interrupt, …)
// with success responses so the SDK's handshake and control methods work out
// of the box; disable with AutoRespond(false) to script responses manually.
package claudetest

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"sync"
)

// frameBuffer bounds the queue of frames waiting for the SDK's read loop.
const frameBuffer = 256

// FakeTransport is a scriptable, concurrency-safe claude.Transport. The zero
// value is not usable; construct with NewFakeTransport.
type FakeTransport struct {
	mu          sync.Mutex
	connected   bool
	inputEnded  bool
	closed      bool
	autoRespond bool
	failErr     error
	writes      []json.RawMessage

	// sendMu serializes channel sends (R) against the close (W) so an Emit can
	// never race Close into a send-on-closed-channel panic. Sends do not hold
	// f.mu, so a full buffer can never wedge state accessors.
	sendMu    sync.RWMutex
	incoming  chan json.RawMessage
	closeOnce sync.Once
}

// NewFakeTransport returns a FakeTransport that auto-responds to control
// requests with success responses.
func NewFakeTransport() *FakeTransport {
	return &FakeTransport{
		autoRespond: true,
		incoming:    make(chan json.RawMessage, frameBuffer),
	}
}

// AutoRespond toggles automatic success responses to control requests written
// by the SDK (on by default). With it off, tests must Emit control_response
// frames themselves.
func (f *FakeTransport) AutoRespond(v bool) {
	f.mu.Lock()
	f.autoRespond = v
	f.mu.Unlock()
}

// Connect marks the transport connected. It never fails.
func (f *FakeTransport) Connect(ctx context.Context) error {
	f.mu.Lock()
	f.connected = true
	f.mu.Unlock()

	return nil
}

// Write records one frame written by the SDK and, when auto-responding, queues
// a success control_response for any control_request.
func (f *FakeTransport) Write(ctx context.Context, p []byte) error {
	frame := json.RawMessage(append([]byte(nil), p...))

	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()

		return fmt.Errorf("claudetest: write after Close")
	}

	f.writes = append(f.writes, frame)
	auto := f.autoRespond
	f.mu.Unlock()

	if auto {
		f.maybeAutoRespond(frame)
	}

	return nil
}

// maybeAutoRespond queues a success control_response when frame is a
// control_request.
func (f *FakeTransport) maybeAutoRespond(frame json.RawMessage) {
	var req struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
	}

	if err := json.Unmarshal(frame, &req); err != nil {
		return
	}

	if req.Type != "control_request" || req.RequestID == "" {
		return
	}

	resp := map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": req.RequestID,
			"response":   map[string]any{},
		},
	}

	payload, err := json.Marshal(resp)
	if err != nil {
		return
	}

	f.emit(payload)
}

// ReadMessages yields queued frames until Close, then yields the FailWith
// error (if any) and stops.
func (f *FakeTransport) ReadMessages() iter.Seq2[json.RawMessage, error] {
	return func(yield func(json.RawMessage, error) bool) {
		for frame := range f.incoming {
			if !yield(frame, nil) {
				return
			}
		}

		f.mu.Lock()
		err := f.failErr
		f.mu.Unlock()

		if err != nil {
			yield(nil, err)
		}
	}
}

// EndInput records that the SDK closed the input side.
func (f *FakeTransport) EndInput() error {
	f.mu.Lock()
	f.inputEnded = true
	f.mu.Unlock()

	return nil
}

// Close ends the frame stream and marks the transport closed. Safe to call
// multiple times.
func (f *FakeTransport) Close() error {
	f.closeStream()

	return nil
}

// closeStream marks the transport closed and closes the frame channel exactly
// once, waiting out any in-flight emit.
func (f *FakeTransport) closeStream() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()

	f.sendMu.Lock()
	f.closeOnce.Do(func() { close(f.incoming) })
	f.sendMu.Unlock()
}

// Emit queues one raw JSON frame for the SDK to read. It panics on JSON that
// does not parse, surfacing scripting mistakes at the call site. Frames
// emitted after Close are dropped.
func (f *FakeTransport) Emit(frame string) {
	raw := json.RawMessage(frame)

	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		panic(fmt.Sprintf("claudetest: Emit called with invalid JSON: %v", err))
	}

	f.emit(raw)
}

// emit queues a frame, dropping it when the stream is already closed. The
// send happens under the read side of sendMu — never under f.mu — so a full
// buffer blocks only this emitter, and Close cannot close the channel out
// from under the send.
func (f *FakeTransport) emit(frame json.RawMessage) {
	f.sendMu.RLock()
	defer f.sendMu.RUnlock()

	f.mu.Lock()
	closed := f.closed
	f.mu.Unlock()

	if closed {
		return
	}

	f.incoming <- frame
}

// EmitAssistantText queues an assistant message carrying a single text block.
func (f *FakeTransport) EmitAssistantText(sessionID, text string) {
	frame, _ := json.Marshal(map[string]any{
		"type":       "assistant",
		"session_id": sessionID,
		"message": map[string]any{
			"model":   "claude-test",
			"content": []map[string]any{{"type": "text", "text": text}},
		},
	})

	f.emit(frame)
}

// EmitResult queues a minimal successful result message, the terminal frame of
// a turn.
func (f *FakeTransport) EmitResult(sessionID string) {
	frame, _ := json.Marshal(map[string]any{
		"type":        "result",
		"subtype":     "success",
		"session_id":  sessionID,
		"is_error":    false,
		"num_turns":   1,
		"duration_ms": 1,
	})

	f.emit(frame)
}

// FailWith ends the stream with err: queued frames are still delivered, then
// the SDK observes err as the stream's fatal error.
func (f *FakeTransport) FailWith(err error) {
	f.mu.Lock()
	f.failErr = err
	f.mu.Unlock()

	f.closeStream()
}

// Writes returns a snapshot of every frame the SDK wrote, in order.
func (f *FakeTransport) Writes() []json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]json.RawMessage, len(f.writes))
	copy(out, f.writes)

	return out
}

// InputEnded reports whether the SDK closed the input side via EndInput.
func (f *FakeTransport) InputEnded() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.inputEnded
}
