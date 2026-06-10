package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/chai-rs/go-claude/config"
	"github.com/chai-rs/go-claude/conversation"
	"github.com/chai-rs/go-claude/internal/control"
	"github.com/chai-rs/go-claude/internal/sessionrt"
	"github.com/chai-rs/go-claude/internal/subprocess"
	"github.com/chai-rs/go-claude/transport"
)

// Client is the stateful, bidirectional entrypoint to the claude CLI, mirroring
// the Python SDK's ClaudeSDKClient. It owns a transport subprocess and the
// control-protocol Engine over it, and exposes streaming input (Send), a pull
// based message stream (Query), and the live control operations (Interrupt,
// SetPermissionMode, SetModel, MCP management, …).
//
// Lifecycle: NewClient, then Connect once, then Query / Send / control methods,
// then Close. Close is the Go analogue of the Python __aexit__: always defer it
// after a successful Connect so the subprocess is reaped and any materialized
// resume directory is cleaned up.
//
//	c, err := claude.NewClient(claude.WithModel("claude-sonnet-4-5"))
//	if err != nil { return err }
//	if err := c.Connect(ctx); err != nil { return err }
//	defer c.Close()
//
//	stream, err := c.Query(ctx, "What is 2+2?")
//	...
type Client struct {
	opts *config.Options

	// mu guards the mutable session state below so Close can run concurrently
	// with control methods / Query (e.g. an Interrupt issued from another
	// goroutine while the stream is being consumed) without a data race. The
	// blocking engine.Close call is performed outside the lock.
	mu           sync.Mutex
	tr           transport.Transport
	engine       *control.Engine
	materialized *sessionrt.MaterializedResume
	connected    bool
}

// NewClient builds a Client from functional options. It applies the options and
// runs cross-field validation but does not spawn the subprocess — call Connect
// for that. A validation failure (e.g. CanUseTool together with
// PermissionPromptToolName) is returned here as a *ConfigError.
func NewClient(opts ...Option) (*Client, error) {
	o, err := config.NewOptions(opts...)
	if err != nil {
		return nil, err
	}

	return &Client{opts: o}, nil
}

// WithClient connects a Client, runs fn with it, and always closes it — the
// Go analogue of Python's "async with ClaudeSDKClient(...)". Connect failure
// returns without invoking fn; fn's error and Close's error are joined.
//
//	err := claude.WithClient(ctx, func(c *claude.Client) error {
//	    stream, err := c.Query(ctx, "hello")
//	    ...
//	}, claude.WithModel("claude-sonnet-4-5"))
func WithClient(ctx context.Context, fn func(*Client) error, opts ...Option) (err error) {
	c, err := NewClient(opts...)
	if err != nil {
		return err
	}

	if err := c.Connect(ctx); err != nil {
		return err
	}

	defer func() { err = errors.Join(err, c.Close()) }()

	return fn(c)
}

// NewClientWithOptions builds a Client from an already-constructed *Options
// (e.g. a struct literal). It re-runs validation so an invalid combination
// fails fast.
func NewClientWithOptions(o *Options) (*Client, error) {
	if o == nil {
		o = &Options{}
	}

	if err := o.Validate(); err != nil {
		return nil, err
	}

	return &Client{opts: o}, nil
}

// Connect spawns the subprocess and completes the control handshake, mirroring
// the Python connect() ordering: validate session-store options, materialize a
// resume session from the store into a temp CLAUDE_CONFIG_DIR (when configured),
// apply the materialized overrides, route CanUseTool through the stdio
// permission tool, build and connect the transport (which runs the version
// check), wire the transcript-mirror batcher, start the read loop, and send the
// initialize request. On any failure after the subprocess spawns it tears the
// transport down and removes the temp dir before returning.
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return nil
	}

	if err := c.opts.Validate(); err != nil {
		return err
	}

	if err := c.materialize(ctx); err != nil {
		return err
	}

	effective := c.effectiveOptions()

	tr, err := transportFor(effective)
	if err != nil {
		return err
	}

	c.tr = tr
	c.engine = control.NewEngine(c.tr, effective)

	if err := c.startConnected(ctx, effective); err != nil {
		c.teardownAfterFailedConnect(ctx)

		return err
	}

	c.connected = true

	return nil
}

// materialize loads a resume/continue session from the configured SessionStore
// into a temp config dir. A nil result (no store, no resume/continue, or no
// usable candidate) leaves c.materialized nil and falls through to the normal
// spawn path.
func (c *Client) materialize(ctx context.Context) error {
	if c.opts.SessionStore == nil {
		return nil
	}

	m, err := sessionrt.Materialize(ctx, sessionrt.MaterializeOptions{
		Store:                c.opts.SessionStore,
		Resume:               c.opts.Resume,
		ContinueConversation: c.opts.ContinueConversation,
		Cwd:                  c.opts.CWD,
		Env:                  c.opts.Env,
	})
	if err != nil {
		return err
	}

	c.materialized = m

	return nil
}

// effectiveOptions returns the options actually handed to the transport and
// engine: a shallow copy of the configured options with the CanUseTool stdio
// routing and any materialized-resume overrides applied. The original c.opts is
// left untouched so a failed Connect can be retried cleanly.
func (c *Client) effectiveOptions() *config.Options {
	eff := *c.opts

	if eff.CanUseTool != nil {
		// Mirror the Python SDK: a custom permission callback is delivered over
		// the control protocol via the "stdio" permission prompt tool.
		eff.PermissionPromptToolName = "stdio"
	}

	if c.materialized != nil {
		eff.Resume = c.materialized.ResumeSessionID
		eff.ContinueConversation = false
		eff.Env = withConfigDir(eff.Env, c.materialized.ConfigDir)
	}

	return &eff
}

// transportFor returns the transport to connect: the caller-injected one when
// WithTransport was used (rejecting a value of the wrong type with a
// *ConfigError), otherwise the default subprocess transport.
func transportFor(o *config.Options) (transport.Transport, error) {
	if o.Transport == nil {
		return subprocess.New(o), nil
	}

	tr, ok := o.Transport.(transport.Transport)
	if !ok {
		return nil, &ConfigError{Msg: fmt.Sprintf(
			"WithTransport value of type %T does not implement claude.Transport", o.Transport,
		)}
	}

	return tr, nil
}

// withConfigDir returns a copy of env with CLAUDE_CONFIG_DIR set to dir so the
// subprocess reads the materialized resume layout.
func withConfigDir(env map[string]string, dir string) map[string]string {
	out := make(map[string]string, len(env)+1)
	for k, v := range env {
		out[k] = v
	}

	out["CLAUDE_CONFIG_DIR"] = dir

	return out
}

// startConnected connects the transport, wires the mirror batcher, starts the
// engine read loop, and runs the initialize handshake.
func (c *Client) startConnected(ctx context.Context, effective *config.Options) error {
	if err := c.tr.Connect(ctx); err != nil {
		return err
	}

	c.attachMirror(effective)

	c.engine.Start(ctx)

	if _, err := c.engine.Initialize(ctx); err != nil {
		return err
	}

	return nil
}

// attachMirror wires the transcript-mirror batcher when a SessionStore is
// configured, pointing it at the materialized projects dir (or the default
// when no resume materialization happened) and routing append failures back
// through the engine as system messages.
func (c *Client) attachMirror(effective *config.Options) {
	if effective.SessionStore == nil {
		return
	}

	projectsDir := projectsDirForMirror(c.materialized)
	batcher := sessionrt.NewTranscriptMirrorBatcher(
		effective.SessionStore,
		projectsDir,
		c.engine.ReportMirrorError,
		effective.SessionStoreFlush,
	)
	c.engine.SetMirror(batcher)
}

// teardownAfterFailedConnect closes the engine/transport and removes the temp
// resume dir, mirroring the Python connect()'s disconnect-then-raise ordering
// (close the subprocess before deleting the dir it points at).
func (c *Client) teardownAfterFailedConnect(ctx context.Context) {
	if c.engine != nil {
		_ = c.engine.Close(ctx)
	}

	if c.materialized != nil {
		_ = c.materialized.Cleanup()
		c.materialized = nil
	}

	c.engine = nil
	c.tr = nil
}

// Query starts a turn by sending prompt as a user message and returns a stream
// over the resulting messages up to and including the ResultMessage. It mirrors
// the Python client.query() string path. For SDK MCP servers or hooks, stdin is
// kept open until the first result arrives (the engine handles that on Close).
func (c *Client) Query(ctx context.Context, prompt string) (*MessageStream, error) {
	c.mu.Lock()
	tr, engine, connected := c.tr, c.engine, c.connected
	c.mu.Unlock()

	if !connected || tr == nil {
		return nil, &CLIConnectionError{Msg: "not connected; call Connect first"}
	}

	if err := writeUserMessage(ctx, tr, prompt, "default"); err != nil {
		return nil, err
	}

	return newMessageStream(engine), nil
}

// QueryBlocks starts a turn from typed content blocks and returns the
// MessageStream carrying the reply, exactly as Query does for a plain string.
// Accepted blocks: *TextBlock, *ToolResultBlock, and *RawBlock (verbatim
// passthrough for block types the SDK does not model yet, e.g. images).
// Output-only blocks (*ThinkingBlock, *ToolUseBlock, *ServerToolUseBlock,
// *ServerToolResultBlock) are rejected with a *ConfigError before anything is
// written. Ignoring the returned stream is safe: the engine multiplexes one
// message channel, so the reply can also be consumed from a previously
// obtained stream.
func (c *Client) QueryBlocks(ctx context.Context, blocks ...ContentBlock) (*MessageStream, error) {
	c.mu.Lock()
	tr, engine, connected := c.tr, c.engine, c.connected
	c.mu.Unlock()

	if !connected || tr == nil {
		return nil, &CLIConnectionError{Msg: "not connected; call Connect first"}
	}

	content, err := conversation.EncodeUserBlocks(blocks)
	if err != nil {
		return nil, &ConfigError{Msg: "QueryBlocks: " + err.Error()}
	}

	msg := map[string]any{
		"type":               "user",
		"message":            map[string]any{"role": "user", "content": json.RawMessage(content)},
		"parent_tool_use_id": nil,
		"session_id":         "default",
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return nil, &CLIConnectionError{Msg: "marshal user message", Err: err}
	}

	if err := tr.Write(ctx, append(payload, '\n')); err != nil {
		return nil, err
	}

	return newMessageStream(engine), nil
}

// Send streams one user-message frame on an already-connected session, for
// multi-turn streaming input. msg is a raw user-message object (e.g.
// {"type":"user","message":{"role":"user","content":"…"}}); a missing
// session_id is defaulted to "default". Consume the reply via the MessageStream
// returned by the original Query (the engine multiplexes one stream). Send is
// the raw escape hatch (the Go analogue of Python's AsyncIterable[dict]
// streaming-input path); prefer Query for plain text and QueryBlocks for typed
// content.
func (c *Client) Send(ctx context.Context, msg json.RawMessage) error {
	c.mu.Lock()
	tr, connected := c.tr, c.connected
	c.mu.Unlock()

	if !connected || tr == nil {
		return &CLIConnectionError{Msg: "not connected; call Connect first"}
	}

	framed, err := ensureSessionID(msg, "default")
	if err != nil {
		return err
	}

	return tr.Write(ctx, append(framed, '\n'))
}

// writeUserMessage frames a string prompt as a user message and writes it to
// stdin, matching the Python client's string-prompt envelope.
func writeUserMessage(ctx context.Context, tr transport.Transport, prompt, sessionID string) error {
	msg := map[string]any{
		"type":               "user",
		"message":            map[string]any{"role": "user", "content": prompt},
		"parent_tool_use_id": nil,
		"session_id":         sessionID,
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return &CLIConnectionError{Msg: "marshal user message", Err: err}
	}

	return tr.Write(ctx, append(payload, '\n'))
}

// ensureSessionID injects session_id into a raw user-message object when absent,
// mirroring the Python streaming-input default.
func ensureSessionID(msg json.RawMessage, sessionID string) (json.RawMessage, error) {
	var m map[string]any
	if err := json.Unmarshal(msg, &m); err != nil {
		return nil, &CLIConnectionError{Msg: "invalid user message", Err: err}
	}

	if _, ok := m["session_id"]; !ok {
		m["session_id"] = sessionID
	}

	out, err := json.Marshal(m)
	if err != nil {
		return nil, &CLIConnectionError{Msg: "marshal user message", Err: err}
	}

	return out, nil
}

// Interrupt sends an interrupt control request, aborting the current turn.
func (c *Client) Interrupt(ctx context.Context) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.Interrupt(ctx)
}

// SetPermissionMode changes the global permission mode mid-session.
func (c *Client) SetPermissionMode(ctx context.Context, mode PermissionMode) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.SetPermissionMode(ctx, mode)
}

// SetModel changes the AI model mid-session. A nil model clears the override.
func (c *Client) SetModel(ctx context.Context, model *string) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.SetModel(ctx, model)
}

// RewindFiles rewinds tracked files to their state at userMessageID. Requires
// file checkpointing.
func (c *Client) RewindFiles(ctx context.Context, userMessageID string) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.RewindFiles(ctx, userMessageID)
}

// ReconnectMCPServer reconnects a disconnected or failed MCP server by name.
func (c *Client) ReconnectMCPServer(ctx context.Context, serverName string) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.ReconnectMCPServer(ctx, serverName)
}

// ToggleMCPServer enables or disables an MCP server by name.
func (c *Client) ToggleMCPServer(ctx context.Context, serverName string, enabled bool) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.ToggleMCPServer(ctx, serverName, enabled)
}

// StopTask stops a running task by its task_notification ID.
func (c *Client) StopTask(ctx context.Context, taskID string) error {
	engine, err := c.requireEngine()
	if err != nil {
		return err
	}

	return engine.StopTask(ctx, taskID)
}

// GetMCPStatus returns the live MCP server connection status, parsed into a
// McpStatusResponse.
func (c *Client) GetMCPStatus(ctx context.Context) (*McpStatusResponse, error) {
	engine, err := c.requireEngine()
	if err != nil {
		return nil, err
	}

	raw, err := engine.GetMCPStatus(ctx)
	if err != nil {
		return nil, err
	}

	var resp McpStatusResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, &ControlProtocolError{Msg: "decode mcp_status response", Err: err}
	}

	return &resp, nil
}

// GetContextUsage returns the current context-window usage breakdown as the raw
// CLI response object (the same data the /context command shows).
func (c *Client) GetContextUsage(ctx context.Context) (json.RawMessage, error) {
	engine, err := c.requireEngine()
	if err != nil {
		return nil, err
	}

	return engine.GetContextUsage(ctx)
}

// GetServerInfo returns the cached initialize result (available commands, output
// styles, server capabilities) obtained during Connect, or nil before Connect.
func (c *Client) GetServerInfo() json.RawMessage {
	c.mu.Lock()
	engine := c.engine
	c.mu.Unlock()

	if engine == nil {
		return nil
	}

	return engine.GetServerInfo()
}

// Close shuts the session down: it closes the engine and transport (reaping the
// subprocess) and removes any materialized resume directory. It is idempotent
// and safe to defer immediately after a successful Connect.
func (c *Client) Close() error {
	c.mu.Lock()
	engine := c.engine
	materialized := c.materialized
	c.engine = nil
	c.tr = nil
	c.materialized = nil
	c.connected = false
	c.mu.Unlock()

	var err error
	if engine != nil {
		err = engine.Close(context.Background())
	}

	if materialized != nil {
		_ = materialized.Cleanup()
	}

	return err
}

// requireEngine returns the live engine for a control operation, or an error if
// the client is not connected. Reading the pointer under the lock keeps a
// concurrent Close (which nils it) from racing the control call.
func (c *Client) requireEngine() (*control.Engine, error) {
	c.mu.Lock()
	engine := c.engine
	c.mu.Unlock()

	if engine == nil {
		return nil, &CLIConnectionError{Msg: "not connected; call Connect first"}
	}

	return engine, nil
}
