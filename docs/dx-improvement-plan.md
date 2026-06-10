# DX Improvement Plan

**Date:** 2026-06-10 · **Baseline:** `main` @ `5cb4f57` · **Companion:** [`dx-comparison-report.md`](dx-comparison-report.md)

Goal: close every gap where a community Go SDK (connerohnesorge, severity1) beats us, and ship the three features none of the Go SDKs have — so `go doc`, the error model, typed surfaces, and tooling are at least at parity everywhere and ahead where it counts.

Provenance: every item below traces to a recommendation that survived independent feasibility vetting against this codebase; the two open designs (package restructure, sequencing) got a dedicated design round with the import graph verified from source.

## Principles

1. **Zero breaking changes, with one documented exception.** Every root identifier keeps its name and type identity (aliases are transparent; `ErrClaudeSDK` stays the same var instance so `errors.Is` chains hold). Verified per milestone with `apidiff` against a pre-change worktree plus a committed alias-compat test. The single carved-out exception: `hook.Event` (and `PermissionDecision` literals) change from string *aliases* to *defined types* in M2-1 — map-literal and constant users are unaffected, but code that typed hook maps as `map[string]…` breaks at compile time. This is accepted deliberately (typos compiling is worse), release-noted, and is the only line the apidiff gate may flag.
2. **Python parity is a floor, not a ceiling.** Nothing removes a parity behavior; typed extras (tool inputs, structured output) exceed parity the way the official TS SDK does.
3. **Single dependency posture.** The reflective schema generator is hand-rolled (~150 lines, MCP subset); `go.mod` keeps only `golang.org/x/text`.
4. **Everything fake-testable.** Each item's tests run through `claudetest.FakeTransport`; no item may require the real CLI.

## Milestones at a glance (18.25 engineer-days ≈ 4 weeks single-engineer)

| Milestone | Items | Days | Depends on | Theme |
|---|---|---|---|---|
| **M0 table-stakes** | 4 | 2.75 | — | LICENSE, CI/codecov/CHANGELOG, `TurnError` bug fix, typed `Usage`/`ModelUsage` |
| **M1 visibility** | 3 | 3.75 | M0 | Package restructure (the P0), config/session split, doc.go decision table |
| **M2 typed surfaces** | 5 | 5.75 | M1 (mostly) | Typed hooks, `toolinput` package, `QueryBlocks`, `Final()`, `RecvContext` |
| **M3 differentiators** | 4 | 4.25 | M0-3, M2-5, schema gen | Schema reflector, `NewToolFor[T]`, `QueryStructured[T]`, stream stats |
| **M4 polish + release** | 3 | 1.75 | all | `WithClient`, strict version check, README/CHANGELOG/tag v0.2.0 |

Parallelizable at any time (no restructure dependency): M2-5 (`RecvContext`), M3-1 (schema gen), M4-1 (`WithClient`), M0-* (all). M1-3 (doc.go) waits for M1-1 only because its text points readers at the newly public subpackages.

---

## M0 — Table stakes (2.75d)

**M0-1 · MIT LICENSE (0.25d).** `LICENSE` at root (MIT, matching upstream `claude-agent-sdk-python`); README §License changed from the dangling "See repository for license details." to `MIT — see [LICENSE](LICENSE)`.

**M0-2 · CI + coverage + CHANGELOG (1d).** `.github/workflows/ci.yml`: matrix `{go-version-file: go.mod, stable}` — go.mod declares `go 1.25.0`, so never pin 1.23/1.24 (hard toolchain fail); jobs: `go mod verify` + vet, `go test -race -coverprofile`, `codecov-action@v5` (tokenless OIDC, `fail_ci_if_error: false`), golangci-lint, govulncheck. `codecov.yml` ignores `examples/**`. Keep-a-Changelog `CHANGELOG.md`. Makefile gains `cover`/`govulncheck`; `check` target widened. Verified green today: the suite passes hermetically with `claude` absent from PATH.

**M0-3 · `TurnError` + QueryText bug fix (0.5d).** Fixes the contract violation found in review: `QueryText`'s `IsError` path returns a bare `fmt.Errorf` (query.go:106) that does not match `ErrClaudeSDK`. New `TurnError{Result *ResultMessage}` lives in `internal/conversation` — a root-located type would compile today, but M2-4's `ResultMessage.Err()` method must be declared in the type's home package (methods cannot be added at an alias site), and `Err()` returning a root-located `*TurnError` would create an import cycle; placing it in conversation now avoids a later move. `Is(target) == errs.ErrClaudeSDK`, re-aliased from root `errors.go`. `resultFailureText` moves in beside it. Tests: fake-driven failed turn asserts `errors.Is(…, ErrClaudeSDK)` and `errors.As(&TurnError)` with the full result retained.

**M0-4 · Typed `Usage`/`ModelUsage` (1d).** Two wire-shape traps are load-bearing:
- top-level `usage` is **snake_case** (`input_tokens`, `cache_read_input_tokens`);
- `modelUsage` map values are a **different camelCase shape** (`inputTokens`, `cacheReadInputTokens`, `webSearchRequests`, `costUSD`, `contextWindow`).
Separate structs; raw bytes stay available (`RawUsage`) per our RawBlock forward-compat philosophy; lenient decode (unknown shape ⇒ typed fields zero, raw intact). Lands in `internal/conversation` **before** the restructure and moves with it (no double-edit). **Fixture caveat:** no fixture in this repo pins these wire shapes — before locking struct tags, capture an authoritative `result` frame from a live CLI run (or the official TS `sdk.d.ts`) and commit it as the parse-test fixture.

## M1 — Visibility: the package restructure (3.75d)

The headline P0. Design verified feasible (acyclic import graph mapped from source), **zero-break**, est. 2d + 1.5d for the split, 0.25d doc.go.

**Honest expectation (set in release notes too):** `go doc claude.ResultMessage` will *still* print one alias line — empirically verified that godoc never inlines fields at an alias site. What the restructure buys: the alias target stops being dead `internal/` text and becomes a **rendered pkg.go.dev page with full fields, docs, and methods**, one click away. That is the whole achievable win, and it is enough — today the fields are invisible everywhere.

**M1-1 · Promote vocabulary packages (2d).** `git mv` with import rewrites, every root alias retargeted, no test-logic edits:

| From | To | Notes |
|---|---|---|
| `internal/errs` | `sdkerr` | + `ProtocolError` moves in from `internal/control`; sentinel stays the same var instance |
| `internal/conversation` | `conversation` | wholesale incl. `ParseMessage` (deliberately committed API — pairs with raw store entries) |
| `internal/hook` | `hook` | pure vocabulary, zero intra-module imports |
| `internal/permission` | `permission` | minus `WireResponse`, which relocates to `internal/control` (its sole caller) |
| `internal/mcp` | `mcpserver` | renamed to avoid import-tail clash with `modelcontextprotocol/go-sdk/mcp`; `Handle` stays public (testing seam) |
| transport iface + error types | `transport` | interface + `ErrCLINotFound`/`ErrCLIConnection`/`ProcessError`/`CLIJSONDecodeError`; machinery → `internal/subprocess` |

**M1-2 · Split config & session (1.5d).** Public `config` moves **wholesale** — including `ToFlags`/`InitializePayload`. The original design exiled those to an `internal/cliwire` package, but they are exported methods on `config.Options` and therefore already reachable through `claude.Options` today; removing them is an apidiff-visible break, and a delegating shim would create a config→cliwire→config cycle. Keeping them public is the zero-break path, eliminates the ~16 receiver→function conversions (the design's largest mechanical edit), and merely commits already-reachable wire helpers as documented "advanced" API (`RegisteredHook` joins the newly-committed list). Public `session` (Store interfaces, keys/entries/summaries, in-memory store, list/fromstore/import/mutate, **and the root-aliased `ValidationError`/`SessionError` error types** — they are vocabulary and must satisfy acceptance criterion #5) vs `internal/sessionrt` (mirror batcher, resume materialization, validation logic). Two tiny helpers (`mustJSON`, `validateUUID`) get copied with cross-link comments.

**Roll-out order (each step compiles):** sdkerr → leaf moves → session split → config split → transport extraction → root alias retarget + doc sweep → verification.

**Verification gate:** `go build/vet/test -race ./...` with zero test-logic edits; `apidiff` vs a pre-move worktree must report *compatible* (no tags exist yet, so worktree-based, not gorelease); committed alias-compat test (compile-time pins like `var _ claude.ResultMessage = conversation.ResultMessage{}` + `errors.Is(claude.ErrClaudeSDK, sdkerr.ErrClaudeSDK)`); `go doc …/conversation.ResultMessage` prints fields; local `pkgsite` review.

**M1-3 · doc.go decision table (0.25d).** Three-tier table (QueryText / Query / Client) inside a tab-indented block so pkg.go.dev renders it; points readers at the newly public subpackages.

## M2 — Typed surfaces (5.75d)

**M2-1 · Typed hooks (2d).** `hook.Event` becomes a defined type (was `= string`; typos currently compile) — **this is the plan's single sanctioned compile break** (see Principle 1); sealed per-event input union (`PreToolUseHookInput` etc. — **our 10 events**, incl. `PostToolUseFailure`, not conner's TS-derived 11) with shared `InputBase`; `Input.Typed()` decoder; `PermissionDecision` constants replace bare `"deny"` literals; `MatchTool`/`MatchAll` matcher helpers kill the `bash := "Bash"` dance. Also rounds out **typed per-event outputs** (the comparison report committed to these; only PreToolUse/PostToolUse have specific output types today — add the missing events' output structs where the CLI defines them). Callback signature unchanged; `Raw` stays the escape hatch. Lands **after** restructure, written directly into public `hook/`.

**M2-2 · `toolinput` package (1.5d).** `toolinput.Bash`, `toolinput.Edit`, `toolinput.Grep`, … (subpackage avoids `BashInput` stutter; precedent: `claudetest`, `sessionstoretest`) + `DecodeInput` on `ToolUseBlock`/`ServerToolUseBlock`. Plain structs, pointer optionals, lenient decode. Examples drop their hand-rolled structs.

**M2-3 · `Client.QueryBlocks` (1d).** Typed multi-block sender (`*TextBlock`, `*ToolResultBlock`, `*RawBlock` pass-through for images); output-only blocks rejected with `*ConfigError` pre-write. `SendText` deliberately **not** added — `Client.Query(ctx, string)` already is it (vet correction); `Send(json.RawMessage)` stays as the documented Python-parity escape hatch. Real work is the encoder: the ContentBlock union is currently decode-only.

**M2-4 · `ResultMessage.Err()` + `MessageStream.Final()` (0.5d).** `Final()` drains to the terminal result and returns `(*ResultMessage, error)` — result non-nil *alongside* `*TurnError` so cost/usage stay readable on failure. README "Turn errors" section updated to name these as the blessed pattern.

**M2-5 · `RecvContext` / `SeqContext` (0.75d).** `Recv` delegates to `RecvContext(context.Background())`. Two hard requirements from vetting: cancellation must **not poison the stream** (no `done` flip on `ctx.Err()` — severity1 gets this wrong; regression-test it), and docs must state cancellation abandons the wait only (the turn keeps running; `Close` still tears down). Naming per stdlib `QueryContext` precedent.

## M3 — Differentiators (4.25d) — features no Go SDK has

**M3-1 · `internal/schema` reflector (1.5d).** Zero-dependency JSON-Schema generator: json tags, pointer⇒optional / non-pointer⇒required, nested structs/slices/string-keyed maps, `jsonschema:"description=…,enum=…"` tags; unsupported kinds (chan/func/interface) error at call time. Golden-schema tests. Shared foundation — explicitly its own item because both M3-2 and M3-3 depend on it.

**M3-2 · `NewToolFor[T]` (1d).** `NewToolFor("add", "Add two numbers", func(ctx, args AddArgs) (*ToolResult, error))` — schema derived from `T`, args unmarshaled for the handler, malformed args returned as an `IsError` ToolResult naming the bad field (so the model can self-correct). Returns `(*SdkMcpTool, error)` matching `NewTool`; reuses `CreateSdkMcpServer`; `NewTool` stays as the raw hatch. Calculator example shrinks ~130 lines.

**M3-3 · `QueryStructured[T]` (1d).** `QueryStructured[T any](ctx, prompt, opts...) (T, *ResultMessage, error)` — derives the schema from `T`, runs the turn over the already-working `--json-schema` plumbing, decodes `structured_output`. Caller-supplied `WithOutputFormat` rejected with `*ConfigError` (mirrors `Query` rejecting `CanUseTool`); `IsError` ⇒ `*TurnError`; missing output ⇒ `ErrNoStructuredOutput`. Generic free function (Go methods can't take type params).

**M3-4 · `MessageStream.Stats()` (0.75d).** Passive tool_use/tool_result pairing counters updated inline in `RecvContext` (hence the M2-5 dependency — one code path), mutex-guarded; detects truncated/interrupted agent turns. severity1's one unique feature, minus its always-on machinery.

## M4 — Polish + release (1.75d)

**M4-1 · `WithClient` (0.25d).** `WithClient(ctx, fn, opts...)` with `defer errors.Join(err, c.Close())`; Connect-failure skips `fn`.
**M4-2 · Strict version check (0.5d).** We *already* preflight `claude -v` non-fatally (the comparison report's P2 #11 missed this; the design round caught it). Remaining: typed `VersionMismatchError{Found, Minimum}` in `sdkerr` + opt-in `WithStrictVersionCheck`; default stays warn-only (Python parity).
**M4-3 · Release sweep (1d).** README limitations rewritten (the raw-JSON/untyped-hooks/hand-written-schema bullets become features), capability matrix updated, CHANGELOG `[0.2.0]` cut, `doc.go` Version bump — and fix its comment while there: it claims `Version` is reported via `CLAUDE_AGENT_SDK_VERSION`, but the transport actually reports its own `sdkVersion` (`internal/transport/version.go:15`); reconcile the two or correct the doc. **First git tag** `v0.2.0` (also unblocks `gorelease` for all future changes).

---

## Risks

| Risk | Mitigation |
|---|---|
| Expectation: root `go doc` still shows alias one-liners | Framed honestly here and in release notes; doc.go table + subpackage docs carry discovery |
| Two import paths per type (`claude.X` and `conversation.X`) | Subpackage doc headers say "most users import the root package"; README never imports subpackages |
| `%T`/`reflect.PkgPath`/gob strings lose `internal/` segment | Release-note callout; not a compile break |
| Newly committed API (`ParseMessage`, `Handle`, `ToDict`, `Validate`, `ToFlags`, `InitializePayload`, `RegisteredHook`) | Audited deliberately; wire-rendering methods doc-tagged "advanced"; future wire changes need deprecation discipline |
| `hook.Event` defined-type change breaks `map[string]…` hook users | The plan's only sanctioned break; release-noted with a one-line migration (`map[claude.HookEvent]…`) |
| No tags ⇒ no gorelease baseline | apidiff vs pre-move git worktree until `v0.2.0` exists |
| Helper duplication (`mustJSON`, `validateUUID`) | Cross-link comments; revisit if a third copy appears |

## Acceptance criteria (definition of "same level or better")

- [ ] Every scorecard row in the comparison report where a community SDK was ahead is at parity or better: pkg.go.dev field visibility ✓ (M1), hygiene ✓ (M0), typed hooks/tool-inputs/usage ✓ (M0-4, M2-1, M2-2), ctx-aware iteration ✓ (M2-5), `WithClient` ✓ (M4-1).
- [ ] The three all-SDK gaps are shipped: `NewToolFor[T]`, `QueryStructured[T]`, turn-failure-as-typed-error.
- [ ] `apidiff` reports *compatible* against `5cb4f57` — except the single sanctioned `hook.Event`/`PermissionDecision` defined-type change, which must be the only flagged line; alias-compat test in CI.
- [ ] Full suite `-race` green through `claudetest` only (no real CLI in CI).
- [ ] Tagged `v0.2.0` with CHANGELOG; pkg.go.dev renders fields for every vocabulary type one click from the root page.

*Machine-readable inputs: vetted recommendations (`/tmp/dx-compare/result.json`), restructure + sequencing design (`/tmp/dx-compare/design.json`), workflow runs `wf_10547d2d-d45`, `wf_dad124d4-71b`.*
