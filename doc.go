// Package claude is a Go port of the Python claude-agent-sdk. It drives the
// user-installed `claude` CLI over its bidirectional control protocol,
// exposing a one-shot Query, a QueryText convenience, and a stateful Client
// with a pull-based message stream.
//
// # Choosing an entry point
//
//	Capability                              QueryText   Query   Client
//	One-shot text answer                    yes         yes     yes
//	Streaming messages                      -           yes     yes
//	Tool/thinking/cost inspection           -           yes     yes
//	Multi-turn conversation                 -           -       yes
//	Interrupt, SetModel, SetPermissionMode  -           -       yes
//	CanUseTool permission callback          -           -       yes
//	SessionStore mirroring / resume         -           yes     yes
//
// Use QueryText when you only need the final answer string. Use Query to
// stream a single turn's messages (drain the stream, then Close it). Use
// Client for multi-turn sessions and live control operations: Connect once,
// Query per turn, Close when done.
//
// # Vocabulary packages
//
// Every type re-exported here is an alias into a public vocabulary package,
// where field-level documentation renders: [conversation] (messages, content
// blocks, results), [config] (Options), [hook], [permission], [mcpserver]
// (in-process MCP servers), [session] (stores and history), [transport] (the
// I/O boundary), and [sdkerr] (the error sentinel). Most users only import
// this root package; the subpackages exist for documentation and for advanced
// integrations.
//
// Testing without the real CLI: see the claudetest package.
//
// [conversation]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/conversation
// [config]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/config
// [hook]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/hook
// [permission]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/permission
// [mcpserver]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/mcpserver
// [session]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/session
// [transport]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/transport
// [sdkerr]: https://pkg.go.dev/github.com/lazy-gorilla/go-claude/sdkerr
package claude

// Version is the go-claude release version. Note: the version string the
// transport reports to the CLI via CLAUDE_AGENT_SDK_VERSION is the pinned
// agent-SDK protocol version (see internal machinery), not this constant.
const Version = "0.2.0"
