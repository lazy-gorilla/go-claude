# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-06-16

### Added
- MIT `LICENSE`, GitHub Actions CI (test -race / lint / govulncheck), codecov
  coverage reporting, release automation (release-please), and this changelog.
- Image content blocks in user messages / `Client.QueryBlocks` (multimodal
  input passthrough).
- **Public vocabulary packages**: `conversation`, `config`, `hook`,
  `permission`, `mcpserver`, `session`, `transport`, `sdkerr` — every root
  alias now targets a package pkg.go.dev renders, so field-level docs are one
  click away (internal packages were never rendered).
- Typed token/cost accounting: `ResultMessage.Usage` (snake_case wire) and
  `ResultMessage.ModelUsage` (camelCase wire — the CLI emits the two shapes
  differently); raw bytes remain in `RawUsage`/`RawModelUsage`.
- `TurnError` + `ResultMessage.Err()` + `MessageStream.Final()`: completed-but-
  failed turns are now ordinary Go errors carrying the full result.
- `RecvContext`/`SeqContext`/`FinalContext`: cancellable stream consumption
  with non-poisoning semantics (cancellation abandons the wait only).
- Typed hooks: defined `HookEvent` type, sealed per-event `InputPayload` union
  with `Input.Typed()`, `PermissionDecision` constants, `MatchTool`/`MatchAll`.
- `toolinput` package: typed input shapes for 13 built-in tools, plus
  `DecodeInput` on `ToolUseBlock`/`ServerToolUseBlock`.
- `Client.QueryBlocks`: typed multi-block sender (text, tool_result, RawBlock
  passthrough for e.g. images).
- `NewToolFor[T]`: MCP tool builder deriving the JSON Schema from a Go struct;
  handlers receive typed args; malformed model args answered as isError
  results.
- `QueryStructured[T]`: schema-from-T structured output in one call, returning
  a typed value alongside the `ResultMessage`; `ErrNoStructuredOutput`.
- `MessageStream.Stats()`: passive tool_use/tool_result pairing diagnostics.
- `WithClient`: context-manager helper guaranteeing Connect/Close.
- `WithStrictVersionCheck` + `VersionMismatchError`: opt-in typed connect
  error for below-minimum CLI versions (default remains warn-only).

### Fixed
- `QueryText` returned a plain `fmt.Errorf` for failed turns, violating the
  documented "every SDK error matches `ErrClaudeSDK`" contract; it now returns
  a `*TurnError`.

### Changed
- `ResultMessage.Usage`/`ModelUsage` changed from `json.RawMessage` to typed
  structs (sanctioned pre-1.0 break; raw frames remain available via
  `RawUsage`/`RawModelUsage`).
- `HookEvent` (and `PermissionDecision`) changed from string aliases to
  defined types — the release's one intentional compile break: map literals
  and constant users are unaffected; code that typed hook maps as
  `map[string]...` needs `map[claude.HookEvent]...`.
- Observable only: `%T` / `reflect.PkgPath` strings for vocabulary types lose
  the `internal/` segment after the package promotion.
- Adopted `github.com/samber/lo` for collection and pointer plumbing
  (lo.Map/Keys/FilterMap/MapToSlice/MapValues/KeyBy/ToAnySlice/Assign,
  lo.ToPtr/lo.FromPtrOr). +1 module, 0 new transitive modules.
- Module import path is now `github.com/lazy-gorilla/go-claude` (was
  `github.com/chai-rs/go-claude`); update imports accordingly.

### Removed
- `claude.Ptr` — use `lo.ToPtr` directly (same signature and semantics).

## [0.1.0]

Initial pre-release: one-shot `Query`/`QueryText`, stateful `Client`, hooks,
permission callbacks, in-process MCP servers, session stores and resume,
`claudetest` fake transport.
