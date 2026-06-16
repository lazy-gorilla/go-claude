# DX Comparison: go-claude vs Community Go Claude Agent SDKs

**Date:** 2026-06-10
**Ours:** `github.com/lazy-gorilla/go-claude` @ `5cb4f57` (main, post-review)
**Compared against:**
- `github.com/connerohnesorge/claude-agent-sdk-go` ("conner") — pkg/claude + pkg/clauderrs layout, vendored Python SDK for parity reference
- `github.com/severity1/claude-agent-sdk-go` ("severity1") — flat root package, 20 numbered examples, integration tests

**Method:** three independent fresh-eyes analysts (one per repo, identical 10-point DX rubric, 14 findings each), a cross-repo synthesis instructed to "steal shamelessly," and a feasibility vet of every P0/P1 recommendation against our actual codebase. All 10 P0/P1 recommendations survived vetting (verdict **adapt** — sound idea, sketch refined); none were rejected.

---

## Executive summary

Ours is the strongest of the three on **onboarding** (the only true one-liner: `QueryText`), **streaming ergonomics** (`iter.Seq2` + `Recv`, documented EOF contract), **error model** (only SDK where a mid-turn CLI death reaches the consumer as a typed error — conner swallows EOF silently; severity1 exports `ProcessError` but never constructs it), **testing** (`claudetest.FakeTransport` is the only *scriptable* published fake; severity1 exports the seam but no fake; conner has neither), and **session persistence** (the SessionStore/mirror/resume subsystem has no equivalent in either).

The community SDKs beat us in four places, all fixable:

1. **godoc/pkg.go.dev visibility** — our ~101 type aliases into `internal/` render as one-line stubs with no fields. conner's concrete structs render fully. This is our single worst DX defect; severity1 shares it, so fixing it is also a differentiator.
2. **Repo hygiene** — severity1 ships LICENSE, CI, codecov, fuzz/govulncheck Make targets. We ship none of that, and our README *promises* a license that does not exist.
3. **Typed payload surfaces** — conner's 11 typed hook-input variants, ~20 typed built-in tool-input structs, and typed `Usage`/`ModelUsage` are genuinely better shapes than our `json.RawMessage` + decode-it-yourself approach.
4. **Lifecycle conveniences** — severity1's `WithClient(ctx, fn)` context-manager and ctx-aware `Next(ctx)` iteration.

Neither community SDK is a credible substitute today: conner's options mostly don't reach the CLI (~9 of ~30 fields wired), its in-process MCP runtime is a stub, and its hooks are unreachable through the public API; severity1's `WithTransport` is a silent no-op that injects a bogus CLI flag. But both contain ideas worth taking, and the gaps **all three** share (typed MCP tool builder, typed structured output, turn-failure-as-error) are where we can lead the ecosystem outright.

---

## Scorecard

| Rubric area | ours | conner | severity1 |
|---|---|---|---|
| First five minutes | **Best** — `QueryText` one-liner; ~15-line streaming hello-world | ~75-line quickstart, manual channel select | ~70-line quickstart, but excellent 20-example learning path |
| API shape | Functional options + struct escape hatch; clean Query/Client split | Struct-literal options; unused `Context` field anti-pattern; **most option fields silently dropped** | ~70 functional options, all wired; `WithClient` context manager |
| Streaming | `Recv` + `iter.Seq2`; result-terminated EOF contract | Two-channel select loop, nil-message sentinels | Iterator `Next(ctx)` (ctx-aware — better than ours) + raw channel |
| Text extraction | `AssistantMessage.Text()` | Double type-switch, zero helpers, duplicate text-block types | Double type-switch, zero helpers |
| Error model | Sentinel + typed errors; **mid-turn death surfaces as typed error** | Rich taxonomy (9 categories × ~40 codes) but **EOF swallowed on CLI death** | Proper taxonomy + `As*Error` helpers but `ProcessError` never constructed |
| MCP tools | Hand-written JSON schema strings (weak); wire-correct runtime | API exists but **runtime is a stub** | Simple + thread-safe; `WithToolAnnotations`; hand-written `map[string]any` schemas |
| Hooks/permissions | Stringly typed, decode-it-yourself (weak) | **Best shape** (11 typed variants, `DecodeHookInput`) but unreachable via public API | Parsed-but-`any` payloads requiring assertions |
| Testing | **Best** — scriptable `claudetest.FakeTransport` + conformance suite | No seams; client untestable against fakes | Exported seam + visible CI/codecov, but no published fake; `WithTransport` no-op bug |
| godoc/pkg.go.dev | **Worst tie** — alias farm, no fields visible | **Best** — concrete structs render fully | Worst tie — same alias farm |
| Docs trust | Accurate README; examples compile | Claims "Official", broken badge, empty Architecture section | Accurate; ARCHITECTURE.md, CONTRIBUTING.md, learning path |
| Distinctive | SessionStore mirror/resume/fork; forward-compat `RawBlock` | CLI version preflight; subprocess identity | StreamValidator telemetry; rate-limit heartbeat messages |

---

## Recommendations

All P0/P1 items were independently feasibility-vetted against the codebase; "vet notes" carry the corrections the vetting agents made to the original sketches.

### P0 — most users hit it

**1. Make struct fields visible on godoc/pkg.go.dev** *(inspiration: conner's flat `pkg/claude`)*
~101 aliases (68 in types.go, 23 in options.go, 10 in errors.go) hide every field of `ResultMessage`, `Options`, hook/permission types from documentation. `go doc claude.ResultMessage` prints one alias line.
*Vet notes:* the naive "define vocabulary in root, import from internal" sketch creates an import cycle — the workable path is moving vocabulary packages to exported subpackages (e.g. `claudemsg` or promoting `internal/conversation` wholesale) re-aliased from root, or generating doc-bearing wrapper types. Needs a small design round; the *diagnosis* is unambiguous and P0.

**2. LICENSE + GitHub Actions CI + coverage signal** *(inspiration: severity1)*
No LICENSE exists despite README §License pointing at one; no `.github/`, no CHANGELOG, no tags despite advertising v0.1.0. Hard corporate-adoption blocker, one-day fix.
*Vet notes:* verified CI would be green on stock runners today — the suite passes hermetically with `claude` absent from PATH, `-race` clean. Python parity argues *for* this (the upstream SDK ships MIT + Actions).

**3. Generics-based typed MCP tool builder** *(gap in all three; pattern proven in `modelcontextprotocol/go-sdk` and `mark3labs/mcp-go`)*
`NewToolFor[T](name, desc, func(ctx, args T) (*ToolResult, error))` deriving JSON Schema from `T` via reflection; our calculator example burns ~130 lines on six schema+unmarshal blocks that this reduces to ~6 lines each. Pure wrapper over the existing `SdkMcpTool` — no wire changes.
*Vet notes:* keep raw `NewTool` as the escape hatch; schema derivation must emit the same `{"type":"object"}` default we already use for nil schemas.

**4. Typed `ResultMessage.Usage` / `ModelUsage`** *(inspiration: conner's typed `SDKResultMessage`)*
Token/cost accounting is the most common post-turn need and is bare `json.RawMessage` today. Zero internal consumers → low blast radius.
*Vet notes (important):* the two shapes differ — top-level `usage` is **snake_case** (`input_tokens`) but `modelUsage` map values are **camelCase** with different fields (`inputTokens`, `cacheReadInputTokens`, `costUSD`, `contextWindow`); a shared struct with snake_case tags would silently zero the per-model values. Keep raw bytes accessible (RawBlock philosophy).

### P1 — solid improvements

**5. Turn failure as typed error: `TurnError` + `MessageStream.Final()`** *(gap in all three)*
On the raw Query path an `IsError` result is not a Go error; only `QueryText` checks it.
*Vet notes (bug found):* `QueryText`'s failure path uses bare `fmt.Errorf`, which **breaks our documented "every SDK error matches `ErrClaudeSDK`" promise** — a `TurnError` type fixes an existing inconsistency, not just an enhancement. Fix this regardless of the rest.

**6. Context-aware consumption: `RecvContext(ctx)` / `SeqContext(ctx)`** *(inspiration: severity1's `Next(ctx)`)*
*Vet notes:* premise stronger than stated — since the subprocess deliberately detaches from the caller's ctx (`context.WithoutCancel`), cancelling the Query ctx never unblocks a parked `Recv`; cross-goroutine `Close` is the only escape today. `select` on the channel is trivially safe (no message loss). Naming follows `sql.DB.QueryContext` precedent; keep zero-arg `Recv` (gRPC idiom).

**7. Typed hook inputs + defined enum types** *(inspiration: conner's `hooks.go` — its one excellent subsystem)*
`type Event = string` aliases mean typos compile; hook payloads are decode-it-yourself; permission decisions are bare `"deny"` literals. Port conner's shape: sealed `HookInput` union, `DecodeHookInput`, typed per-event outputs, `PermissionDecision` constants; keep `Input.Raw` as the forward-compat hatch.
*Vet notes:* switching `Event` from alias to defined type is compile-compatible for map-literal users; four sketch corrections recorded in the workflow output.

**8. Typed senders over raw `Send`** *(gap in all three)*
*Vet notes (scope cut):* `SendText` is redundant — `Client.Query(ctx, prompt)` already is exactly that, returning the reply stream. What's missing is the *structured* path: `SendMessage(ctx, blocks ...ContentBlock)` / `SendUserMessage` builders for image+text turns, keeping `Send(json.RawMessage)` as the hatch.

**9. Typed built-in tool inputs + `ToolUseBlock.DecodeInput`** *(inspiration: conner's `tool_inputs.go`, ~20 structs)*
Our hooks example hand-rolls its own `toolUseInput` struct; `hook.Input.Decode` is exact precedent for the decode-method shape. Parity-plus (the official TS SDK types these).

**10. `QueryStructured[T]`** *(gap in all three)*
Reuses the reflective schema generator from #3 + the already-working `--json-schema` plumbing (`flags.go:283`) + existing `StructuredOutput` parsing. One generic call: derive schema from `T`, run the turn, return a typed value. Would be unique among Go SDKs — severity1 has the option but untyped output; conner drops the option silently.

### P2 — nice-to-have

11. **CLI version preflight** with typed `VersionMismatchError` (conner) — note we already run a *non-fatal* `claude -v` check; this would upgrade it to a typed, actionable error.
12. **doc.go decision table** (QueryText vs Query vs Client) so guidance renders on pkg.go.dev, not just the README (conner).
13. **`WithClient(ctx, fn, opts...)`** context-manager guaranteeing Connect/Close (severity1).
14. **Opt-in stream diagnostics** — tool_use/tool_result pairing stats on `MessageStream` (severity1's StreamValidator, their one feature nobody else has).

---

## Immediate action items (independent of the bigger work)

1. **Add a LICENSE file** — the README references one that doesn't exist (P0 #2, the one-hour subset).
2. **Fix `QueryText`'s failure error** to a typed error matching `ErrClaudeSDK` (found by vet #5; it currently contradicts our own errors contract).
3. **Add `.github/workflows/ci.yml`** — verified green today on stock runners.

## What we should *not* copy

- conner's struct-options `Context` field (unused; known anti-pattern), its hard-error handling of unknown message/block types (we deliberately degrade gracefully via `RawBlock`), and its "Official SDK" framing.
- severity1's `ReceiveMessages` raw-channel API alongside the iterator — two consumption surfaces for the same stream invite the multiplexing bugs we already guard against.
- Neither SDK's silent option-dropping (conner: ~21 of ~30 fields; severity1: `WithTransport` no-op marker flag). Our `ConfigError`-on-invalid stance is right; extend it rather than relax it.

---

*Full machine-readable findings (42 per-repo findings, 14 recommendations with vet reasoning and adjusted sketches): workflow run `wf_10547d2d-d45`; extracted copy at `/tmp/dx-compare/result.json`.*
