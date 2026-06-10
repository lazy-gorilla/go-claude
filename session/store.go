// Package session owns the Store port and the full session
// persistence/lifecycle surface: the store capability interfaces, the
// in-memory reference adapter, incremental summary folding, byte-exact project
// key derivation, store-backed listing/reading, resume materialization,
// import, mutations, and the transcript-mirror batcher. It depends only on the
// errs and conversation vocabulary.
package session

import (
	"context"
	"encoding/json"
)

// Key identifies a session transcript or subagent transcript in a
// store. Main transcripts have no Subpath; subagent transcripts carry a
// Subpath like "subagents/agent-{id}" mirroring the on-disk layout. An empty
// Subpath is invalid — use nil for the main transcript.
type Key struct {
	// ProjectKey is the caller-defined scope. Default: sanitized cwd via
	// ProjectKeyForDirectory. Multi-tenant deployments set it to a tenant ID
	// or project name.
	ProjectKey string
	SessionID  string
	// Subpath is nil for the main transcript and set for subagent files. It is
	// opaque to the adapter — used only as a storage-key suffix.
	Subpath *string
}

// ListSubkeysKey is the key argument to SubkeyListableStore.ListSubkeys.
// It has no Subpath.
type ListSubkeysKey struct {
	ProjectKey string
	SessionID  string
}

// StoreEntry is one JSONL transcript line as observed by a Store
// adapter. The concrete shape is the CLI's on-disk transcript format (a large
// internal discriminated union), so this is a permissive pass-through blob:
// the raw JSON object is preserved and round-tripping is the only invariant.
type StoreEntry = json.RawMessage

// StoreListEntry is one entry returned by ListableStore.ListSessions.
type StoreListEntry struct {
	SessionID string `json:"session_id"`
	// Mtime is the last-modified time in Unix epoch milliseconds. Adapters
	// without native modification time must maintain their own index.
	Mtime int64 `json:"mtime"`
}

// SummaryEntry is an incrementally-maintained session summary. Stores
// obtain it from FoldSessionSummary inside Append and persist it verbatim,
// returning the full set from SummarizableStore.ListSessionSummaries. Data is
// opaque SDK-owned state — stores MUST NOT interpret it.
type SummaryEntry struct {
	SessionID string `json:"session_id"`
	// Mtime is the storage write time of the sidecar, in Unix epoch ms. It
	// must share a clock source with ListSessions's mtime. FoldSessionSummary
	// preserves whatever Mtime the caller passes via prev and does not set it;
	// stamp it after persisting.
	Mtime int64 `json:"mtime"`
	// Data is opaque SDK-owned summary state. Persist verbatim; do not
	// interpret.
	Data map[string]any `json:"data"`
}

// StoreFlushMode controls when transcript-mirror entries are flushed to
// a Store. "" is treated as FlushBatched.
type StoreFlushMode = string

const (
	// FlushBatched buffers entries and flushes once per turn (on the result
	// message) or when the pending buffer exceeds 500 entries / 1 MiB.
	FlushBatched StoreFlushMode = "batched"
	// FlushEager triggers a background flush after every transcript_mirror
	// frame so Append sees entries in near real time.
	FlushEager StoreFlushMode = "eager"
)

// Store is the base adapter for mirroring session transcripts to
// external storage. Only Append and Load are required; the remaining
// capabilities are separate optional interfaces (ListableStore,
// SummarizableStore, DeletableStore, SubkeyListableStore) that call sites
// probe for at runtime via type assertion before invoking.
type Store interface {
	// Append mirrors a batch of transcript entries, called after the local
	// write succeeds. Entries carrying a stable "uuid" should be treated as
	// idempotency keys by the adapter.
	Append(ctx context.Context, key Key, entries []StoreEntry) error
	// Load returns a full session for resume, or nil for a key never written.
	Load(ctx context.Context, key Key) ([]StoreEntry, error)
}

// ListableStore is the optional Store capability that enumerates
// sessions for a project_key with their modification times.
type ListableStore interface {
	ListSessions(ctx context.Context, projectKey string) ([]StoreListEntry, error)
}

// SummarizableStore is the optional Store capability that returns the
// incrementally-maintained summaries for all sessions in one call.
type SummarizableStore interface {
	ListSessionSummaries(ctx context.Context, projectKey string) ([]SummaryEntry, error)
}

// DeletableStore is the optional Store capability that deletes a
// session. Deleting a main-transcript key (no subpath) cascades to all subkeys
// under that session.
type DeletableStore interface {
	Delete(ctx context.Context, key Key) error
}

// SubkeyListableStore is the optional Store capability that lists all
// subpath keys under a session (e.g. subagent transcripts).
type SubkeyListableStore interface {
	ListSubkeys(ctx context.Context, key ListSubkeysKey) ([]string, error)
}

// SDKSessionInfo is session metadata returned by the listing functions. It
// contains only data extractable from stat + head/tail reads — no full JSONL
// parse. Pointer fields distinguish absent from zero.
type SDKSessionInfo struct {
	SessionID    string  `json:"session_id"`
	Summary      string  `json:"summary"`
	LastModified int64   `json:"last_modified"`
	FileSize     *int64  `json:"file_size"`
	CustomTitle  *string `json:"custom_title"`
	FirstPrompt  *string `json:"first_prompt"`
	GitBranch    *string `json:"git_branch"`
	Cwd          *string `json:"cwd"`
	Tag          *string `json:"tag"`
	CreatedAt    *int64  `json:"created_at"`
}

// Message is a user or assistant message from a session transcript,
// returned by the message-reading functions. Message is the raw Anthropic API
// message object. ParentToolUseID is always nil for top-level messages.
type Message struct {
	Type            string          `json:"type"`
	UUID            string          `json:"uuid"`
	SessionID       string          `json:"session_id"`
	Message         json.RawMessage `json:"message"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
}

// ForkSessionResult is the result of a fork operation.
type ForkSessionResult struct {
	// SessionID is the UUID of the new forked session.
	SessionID string `json:"session_id"`
}

// keyToString renders a Key into the composite "project/session[/sub]"
// string the in-memory store keys on.
func keyToString(key Key) string {
	s := key.ProjectKey + "/" + key.SessionID
	if key.Subpath != nil && *key.Subpath != "" {
		s += "/" + *key.Subpath
	}

	return s
}

// MirrorErrorCallback is invoked when a transcript-mirror batch is dropped
// after retries. key is nil when the frame's file path could not be mapped to
// a Key.
type MirrorErrorCallback func(ctx context.Context, key *Key, message string)
