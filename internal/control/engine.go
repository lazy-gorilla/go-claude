package control

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lazy-gorilla/go-claude/config"
	"github.com/lazy-gorilla/go-claude/conversation"
	"github.com/lazy-gorilla/go-claude/internal/sessionrt"
	"github.com/lazy-gorilla/go-claude/mcpserver"
	"github.com/lazy-gorilla/go-claude/transport"
)

// defaultControlTimeout bounds a control request that is not the initialize
// handshake, matching the Python SDK's 60s default.
const defaultControlTimeout = 60 * time.Second

// streamCloseTimeoutEnv overrides the initialize handshake timeout in
// milliseconds, mirroring the Python SDK's CLAUDE_CODE_STREAM_CLOSE_TIMEOUT.
const streamCloseTimeoutEnv = "CLAUDE_CODE_STREAM_CLOSE_TIMEOUT"

// initializeTimeout returns the initialize-handshake timeout: the env override
// in milliseconds, floored at 60s, matching the Python SDK. The longer timeout
// accommodates MCP servers that take time to start.
func initializeTimeout() time.Duration {
	if v := os.Getenv(streamCloseTimeoutEnv); v != "" {
		if ms, err := strconv.Atoi(v); err == nil {
			d := time.Duration(ms) * time.Millisecond
			if d > defaultControlTimeout {
				return d
			}
		}
	}

	return defaultControlTimeout
}

// messageBufferSize bounds the outbound conversation-message channel, matching
// the Python SDK's max_buffer_size=100 memory object stream.
const messageBufferSize = 100

// Engine drives the bidirectional control protocol over a transport.Transport.
// It is single-use: build with NewEngine, Start the read loop, consume
// ReadMessages, then Close.
type Engine struct {
	tr  transport.Transport
	cfg *config.Options

	registeredHooks map[string]config.RegisteredHook
	sdkServers      map[string]*mcpserver.SDKServerConfig

	out      chan conversation.Message
	startOne sync.Once
	started  atomic.Bool
	closeOne sync.Once
	closed   atomic.Bool

	reqCounter atomic.Uint64

	mu      sync.Mutex
	pending map[string]chan controlResponse

	inflightMu sync.Mutex
	inflight   map[string]context.CancelFunc
	handlersWG sync.WaitGroup

	readDone chan struct{}
	stopSend chan struct{}

	firstResultOnce sync.Once
	firstResult     chan struct{}

	lastErrMu   sync.Mutex
	lastErrText *string

	fatalMu  sync.Mutex
	fatalErr error

	mirror *sessionrt.TranscriptMirrorBatcher

	initMu     sync.Mutex
	initResult json.RawMessage
}

// NewEngine builds an Engine wrapping tr and configured by cfg. It pre-indexes
// the registered hook callbacks (by generated callback ID) and the SDK MCP
// servers (by name) so inbound control requests route in O(1). The transport is
// expected to already be connected by the caller.
func NewEngine(tr transport.Transport, cfg *config.Options) *Engine {
	_, registered := cfg.InitializePayload()

	hooks := make(map[string]config.RegisteredHook, len(registered))
	for _, rh := range registered {
		hooks[rh.CallbackID] = rh
	}

	servers := map[string]*mcpserver.SDKServerConfig{}

	for name, sc := range cfg.MCPServers {
		if sdk, ok := sc.(*mcpserver.SDKServerConfig); ok {
			servers[name] = sdk
		}
	}

	return &Engine{
		tr:              tr,
		cfg:             cfg,
		registeredHooks: hooks,
		sdkServers:      servers,
		out:             make(chan conversation.Message, messageBufferSize),
		pending:         map[string]chan controlResponse{},
		inflight:        map[string]context.CancelFunc{},
		readDone:        make(chan struct{}),
		stopSend:        make(chan struct{}),
		firstResult:     make(chan struct{}),
	}
}

// SetMirror attaches a transcript-mirror batcher. When set, the read loop peels
// transcript_mirror frames off stdout (they never reach ReadMessages), enqueues
// them, and flushes before forwarding each result message.
func (e *Engine) SetMirror(b *sessionrt.TranscriptMirrorBatcher) {
	e.mirror = b
}

// HasSDKServers reports whether any SDK MCP server is configured. Used by the
// stdin-close synchronization (wait for first result before EndInput).
func (e *Engine) HasSDKServers() bool { return len(e.sdkServers) > 0 }

// HasHooks reports whether any hook callback is registered.
func (e *Engine) HasHooks() bool { return len(e.registeredHooks) > 0 }

// Start launches the read loop goroutine. It is idempotent.
func (e *Engine) Start(ctx context.Context) {
	e.startOne.Do(func() {
		e.started.Store(true)
		go e.readLoop(ctx)
	})
}

// ReadMessages returns the channel of parsed conversation messages. The
// channel close is the end-of-stream signal; after it closes, Err reports
// whether the stream ended because of a fatal error (process exit, decode
// failure, malformed known-type message) rather than a clean shutdown.
func (e *Engine) ReadMessages() <-chan conversation.Message {
	return e.out
}

// Err returns the fatal error that terminated the stream, or nil after a clean
// end. It is meaningful once the ReadMessages channel has closed.
func (e *Engine) Err() error {
	e.fatalMu.Lock()
	defer e.fatalMu.Unlock()

	return e.fatalErr
}

// recordFatal stores the first fatal stream error; later errors are dropped so
// the root cause wins.
func (e *Engine) recordFatal(err error) {
	e.fatalMu.Lock()
	if e.fatalErr == nil {
		e.fatalErr = err
	}
	e.fatalMu.Unlock()
}

// readLoop is the demultiplexer goroutine. It pulls raw frames from the
// transport and routes each by top-level type, exactly mirroring the Python
// SDK's Query._read_messages.
func (e *Engine) readLoop(ctx context.Context) {
	// drainPending is deferred (and registered first, so it runs last) because
	// every exit path — fatal transport error, engine closed, abandoned send —
	// must fail outstanding control requests fast instead of letting them ride
	// out their 60s timeouts.
	defer e.drainPendingFromErr()
	defer close(e.out)
	defer close(e.readDone)
	defer e.finishMirror(ctx)
	defer e.firstResultSignal()

	for raw, err := range e.tr.ReadMessages() {
		if err != nil {
			e.recordFatal(err)

			break
		}

		if e.closed.Load() {
			break
		}

		if done := e.route(ctx, raw); done {
			return
		}
	}
}

// route dispatches one raw frame. It returns true only when the loop must stop
// (consumer-closed channel send would block forever after Close).
func (e *Engine) route(ctx context.Context, raw json.RawMessage) bool {
	var env typeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return e.forward(raw)
	}

	switch env.Type {
	case typeControlResponse:
		e.handleControlResponse(raw)

		return false
	case typeControlRequest:
		e.spawnInbound(ctx, raw)

		return false
	case typeControlCancelRequest:
		e.handleCancel(raw)

		return false
	case typeTranscriptMirror:
		e.handleMirror(raw)

		return false
	default:
		return e.routeMessage(ctx, env.Type, raw)
	}
}

// routeMessage handles result bookkeeping then forwards the frame as a parsed
// conversation message.
func (e *Engine) routeMessage(ctx context.Context, msgType string, raw json.RawMessage) bool {
	if msgType == typeResult {
		e.onResult(ctx, raw)
	} else if !isSessionStateChanged(msgType, raw) {
		e.setLastErrText(nil)
	}

	return e.forward(raw)
}

// isSessionStateChanged reports whether the frame is the post-turn
// system/session_state_changed marker, which does NOT reset the last error text
// (mirrors the Python reset guard).
func isSessionStateChanged(msgType string, raw json.RawMessage) bool {
	if msgType != typeSystem {
		return false
	}

	var w subtypeEnvelope
	if err := json.Unmarshal(raw, &w); err != nil {
		return false
	}

	return w.Subtype == "session_state_changed"
}

// onResult flushes the mirror, fires the first-result signal, and records or
// clears the last error text from a result message.
func (e *Engine) onResult(ctx context.Context, raw json.RawMessage) {
	if e.mirror != nil {
		e.mirror.Flush(ctx)
	}

	e.firstResultSignal()

	var r resultFrame
	if err := json.Unmarshal(raw, &r); err != nil {
		e.setLastErrText(nil)

		return
	}

	if !r.IsError {
		e.setLastErrText(nil)

		return
	}

	text := joinErrors(r.Errors)
	if text == "" {
		text = r.Subtype
		if text == "" {
			text = "unknown error"
		}
	}

	e.setLastErrText(&text)
}

// joinErrors renders the result's errors array as the Python "; "-joined string.
func joinErrors(errs []string) string {
	out := ""

	for i, s := range errs {
		if i > 0 {
			out += "; "
		}

		out += s
	}

	return out
}

// forward parses the raw frame into a conversation message and sends it on the
// out channel. An unknown message type (ParseMessage returns nil, nil) is
// silently dropped, matching the Python parse_message skip; a malformed known
// type is fatal (recorded and ends the stream), matching the Python
// MessageParseError raise. It returns true when the loop must stop — fatal
// parse error, or the send was abandoned because the engine is closed.
func (e *Engine) forward(raw json.RawMessage) bool {
	msg, err := conversation.ParseMessage(raw)
	if err != nil {
		e.recordFatal(err)

		return true
	}

	if msg == nil {
		return false
	}

	select {
	case e.out <- msg:
		return false
	case <-e.stopSend:
		return true
	}
}

// handleMirror peels a transcript_mirror frame to the batcher; it never reaches
// consumers.
func (e *Engine) handleMirror(raw json.RawMessage) {
	if e.mirror == nil {
		return
	}

	var f transcriptMirrorFrame
	if err := json.Unmarshal(raw, &f); err != nil {
		return
	}

	e.mirror.Enqueue(f.FilePath, f.Entries)
}

// handleControlResponse resolves a pending outbound request by request_id.
func (e *Engine) handleControlResponse(raw json.RawMessage) {
	var env controlResponseEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}

	id := env.Response.RequestID

	e.mu.Lock()

	ch, ok := e.pending[id]
	if ok {
		delete(e.pending, id)
	}
	e.mu.Unlock()

	if ok {
		ch <- env.Response
	}
}

// handleCancel cancels an in-flight inbound handler and writes NO response,
// matching the Python control_cancel_request path.
func (e *Engine) handleCancel(raw json.RawMessage) {
	var w struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(raw, &w); err != nil || w.RequestID == "" {
		return
	}

	e.inflightMu.Lock()

	cancel, ok := e.inflight[w.RequestID]
	if ok {
		delete(e.inflight, w.RequestID)
	}
	e.inflightMu.Unlock()

	if ok {
		cancel()
	}
}

// drainPendingFromErr drains with the recorded fatal error (if any) as the
// failure text.
func (e *Engine) drainPendingFromErr() {
	e.drainPending(e.Err())
}

// drainPending unblocks every pending control request when the stream ends so
// they fail fast instead of timing out.
func (e *Engine) drainPending(fatal error) {
	text := "stream closed"
	if fatal != nil {
		text = fatal.Error()
	}

	e.mu.Lock()
	for id, ch := range e.pending {
		delete(e.pending, id)

		ch <- controlResponse{Subtype: respSubtypeError, RequestID: id, Error: text}
	}
	e.mu.Unlock()
}

// firstResultSignal fires the first-result event exactly once.
func (e *Engine) firstResultSignal() {
	e.firstResultOnce.Do(func() { close(e.firstResult) })
}

// finishMirror flushes and closes the batcher on read-loop exit so an early EOF
// does not drop entries batched this turn.
func (e *Engine) finishMirror(ctx context.Context) {
	if e.mirror != nil {
		e.mirror.Close(ctx)
	}
}

func (e *Engine) setLastErrText(text *string) {
	e.lastErrMu.Lock()
	e.lastErrText = text
	e.lastErrMu.Unlock()
}

// send issues an outbound control request and blocks until the correlated
// response arrives, the timeout elapses, or ctx is cancelled. request_id is
// "req_<counter>_<4-byte-hex>", matching the Python SDK.
func (e *Engine) send(ctx context.Context, body map[string]any, timeout time.Duration) (json.RawMessage, error) {
	if e.closed.Load() {
		return nil, &ProtocolError{Msg: "engine is closed"}
	}

	id := e.nextRequestID()
	ch := make(chan controlResponse, 1)

	e.mu.Lock()
	e.pending[id] = ch
	e.mu.Unlock()

	env := controlRequestEnvelope{Type: typeControlRequest, RequestID: id, Request: body}

	payload, err := json.Marshal(env)
	if err != nil {
		e.dropPending(id)

		return nil, &ProtocolError{Msg: "marshal control request", Err: err}
	}

	if err := e.tr.Write(ctx, append(payload, '\n')); err != nil {
		e.dropPending(id)

		return nil, &ProtocolError{Msg: "write control request", Err: err}
	}

	return e.awaitResponse(ctx, id, ch, subtypeOf(body), timeout)
}

// awaitResponse blocks for the response correlated to id.
func (e *Engine) awaitResponse(
	ctx context.Context,
	id string,
	ch chan controlResponse,
	subtype string,
	timeout time.Duration,
) (json.RawMessage, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case resp := <-ch:
		if resp.Subtype == respSubtypeError {
			msg := resp.Error
			if msg == "" {
				msg = "Unknown error"
			}

			return nil, &ProtocolError{Msg: msg}
		}

		return resp.Response, nil
	case <-timer.C:
		e.dropPending(id)

		return nil, &ProtocolError{Msg: "control request timeout: " + subtype}
	case <-ctx.Done():
		e.dropPending(id)

		return nil, &ProtocolError{Msg: "control request cancelled: " + subtype, Err: ctx.Err()}
	}
}

func (e *Engine) dropPending(id string) {
	e.mu.Lock()
	delete(e.pending, id)
	e.mu.Unlock()
}

func (e *Engine) nextRequestID() string {
	n := e.reqCounter.Add(1)

	var b [4]byte

	_, _ = rand.Read(b[:])

	return "req_" + uint64ToString(n) + "_" + hex.EncodeToString(b[:])
}

func subtypeOf(body map[string]any) string {
	if s, ok := body["subtype"].(string); ok {
		return s
	}

	return ""
}

// uint64ToString renders n in base 10 without pulling strconv into the hot path
// of every request ID.
func uint64ToString(n uint64) string {
	if n == 0 {
		return "0"
	}

	var buf [20]byte

	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}

	return string(buf[i:])
}

// Close shuts the engine down: it marks closed, cancels in-flight handlers,
// waits for the read loop to exit, and closes the transport. It is idempotent.
func (e *Engine) Close(ctx context.Context) error {
	var err error

	e.closeOne.Do(func() {
		e.closed.Store(true)

		// Unblock a read loop parked on a full out channel with no consumer so
		// it can observe the closed transport and exit.
		close(e.stopSend)

		// Same lock spawnInbound holds across its closed-check + Add, so after
		// this section no new handler can register and every registered one has
		// been cancelled — making the Wait below race-free.
		e.inflightMu.Lock()
		for id, cancel := range e.inflight {
			delete(e.inflight, id)
			cancel()
		}
		e.inflightMu.Unlock()

		// Close the transport BEFORE waiting on handlers: a handler can be
		// blocked in an uncancellable stdin pipe write, and only killing the
		// process (closing the pipe) unblocks it. Waiting first would deadlock.
		err = e.tr.Close()

		e.handlersWG.Wait()

		// Only wait for the read loop if Start actually launched it. A Connect
		// that fails at the transport stage (bad CLI path, version check) tears
		// down before Start, so readDone would never be closed and this wait
		// would block forever — deadlocking the sole goroutine.
		if e.started.Load() {
			<-e.readDone
		}
	})

	return err
}

// WaitForFirstResultAndEndInput closes stdin, optionally waiting for the first
// result message first. The wait happens only when SDK MCP servers or hooks are
// configured, matching the Python SDK: those features require stdin to stay open
// for the bidirectional control round-trip until the turn completes.
func (e *Engine) WaitForFirstResultAndEndInput(ctx context.Context) error {
	if e.HasSDKServers() || e.HasHooks() {
		select {
		case <-e.firstResult:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return e.tr.EndInput()
}
