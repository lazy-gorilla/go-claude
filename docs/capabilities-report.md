# claude-agent-sdk-go — Capabilities & Limitations Report

**Module:** `github.com/thanatorn/claude-agent-sdk-go` · **SDK version:** `0.1.0` (`doc.go:10`)
**Date:** 2026-06-09 · **Status:** functionally complete, 0 commits, unreleased
**Verification basis:** every row below was confirmed against source and/or a live run this session.

---

## 0. Live verification performed

| Check | Method | Result |
|---|---|---|
| CLI present & version | `claude --version` | `2.1.169` at `~/.local/bin/claude` (≥2.0.0) |
| Subscription auth (no API key) | env scan + `env.go:22` `buildEnv` | no `ANTHROPIC_API_KEY`; host env passed through, key never injected |
| Auth storage (macOS) | filesystem check | Keychain + `~/.claude.json` (51 KB); no `.credentials.json` (expected) |
| Project-key ↔ on-disk dir | `projectkey.go:125` vs `~/.claude/projects` | `/Users/chai/Projects/claude-agent-sdk-go` → `-Users-chai-Projects-claude-agent-sdk-go` (match) |
| History listing | `go run examples/list_sessions` | this repo 1 session; claudy 9 sessions; chains read (52 & 758 msgs) |
| Live one-shot turn | minimal `Query("2+2")` | `assistant:"2"`, `is_error=false`, `num_turns=1`, ~4s — billed to subscription |

---

## 1. Session retrieval — history vs. active

| Capability | Supported | API / Symbol | Returns | Source |
|---|:--:|---|---|---|
| List history sessions | ✅ | `ListSessions(dir, *limit, offset)` | `[]SDKSessionInfo`, newest-first, paginated | `types.go:371` → `list_disk.go:72` |
| Single session metadata | ✅ | `GetSessionInfo(dir, sessionID)` | `*SDKSessionInfo` (nil if missing/metadata-only) | `types.go:377` → `list_disk.go:115` |
| Session messages | ✅ | `GetSessionMessages(dir, sessionID, *limit, offset)` | `[]SessionMessage` (main chain only) | `types.go:383` → `list_disk.go:133` |
| Store-backed history | ✅ | `ListSessionsFromStore` / `…InfoFromStore` / `…MessagesFromStore` | same, from a custom `SessionStore` | `types.go:400-411` → `fromstore.go:110` |
| Import disk → store | ✅ | `ImportSessionToStore` | — | `internal/session/importstore.go` |
| **List active/running sessions** | ❌ | — | no API; `SDKSessionInfo` has no liveness/PID field | `store.go:121` (no such field) |
| Hold a live session | ✅ (self-managed) | `NewClient → Connect`, `Query`/`Send` | a `*Client` you track yourself | `client.go:78,221,238` |
| Resume / continue / fork | ✅ | `WithResume` / `WithContinueConversation` / `WithForkSession` / `WithSessionID` | live session bound to prior id | `options.go:177-186` |
| Inspect live session | ✅ | `GetServerInfo()` / `GetContextUsage()` / `GetMCPStatus()` | `json.RawMessage` (untyped) | `client.go:355-385` |

**`SDKSessionInfo` fields** (`store.go:121`): `SessionID, Summary, LastModified, FileSize, CustomTitle, FirstPrompt, GitBranch, Cwd, Tag, CreatedAt`.

**Active-session note:** the SDK has no system-wide "who is running now." Model it yourself by (a) tracking the `Client` handles your app spawns, or (b) inferring from `LastModified` (a `.jsonl` touched seconds ago is likely live) — a heuristic, not a reported status.

---

## 2. Limitations

| # | Limitation | Impact | Evidence |
|---|---|---|---|
| 1 | CLI-bound (no direct API path) | Needs user-installed `claude` ≥2.0.0, authenticated; models = whatever CLI exposes | `env.go`, `transport/discovery.go` |
| 2 | `Query` cannot gate tools | `CanUseTool` rejected with `ConfigError` — use `Client` + `Send` | `query.go:31-33` |
| 3 | `CanUseTool` ⊥ `PermissionPromptToolName` | The two permission paths are mutually exclusive | `validate.go:37` |
| 4 | No active-session discovery | Must track live `Client`s yourself (see §1) | no API in `client.go`/`types.go` |
| 5 | `Send` is low-level | Takes `json.RawMessage`; custom/multimodal msgs = build JSON yourself | `client.go:238` |
| 6 | Listing is per-directory, disk-snapshot | Must know the project dir; messages = main chain only (sidechains/metadata dropped) | `list_disk.go:73,133` |
| 7 | git-worktree discovery NOT implemented | Sessions under a different worktree's project key are not surfaced | 0 `worktree` refs in source |
| 8 | macOS Keychain credential fallback NOT implemented | Only the resume-materialization temp `~/.claude` path; copies+redacts instead | `internal/session/resume.go` |
| 9 | Live-state returns are untyped | `GetServerInfo`/`GetContextUsage` hand back `json.RawMessage` to parse | `client.go:375-385` |
| 10 | Forward-compat drops data silently | Unknown message types dropped; unknown blocks → `RawBlock` | `internal/conversation/parse.go` |
| 11 | Unreleased | 0 commits, no tag, no README/parity-matrix/CI; `go.mod` floor `1.25.0` undecided (vs 1.23) | `go.mod:3` |

---

## 3. What you can build with it

| Area | Capability | Key API | Example |
|---|---|---|---|
| One-shot | Fire prompt, stream to result | `Query(ctx, prompt, opts…)` | `quick_start` |
| Interactive | Multi-turn stateful session | `NewClient → Connect → Query/Send → Close` | `streaming_mode` |
| Streaming | Incremental / partial output | `WithIncludePartialMessages`, `StreamEvent` | `include_partial_messages` |
| Config | Model, system prompt, turns, dirs, env, agents, plugins, thinking, sandbox | ~40 `With*` options | `system_prompt`, `agents`, `setting_sources`, `plugin_example` |
| Budget | Hard USD cap per run | `WithMaxBudgetUSD` | `max_budget_usd` |
| Tool gating | Allow/deny each tool call live | `WithCanUseTool` (Client only) | `tool_permission_callback` |
| Hooks | PreToolUse/PostToolUse/Stop/… with matchers; block or rewrite | `WithHooks` | `hooks` |
| In-proc MCP | Expose your Go funcs as Claude tools | `NewTool` + `CreateSdkMcpServer` | `mcp_calculator` |
| MCP runtime | Status / reconnect / toggle | `GetMCPStatus`, `ReconnectMCPServer`, `ToggleMCPServer` | — |
| Turn control | Interrupt, stop task, hot-swap model/mode, rewind files | `Interrupt`, `StopTask`, `SetModel`, `SetPermissionMode`, `RewindFiles` | — |
| Persistence | Custom session storage + transcript mirroring | `WithSessionStore` (+ Listable/Summarizable/Deletable/SubkeyListable) | — |
| Continuity | Resume / continue / fork | `WithResume` / `WithContinueConversation` / `WithForkSession` | — |
| History | Browse recorded sessions | `ListSessions` / `GetSessionInfo` / `GetSessionMessages` | `list_sessions` |
| Diagnostics | CLI stderr stream | `WithStderr` callback | `stderr_callback` |

---

*All citations point at files under `/Users/chai/Projects/claude-agent-sdk-go`. `file:line` references are accurate as of this report's date and may shift with edits.*
