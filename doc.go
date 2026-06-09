// Package claude is a Go port of the Python claude-agent-sdk. It drives the
// user-installed `claude` CLI over its bidirectional control protocol, exposing
// a one-shot Query and a stateful Client with a pull-based message stream.
//
// The public surface lives in this package; the implementation is organized as
// inward-pointing bounded contexts under internal/.
package claude

// Version is the SDK version reported to the CLI via CLAUDE_AGENT_SDK_VERSION.
const Version = "0.1.0"
