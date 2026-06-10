package session

import (
	"context"
	"strings"
	"sync"
	"time"
)

// InMemorySessionStore is the reference Store for testing and
// development. It stores entries in a map keyed by a composite
// "project/session[/subpath]" string and maintains the per-session summary
// sidecar incrementally inside Append. Not suitable for production — data is
// lost when the process exits. It implements every optional capability
// interface (ListableStore, SummarizableStore, DeletableStore,
// SubkeyListableStore). All methods are safe for concurrent use.
type InMemorySessionStore struct {
	mu        sync.Mutex
	store     map[string][]StoreEntry
	mtimes    map[string]int64
	summaries map[[2]string]SummaryEntry
	lastMtime int64
}

// NewInMemorySessionStore returns an empty InMemorySessionStore.
func NewInMemorySessionStore() *InMemorySessionStore {
	return &InMemorySessionStore{
		store:     map[string][]StoreEntry{},
		mtimes:    map[string]int64{},
		summaries: map[[2]string]SummaryEntry{},
	}
}

// nextMtime returns this adapter's storage write time in Unix epoch ms,
// guaranteed strictly monotonically increasing across calls so back-to-back
// appends always produce distinct mtimes. The caller must hold s.mu.
func (s *InMemorySessionStore) nextMtime() int64 {
	nowMs := time.Now().UnixMilli()
	if nowMs <= s.lastMtime {
		nowMs = s.lastMtime + 1
	}

	s.lastMtime = nowMs

	return nowMs
}

// Append mirrors a batch of entries and folds them into the session's summary
// sidecar. Subagent subpaths do not contribute to the main session's summary.
func (s *InMemorySessionStore) Append(_ context.Context, key Key, entries []StoreEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	k := keyToString(key)
	s.store[k] = append(s.store[k], entries...)
	nowMs := s.nextMtime()

	if key.Subpath == nil {
		sk := [2]string{key.ProjectKey, key.SessionID}

		var prev *SummaryEntry
		if existing, ok := s.summaries[sk]; ok {
			prev = &existing
		}

		folded := FoldSessionSummary(prev, key, entries)
		folded.Mtime = nowMs
		s.summaries[sk] = folded
	}

	s.mtimes[k] = nowMs

	return nil
}

// Load returns a copy of all entries for key, or nil if never written.
func (s *InMemorySessionStore) Load(_ context.Context, key Key) ([]StoreEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, ok := s.store[keyToString(key)]
	if !ok {
		return nil, nil
	}

	out := make([]StoreEntry, len(entries))
	copy(out, entries)

	return out, nil
}

// ListSessions returns the main-transcript sessions under projectKey.
func (s *InMemorySessionStore) ListSessions(_ context.Context, projectKey string) ([]StoreListEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	results := []StoreListEntry{}

	prefix := projectKey + "/"
	for k := range s.store {
		if !strings.HasPrefix(k, prefix) {
			continue
		}

		rest := k[len(prefix):]
		if !strings.Contains(rest, "/") {
			results = append(results, StoreListEntry{
				SessionID: rest,
				Mtime:     s.mtimes[k],
			})
		}
	}

	return results, nil
}

// ListSessionSummaries returns the maintained summaries scoped to projectKey.
func (s *InMemorySessionStore) ListSessionSummaries(_ context.Context, projectKey string) ([]SummaryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	results := []SummaryEntry{}

	for sk, summary := range s.summaries {
		if sk[0] == projectKey {
			results = append(results, summary)
		}
	}

	return results, nil
}

// Delete removes a session. Deleting a main transcript (no subpath) cascades
// to its subkeys; a targeted delete with an explicit subpath removes only that
// entry.
func (s *InMemorySessionStore) Delete(_ context.Context, key Key) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	k := keyToString(key)
	delete(s.store, k)
	delete(s.mtimes, k)

	if key.Subpath == nil {
		delete(s.summaries, [2]string{key.ProjectKey, key.SessionID})

		prefix := key.ProjectKey + "/" + key.SessionID + "/"
		for sk := range s.store {
			if strings.HasPrefix(sk, prefix) {
				delete(s.store, sk)
				delete(s.mtimes, sk)
			}
		}
	}

	return nil
}

// ListSubkeys returns all subpath keys under a session.
func (s *InMemorySessionStore) ListSubkeys(_ context.Context, key ListSubkeysKey) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prefix := key.ProjectKey + "/" + key.SessionID + "/"

	out := []string{}

	for k := range s.store {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k[len(prefix):])
		}
	}

	return out, nil
}

// GetEntries is a test helper returning all entries for a key (empty if
// absent).
func (s *InMemorySessionStore) GetEntries(key Key) []StoreEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := s.store[keyToString(key)]
	out := make([]StoreEntry, len(entries))
	copy(out, entries)

	return out
}

// Size is a test helper returning the number of stored main transcripts.
func (s *InMemorySessionStore) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0

	for k := range s.store {
		first := strings.IndexByte(k, '/')
		if first != -1 && !strings.Contains(k[first+1:], "/") {
			count++
		}
	}

	return count
}

// Clear is a test helper that drops all stored data.
func (s *InMemorySessionStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.store = map[string][]StoreEntry{}
	s.mtimes = map[string]int64{}
	s.summaries = map[[2]string]SummaryEntry{}
	s.lastMtime = 0
}
