# claude-agent-sdk-go

A Go port of Anthropic's Python [`claude-agent-sdk`](https://github.com/anthropics/claude-agent-sdk-python). It drives the locally installed `claude` CLI over its bidirectional control protocol and exposes a one-shot `Query` plus a stateful, interactive `Client` with a pull-based message stream.

> **Status:** pre-release (`v0.2.0`). API may still change before v1.

## How it works

The SDK does **not** call the Anthropic API directly. It spawns the user-installed `claude` CLI as a subprocess and speaks its control protocol over stdio. This means:

- You need the `claude` CLI installed (`>= 2.0.0`) and authenticated.
- Auth and model availability come from the CLI — subscription login works; no `ANTHROPIC_API_KEY` is required or injected.
- Sessions are read from and written to the same on-disk store the CLI uses (`~/.claude/projects/...`).

## Requirements

- Go (module floor declared in [`go.mod`](go.mod))
- The [`claude` CLI](https://docs.claude.com/en/docs/claude-code) on `PATH`, version `>= 2.0.0`, authenticated.

## Install

```sh
go get github.com/lazy-gorilla/go-claude
```

```go
import claude "github.com/lazy-gorilla/go-claude"
```

## Quick start — one-shot `Query`

The shortest path is `QueryText`: one prompt in, final text out.

```go
answer, err := claude.QueryText(ctx, "What is the capital of France?")
```

For streaming, `Query` is fire-and-forget: it connects a fresh session, sends one prompt, and streams the result. Drain the stream to completion, then `Close` it to reap the subprocess.

```go
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/lazy-gorilla/go-claude"
)

func main() {
	ctx := context.Background()

	stream, err := claude.Query(ctx, "What is the capital of France?")
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		if am, ok := msg.(*claude.AssistantMessage); ok {
			fmt.Println(am.Text())
		}
	}
}
```

`AssistantMessage.Text()` concatenates the text blocks; type-switch on `msg` / `am.Content` when you need tool calls, thinking, or stream events.

`Query` cannot use a `CanUseTool` permission callback (that needs streaming mode) — use `Client` for tool gating.

## Interactive `Client`

For multi-turn, stateful conversations and live control operations (interrupt, model swap, MCP management), use `Client`. Lifecycle is `NewClient` → `Connect` → `Query`/`Send` → `Close`.

```go
c, err := claude.NewClient(claude.WithModel("claude-sonnet-4-5"))
if err != nil {
	log.Fatal(err)
}
if err := c.Connect(ctx); err != nil {
	log.Fatal(err)
}
defer c.Close()

stream, err := c.Query(ctx, "What is 2 + 2?")
if err != nil {
	log.Fatal(err)
}

for msg, err := range stream.Seq() {
	// ...
}
```

The context passed to `Connect` governs connection establishment only — cancelling it later does **not** kill the session. The subprocess lives until `Close`.

## Errors

Every SDK error matches `errors.Is(err, claude.ErrClaudeSDK)` and has a concrete type for `errors.As`: `CLINotFoundError`, `CLIConnectionError`, `ProcessError` (CLI exited non-zero; carries `ExitCode` and captured stderr), `CLIJSONDecodeError`, `MessageParseError`, `ControlProtocolError`, `ConfigError`, `ValidationError`, `SessionError`, `TurnError`, `VersionMismatchError`.

Two distinct failure surfaces to handle:

- **Stream errors** — if the session dies mid-turn, `Recv`/`Seq` yield the fatal error (e.g. `*ProcessError`) after the buffered messages; a clean end is plain `io.EOF` (`Seq` just stops).
- **Turn errors** — a turn can complete and still fail (budget exceeded, max turns). The blessed pattern is `res, err := stream.Final()`: on failure `err` is a `*TurnError` and `res` is still the full `ResultMessage` (cost/usage readable). On the raw `Recv` path, check `res.Err()`.

## Resuming a session

The session ID arrives on every message of a turn — most conveniently on the terminal `ResultMessage.SessionID`. Store it, then pass it to `WithResume` later (`ListSessions` can also recover IDs from disk):

```go
stream, err := claude.Query(ctx, "Continue where we left off.",
	claude.WithResume(sessionID))
```

`WithForkSession(true)` branches the resumed conversation instead of appending to it.

## Configuration

Options are functional (`With*`) and passed to both `Query` and `NewClient`:

```go
claude.Query(ctx, prompt,
	claude.WithSystemPrompt(&claude.SystemPromptString{Text: "You are concise."}),
	claude.WithAllowedTools("Read", "Write"),
	claude.WithMaxTurns(1),
	claude.WithMaxBudgetUSD(0.50),
)
```

Covered areas: model, system prompt, max turns, working/added directories, env, agents, plugins, thinking, sandbox, partial-message streaming, USD budget cap, tool gating, hooks, in-process MCP servers, session persistence, and resume/continue/fork. See the `examples/` directory and [`docs/capabilities-report.md`](docs/capabilities-report.md) for the full surface.

## What you can build

| Area | Capability | Key API | Example |
|---|---|---|---|
| One-shot | Fire a prompt, stream to result | `Query` | `quick_start` |
| Interactive | Multi-turn stateful session | `NewClient` → `Connect` → `Query`/`Send` → `Close` | `streaming_mode` |
| Streaming | Incremental / partial output | `WithIncludePartialMessages`, `StreamEvent` | `include_partial_messages` |
| Budget | Hard USD cap per run | `WithMaxBudgetUSD` | `max_budget_usd` |
| Tool gating | Allow/deny each tool call live | `WithCanUseTool` (Client only) | `tool_permission_callback` |
| Hooks | PreToolUse/PostToolUse/Stop/… matchers; block or rewrite | `WithHooks` | `hooks` |
| In-proc MCP | Expose Go funcs as Claude tools | `NewToolFor[T]` (schema derived from your struct) or raw `NewTool` + `CreateSdkMcpServer` (tools are named `mcp__<server>__<tool>` — use that full name in `WithAllowedTools` / permission rules) | `mcp_calculator` |
| Turn control | Interrupt, stop task, swap model/mode, rewind files | `Interrupt`, `StopTask`, `SetModel`, `SetPermissionMode`, `RewindFiles` | — |
| Continuity | Resume / continue / fork | `WithResume` / `WithContinueConversation` / `WithForkSession` | — |
| History | Browse recorded sessions | `ListSessions` / `GetSessionInfo` / `GetSessionMessages` | `list_sessions` |
| Persistence | Custom session storage + transcript mirroring | `WithSessionStore` | — |
| Structured output | Typed answers, schema derived from a Go struct | `QueryStructured[T]` | — |
| Typed tool calls | Decode built-in tool inputs without hand-written structs | `toolinput` package + `ToolUseBlock.DecodeInput` | — |
| Lifecycle | Connect/Close guaranteed by scope | `WithClient(ctx, fn, opts...)` | — |
| Cancellation | Abandon a wait without killing the turn | `RecvContext` / `SeqContext` / `FinalContext` | — |
| Turn outcome | Failed turns as typed errors; drain-to-result | `stream.Final()`, `res.Err()`, `*TurnError` | — |
| Diagnostics | CLI stderr stream; tool-call pairing stats | `WithStderr` callback, `stream.Stats()` | `stderr_callback` |

## Examples

Runnable programs live under [`examples/`](examples/). Run one with:

```sh
go run ./examples/quick_start
```

| Example | Shows |
|---|---|
| `quick_start` | Basic query, custom options, tool use |
| `streaming_mode` | Interactive multi-turn `Client` |
| `include_partial_messages` | Incremental streaming output |
| `system_prompt` | System-prompt configuration |
| `agents` | Custom agent definitions |
| `setting_sources` | Setting-source layering |
| `plugin_example` | Plugins |
| `max_budget_usd` | Hard USD budget cap |
| `tool_permission_callback` | Live tool gating via `CanUseTool` |
| `hooks` | Hook matchers (block / rewrite) |
| `mcp_calculator` | In-process MCP tool server |
| `list_sessions` | Browsing recorded session history |
| `stderr_callback` | CLI stderr diagnostics |

## Limitations

- **CLI-bound** — requires a user-installed, authenticated `claude` CLI; models are whatever the CLI exposes.
- **`Query` cannot gate tools** — `CanUseTool` requires streaming mode; use `Client` + `Send`.
- **No active-session discovery** — there is no system-wide "who is running now"; track the `Client` handles your app spawns.
- **History listing is a per-directory disk snapshot** — you must know the project directory; only the main chain is returned (sidechains/metadata dropped).
- **A few live-state returns are untyped** — `GetServerInfo` / `GetContextUsage` hand back `json.RawMessage` to parse (turn usage/cost ARE typed via `ResultMessage.Usage`/`ModelUsage`).

See [`docs/capabilities-report.md`](docs/capabilities-report.md) for the full capabilities-and-limitations matrix with source citations.

## Testing your code

The [`claudetest`](claudetest/) package provides a scriptable in-memory transport so code built on the SDK can be tested without the real CLI. Inject it with `WithTransport`, script the session, assert on what was written:

```go
tr := claudetest.NewFakeTransport()

c, _ := claude.NewClient(claude.WithTransport(tr))
_ = c.Connect(ctx)

stream, _ := c.Query(ctx, "2+2?")
tr.EmitAssistantText("s1", "4")
tr.EmitResult("s1")

for msg, err := range stream.Seq() { /* assert */ }
```

The fake auto-answers control requests (initialize, interrupt, …) so the handshake just works; `FailWith` scripts a mid-turn process death, and `Writes()` exposes every frame the SDK sent. `WithTransport` also accepts any custom `claude.Transport` implementation (e.g. a remote process bridge).

## Development

```sh
make test    # run tests
make lint    # run golangci-lint
```

## License

MIT — see [LICENSE](LICENSE).
