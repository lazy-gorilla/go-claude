// Package sessionstoretest provides a shared conformance suite for
// SessionStore adapters. Call RunSessionStoreConformance from a *testing.T to
// assert the behavioral contracts every adapter must satisfy. It is the Go port
// of the Python SDK's run_session_store_conformance.
package sessionstoretest

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// Optional capability names accepted in the skipOptional argument. They mirror
// the Python optional methods on SessionStore.
const (
	OptListSessions         = "list_sessions"
	OptListSessionSummaries = "list_session_summaries"
	OptDelete               = "delete"
	OptListSubkeys          = "list_subkeys"
)

// optionalMethods is the set of valid skipOptional names.
var optionalMethods = map[string]bool{
	OptListSessions:         true,
	OptListSessionSummaries: true,
	OptDelete:               true,
	OptListSubkeys:          true,
}

// testKey is the base SessionKey used across contracts (project "proj",
// session "sess").
var testKey = claude.SessionKey{ProjectKey: "proj", SessionID: "sess"}

// RunSessionStoreConformance asserts the SessionStore behavioral contracts
// against the store produced by factory. factory is invoked once per contract
// to provide isolation. Contracts for optional capabilities (ListableStore,
// SummarizableStore, DeletableStore, SubkeyListableStore) are skipped when the
// store does not implement the interface, or when the corresponding name is
// passed in skipOptional. An unknown skipOptional name fails the test.
func RunSessionStoreConformance(t *testing.T, factory func() claude.SessionStore, skipOptional ...string) {
	t.Helper()

	skip := buildSkipSet(t, skipOptional)

	probe := factory()
	caps := detectCaps(probe, skip)

	runRequiredContracts(t, factory, caps)
	runListSessionsContracts(t, factory, caps)
	runSummariesContracts(t, factory, caps)
	runDeleteContracts(t, factory, caps)
	runSubkeysContracts(t, factory, caps)
}

// capabilities records which optional interfaces the store under test supports.
type capabilities struct {
	listSessions bool
	summaries    bool
	delete       bool
	subkeys      bool
}

// buildSkipSet validates the skipOptional names and returns them as a set.
func buildSkipSet(t *testing.T, skipOptional []string) map[string]bool {
	t.Helper()

	skip := map[string]bool{}

	for _, name := range skipOptional {
		if !optionalMethods[name] {
			t.Fatalf("unknown optional method in skipOptional: %q", name)
		}

		skip[name] = true
	}

	return skip
}

// detectCaps probes the store for each optional capability, honoring skip.
func detectCaps(store claude.SessionStore, skip map[string]bool) capabilities {
	var caps capabilities

	if !skip[OptListSessions] {
		_, caps.listSessions = store.(claude.ListableStore)
	}

	if !skip[OptListSessionSummaries] {
		_, caps.summaries = store.(claude.SummarizableStore)
	}

	if !skip[OptDelete] {
		_, caps.delete = store.(claude.DeletableStore)
	}

	if !skip[OptListSubkeys] {
		_, caps.subkeys = store.(claude.SubkeyListableStore)
	}

	return caps
}

// runRequiredContracts asserts contracts 1–6 (append + load), which every
// adapter must satisfy.
func runRequiredContracts(t *testing.T, factory func() claude.SessionStore, caps capabilities) {
	t.Helper()

	// 1. append then load returns the same entries in the same order.
	t.Run("append_then_load_same_order", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, testKey, entries(`{"uuid":"b","n":1}`, `{"uuid":"a","n":2}`))
		assertLoaded(t, store, testKey, `{"uuid":"b","n":1}`, `{"uuid":"a","n":2}`)
	})

	// 2. load of an unknown key (and unknown subpath) returns nil.
	t.Run("load_unknown_key_nil", func(t *testing.T) {
		store := factory()
		assertNil(t, mustLoad(t, store, claude.SessionKey{ProjectKey: "proj", SessionID: "nope"}))
		mustAppend(t, store, testKey, entries(`{"uuid":"x","n":1}`))
		assertNil(t, mustLoad(t, store, subkeyOf(testKey, "nope")))
	})

	// 3. multiple append calls preserve call order.
	t.Run("multiple_append_preserve_order", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, testKey, entries(`{"uuid":"z","n":1}`))
		mustAppend(t, store, testKey, entries(`{"uuid":"a","n":2}`, `{"uuid":"m","n":3}`))
		mustAppend(t, store, testKey, entries(`{"uuid":"b","n":4}`))
		assertLoaded(t, store, testKey,
			`{"uuid":"z","n":1}`, `{"uuid":"a","n":2}`, `{"uuid":"m","n":3}`, `{"uuid":"b","n":4}`)
	})

	// 4. append([]) is a no-op.
	t.Run("append_empty_noop", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, testKey, entries(`{"uuid":"a","n":1}`))
		mustAppend(t, store, testKey, nil)
		assertLoaded(t, store, testKey, `{"uuid":"a","n":1}`)
	})

	// 5. subpath keys are stored independently of the main transcript.
	t.Run("subpath_independent", func(t *testing.T) {
		store := factory()
		sub := subkeyOf(testKey, "subagents/agent-1")
		mustAppend(t, store, testKey, entries(`{"uuid":"m","n":1}`))
		mustAppend(t, store, sub, entries(`{"uuid":"s","n":1}`))
		assertLoaded(t, store, testKey, `{"uuid":"m","n":1}`)
		assertLoaded(t, store, sub, `{"uuid":"s","n":1}`)
	})

	// 6. project_key isolation.
	t.Run("project_key_isolation", func(t *testing.T) {
		store := factory()
		keyA := claude.SessionKey{ProjectKey: "A", SessionID: "s1"}
		keyB := claude.SessionKey{ProjectKey: "B", SessionID: "s1"}

		mustAppend(t, store, keyA, entries(`{"from":"A"}`))
		mustAppend(t, store, keyB, entries(`{"from":"B"}`))
		assertLoaded(t, store, keyA, `{"from":"A"}`)
		assertLoaded(t, store, keyB, `{"from":"B"}`)

		if caps.listSessions {
			lister := store.(claude.ListableStore)
			assertCount(t, mustListSessions(t, lister, "A"), 1)
			assertCount(t, mustListSessions(t, lister, "B"), 1)
		}
	})
}

// runListSessionsContracts asserts contracts 7–8 for ListableStore.
func runListSessionsContracts(t *testing.T, factory func() claude.SessionStore, caps capabilities) {
	t.Helper()

	if !caps.listSessions {
		return
	}

	// 7. list_sessions returns session_ids for the project, epoch-ms mtimes.
	t.Run("list_sessions_returns_ids", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, claude.SessionKey{ProjectKey: "proj", SessionID: "a"}, entries(`{"n":1}`))
		mustAppend(t, store, claude.SessionKey{ProjectKey: "proj", SessionID: "b"}, entries(`{"n":1}`))
		mustAppend(t, store, claude.SessionKey{ProjectKey: "other", SessionID: "c"}, entries(`{"n":1}`))

		lister := store.(claude.ListableStore)
		sessions := mustListSessions(t, lister, "proj")

		ids := sessionIDs(sessions)
		sort.Strings(ids)

		if !reflect.DeepEqual(ids, []string{"a", "b"}) {
			t.Fatalf("list_sessions ids = %v, want [a b]", ids)
		}

		for _, s := range sessions {
			// mtime must be epoch-ms; >1e12 rules out epoch-seconds.
			if !(float64(s.Mtime) > 1e12) {
				t.Fatalf("mtime %d is not epoch-ms (>1e12)", s.Mtime)
			}
		}

		assertCount(t, mustListSessions(t, lister, "never-appended-project"), 0)
	})

	// 8. list_sessions excludes subagent subpaths.
	t.Run("list_sessions_excludes_subagents", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, claude.SessionKey{ProjectKey: "proj", SessionID: "main"}, entries(`{"n":1}`))
		mustAppend(t, store, subkeyOf(claude.SessionKey{ProjectKey: "proj", SessionID: "main"}, "subagents/agent-1"), entries(`{"n":1}`))

		lister := store.(claude.ListableStore)
		ids := sessionIDs(mustListSessions(t, lister, "proj"))

		if !reflect.DeepEqual(ids, []string{"main"}) {
			t.Fatalf("list_sessions ids = %v, want [main]", ids)
		}
	})
}

// runSummariesContracts asserts contract 14 for SummarizableStore.
func runSummariesContracts(t *testing.T, factory func() claude.SessionStore, caps capabilities) {
	t.Helper()

	if !caps.summaries {
		return
	}

	t.Run("list_session_summaries_round_trips", func(t *testing.T) {
		store := factory()
		key := claude.SessionKey{ProjectKey: "proj", SessionID: "summ-sess"}
		mustAppend(t, store, key, entries(
			`{"timestamp":"2024-01-01T00:00:00.000Z","customTitle":"first"}`,
			`{"timestamp":"2024-01-01T00:00:01.000Z"}`,
		))
		mustAppend(t, store, key, entries(`{"timestamp":"2024-01-01T00:00:02.000Z","customTitle":"second"}`))
		mustAppend(t, store, claude.SessionKey{ProjectKey: "other", SessionID: "elsewhere"},
			entries(`{"timestamp":"2024-01-01T00:00:00.000Z"}`))

		summarizer := store.(claude.SummarizableStore)
		summary := summaryByID(t, summarizer, "proj", "summ-sess")

		if float64(summary.Mtime) <= 1e12 {
			t.Fatalf("summary mtime %d is not epoch-ms (>1e12)", summary.Mtime)
		}

		assertSummaryClockAligned(t, store, caps, summary)

		if summary.Data == nil {
			t.Fatal("summary data must be a non-nil map")
		}

		refolded := claude.FoldSessionSummary(&summary, key, entries(`{"timestamp":"2024-01-01T00:00:03.000Z"}`))
		if refolded.SessionID != "summ-sess" {
			t.Fatalf("refolded session_id = %q, want summ-sess", refolded.SessionID)
		}

		// The fold preserves prev mtime verbatim.
		if refolded.Mtime != summary.Mtime {
			t.Fatalf("refolded mtime = %d, want %d", refolded.Mtime, summary.Mtime)
		}

		assertSubagentDoesNotAffectSummary(t, store, summarizer, key, summary)
		assertCount(t, mustListSummaries(t, summarizer, "never-appended-project"), 0)

		if caps.delete {
			mustDelete(t, store.(claude.DeletableStore), key)
			assertCount(t, mustListSummaries(t, summarizer, "proj"), 0)
		}
	})
}

// runDeleteContracts asserts contracts 9–11 for DeletableStore.
func runDeleteContracts(t *testing.T, factory func() claude.SessionStore, caps capabilities) {
	t.Helper()

	if !caps.delete {
		return
	}

	// 9. delete main then load returns nil.
	t.Run("delete_main_then_load_nil", func(t *testing.T) {
		store := factory()
		mustDelete(t, store.(claude.DeletableStore), claude.SessionKey{ProjectKey: "proj", SessionID: "never-written"})
		mustAppend(t, store, testKey, entries(`{"n":1}`))
		mustDelete(t, store.(claude.DeletableStore), testKey)
		assertNil(t, mustLoad(t, store, testKey))
	})

	// 10. delete main cascades to subkeys but not siblings/other projects.
	t.Run("delete_main_cascades_subkeys", func(t *testing.T) {
		store := factory()
		sub1 := subkeyOf(testKey, "subagents/agent-1")
		sub2 := subkeyOf(testKey, "subagents/agent-2")
		other := claude.SessionKey{ProjectKey: "proj", SessionID: "sess2"}
		otherProj := claude.SessionKey{ProjectKey: "other-proj", SessionID: testKey.SessionID}

		for _, k := range []claude.SessionKey{testKey, sub1, sub2, other, otherProj} {
			mustAppend(t, store, k, entries(`{"n":1}`))
		}

		mustDelete(t, store.(claude.DeletableStore), testKey)

		assertNil(t, mustLoad(t, store, testKey))
		assertNil(t, mustLoad(t, store, sub1))
		assertNil(t, mustLoad(t, store, sub2))
		assertCount(t, mustLoad(t, store, other), 1)
		assertCount(t, mustLoad(t, store, otherProj), 1)

		if caps.subkeys {
			assertCount(t, mustListSubkeys(t, store.(claude.SubkeyListableStore), testKey), 0)
		}

		if caps.listSessions {
			ids := sessionIDs(mustListSessions(t, store.(claude.ListableStore), testKey.ProjectKey))
			if contains(ids, testKey.SessionID) {
				t.Fatalf("deleted session %q still listed in %v", testKey.SessionID, ids)
			}
		}
	})

	// 11. delete with a subpath removes only that subkey.
	t.Run("delete_subpath_only", func(t *testing.T) {
		store := factory()
		sub1 := subkeyOf(testKey, "subagents/agent-1")
		sub2 := subkeyOf(testKey, "subagents/agent-2")
		mustAppend(t, store, testKey, entries(`{"n":1}`))
		mustAppend(t, store, sub1, entries(`{"n":1}`))
		mustAppend(t, store, sub2, entries(`{"n":1}`))

		mustDelete(t, store.(claude.DeletableStore), sub1)

		assertNil(t, mustLoad(t, store, sub1))
		assertCount(t, mustLoad(t, store, sub2), 1)
		assertCount(t, mustLoad(t, store, testKey), 1)

		if caps.subkeys {
			subkeys := mustListSubkeys(t, store.(claude.SubkeyListableStore), testKey)
			if !reflect.DeepEqual(subkeys, []string{"subagents/agent-2"}) {
				t.Fatalf("list_subkeys = %v, want [subagents/agent-2]", subkeys)
			}
		}
	})
}

// runSubkeysContracts asserts contracts 12–13 for SubkeyListableStore.
func runSubkeysContracts(t *testing.T, factory func() claude.SessionStore, caps capabilities) {
	t.Helper()

	if !caps.subkeys {
		return
	}

	// 12. list_subkeys returns subpaths scoped to the session.
	t.Run("list_subkeys_returns_subpaths", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, testKey, entries(`{"n":1}`))
		mustAppend(t, store, subkeyOf(testKey, "subagents/agent-1"), entries(`{"n":1}`))
		mustAppend(t, store, subkeyOf(testKey, "subagents/agent-2"), entries(`{"n":1}`))
		mustAppend(t, store, subkeyOf(claude.SessionKey{ProjectKey: testKey.ProjectKey, SessionID: "other-sess"}, "subagents/agent-x"), entries(`{"n":1}`))

		subkeys := mustListSubkeys(t, store.(claude.SubkeyListableStore), testKey)
		sort.Strings(subkeys)

		if !reflect.DeepEqual(subkeys, []string{"subagents/agent-1", "subagents/agent-2"}) {
			t.Fatalf("list_subkeys = %v, want [subagents/agent-1 subagents/agent-2]", subkeys)
		}

		if contains(subkeys, "subagents/agent-x") {
			t.Fatal("list_subkeys leaked another session's subkey")
		}
	})

	// 13. list_subkeys excludes the main transcript.
	t.Run("list_subkeys_excludes_main", func(t *testing.T) {
		store := factory()
		mustAppend(t, store, testKey, entries(`{"n":1}`))
		assertCount(t, mustListSubkeys(t, store.(claude.SubkeyListableStore), testKey), 0)
		assertCount(t, mustListSubkeys(t, store.(claude.SubkeyListableStore),
			claude.SessionKey{ProjectKey: "proj", SessionID: "never-appended"}), 0)
	})
}

// assertSummaryClockAligned checks the sidecar mtime shares a clock with
// list_sessions's mtime (contract 14 clock-alignment guard).
func assertSummaryClockAligned(t *testing.T, store claude.SessionStore, caps capabilities, summary claude.SessionSummaryEntry) {
	t.Helper()

	if !caps.listSessions {
		return
	}

	for _, e := range mustListSessions(t, store.(claude.ListableStore), "proj") {
		if e.SessionID == summary.SessionID && summary.Mtime < e.Mtime {
			t.Fatalf("summary mtime %d < list_sessions mtime %d (clock skew)", summary.Mtime, e.Mtime)
		}
	}
}

// assertSubagentDoesNotAffectSummary checks a subagent append leaves the main
// session's summary data unchanged.
func assertSubagentDoesNotAffectSummary(t *testing.T, store claude.SessionStore, summarizer claude.SummarizableStore, key claude.SessionKey, before claude.SessionSummaryEntry) {
	t.Helper()

	mustAppend(t, store, subkeyOf(key, "subagents/agent-1"),
		entries(`{"timestamp":"2024-01-01T00:00:09.000Z","customTitle":"subagent"}`))

	after := summaryByID(t, summarizer, "proj", "summ-sess")
	if !reflect.DeepEqual(after.Data, before.Data) {
		t.Fatalf("subagent append mutated main summary data: %v != %v", after.Data, before.Data)
	}
}

// --- helpers ----------------------------------------------------------------

// entries builds a slice of SessionStoreEntry from raw JSON object literals.
func entries(raws ...string) []claude.SessionStoreEntry {
	if len(raws) == 0 {
		return nil
	}

	out := make([]claude.SessionStoreEntry, 0, len(raws))
	for _, r := range raws {
		out = append(out, claude.SessionStoreEntry(json.RawMessage(r)))
	}

	return out
}

// subkeyOf returns key with the given subpath set.
func subkeyOf(key claude.SessionKey, subpath string) claude.SessionKey {
	sp := subpath
	key.Subpath = &sp

	return key
}

func mustAppend(t *testing.T, store claude.SessionStore, key claude.SessionKey, e []claude.SessionStoreEntry) {
	t.Helper()

	if err := store.Append(context.Background(), key, e); err != nil {
		t.Fatalf("Append(%v) failed: %v", key, err)
	}
}

func mustLoad(t *testing.T, store claude.SessionStore, key claude.SessionKey) []claude.SessionStoreEntry {
	t.Helper()

	got, err := store.Load(context.Background(), key)
	if err != nil {
		t.Fatalf("Load(%v) failed: %v", key, err)
	}

	return got
}

func mustListSessions(t *testing.T, lister claude.ListableStore, projectKey string) []claude.SessionStoreListEntry {
	t.Helper()

	got, err := lister.ListSessions(context.Background(), projectKey)
	if err != nil {
		t.Fatalf("ListSessions(%q) failed: %v", projectKey, err)
	}

	return got
}

func mustListSummaries(t *testing.T, summarizer claude.SummarizableStore, projectKey string) []claude.SessionSummaryEntry {
	t.Helper()

	got, err := summarizer.ListSessionSummaries(context.Background(), projectKey)
	if err != nil {
		t.Fatalf("ListSessionSummaries(%q) failed: %v", projectKey, err)
	}

	return got
}

func mustListSubkeys(t *testing.T, lister claude.SubkeyListableStore, key claude.SessionKey) []string {
	t.Helper()

	got, err := lister.ListSubkeys(context.Background(), claude.SessionListSubkeysKey{
		ProjectKey: key.ProjectKey,
		SessionID:  key.SessionID,
	})
	if err != nil {
		t.Fatalf("ListSubkeys(%v) failed: %v", key, err)
	}

	return got
}

func mustDelete(t *testing.T, deletable claude.DeletableStore, key claude.SessionKey) {
	t.Helper()

	if err := deletable.Delete(context.Background(), key); err != nil {
		t.Fatalf("Delete(%v) failed: %v", key, err)
	}
}

// summaryByID lists summaries for a project and returns the one matching id,
// asserting it is the only session present.
func summaryByID(t *testing.T, summarizer claude.SummarizableStore, projectKey, id string) claude.SessionSummaryEntry {
	t.Helper()

	summaries := mustListSummaries(t, summarizer, projectKey)

	ids := map[string]claude.SessionSummaryEntry{}
	for _, s := range summaries {
		ids[s.SessionID] = s
	}

	if len(ids) != 1 {
		t.Fatalf("list_session_summaries(%q) returned %d sessions, want 1", projectKey, len(ids))
	}

	summary, ok := ids[id]
	if !ok {
		t.Fatalf("list_session_summaries(%q) missing %q", projectKey, id)
	}

	return summary
}

// assertLoaded asserts the loaded entries deep-equal the expected JSON objects.
// Deep-equal (not byte-equal) is the contract — JSONB backends may reorder keys.
func assertLoaded(t *testing.T, store claude.SessionStore, key claude.SessionKey, want ...string) {
	t.Helper()

	got := mustLoad(t, store, key)
	if len(got) != len(want) {
		t.Fatalf("Load(%v) returned %d entries, want %d", key, len(got), len(want))
	}

	for i := range want {
		if !jsonEqual(t, got[i], want[i]) {
			t.Fatalf("entry %d = %s, want %s", i, got[i], want[i])
		}
	}
}

// jsonEqual reports whether a (raw entry) and b (JSON literal) decode to equal
// values, ignoring key order.
func jsonEqual(t *testing.T, a claude.SessionStoreEntry, b string) bool {
	t.Helper()

	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		t.Fatalf("entry is not valid JSON: %s", a)
	}

	if err := json.Unmarshal([]byte(b), &vb); err != nil {
		t.Fatalf("expected literal is not valid JSON: %s", b)
	}

	return reflect.DeepEqual(va, vb)
}

func assertNil(t *testing.T, got []claude.SessionStoreEntry) {
	t.Helper()

	if got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}

func assertCount[T any](t *testing.T, got []T, want int) {
	t.Helper()

	if len(got) != want {
		t.Fatalf("expected %d items, got %d", want, len(got))
	}
}

func sessionIDs(sessions []claude.SessionStoreListEntry) []string {
	ids := make([]string, 0, len(sessions))
	for _, s := range sessions {
		ids = append(ids, s.SessionID)
	}

	return ids
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}

	return false
}
