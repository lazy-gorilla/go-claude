package session

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
)

// storeListLoadConcurrency bounds concurrent store.Load calls during gap-fill
// so large listings don't exhaust adapter connection pools.
const storeListLoadConcurrency = 16

// sortByLastModifiedDesc stable-sorts infos by LastModified descending.
func sortByLastModifiedDesc(infos []SDKSessionInfo) {
	sort.SliceStable(infos, func(i, j int) bool {
		return infos[i].LastModified > infos[j].LastModified
	})
}

// loadStoreEntriesAsJSONL loads a session's entries and serializes them to a
// JSONL string, returning "" when the session has no entries.
func loadStoreEntriesAsJSONL(ctx context.Context, store Store, sessionID, directory string) (string, error) {
	key := Key{ProjectKey: ProjectKeyForDirectory(directory), SessionID: sessionID}

	entries, err := store.Load(ctx, key)
	if err != nil {
		return "", err
	}

	if len(entries) == 0 {
		return "", nil
	}

	return entriesToJSONL(entries), nil
}

// deriveInfosViaLoad derives SDKSessionInfo for each listing entry via bounded
// concurrent store.Load + lite-parse. Adapter errors degrade that row to an
// empty summary; sidechain and no-summary sessions are dropped.
func deriveInfosViaLoad(ctx context.Context, store Store, listing []StoreListEntry, directory, projectPath string) []SDKSessionInfo {
	type outcome struct {
		jsonl string
		err   error
	}

	settled := make([]outcome, len(listing))
	sem := make(chan struct{}, storeListLoadConcurrency)

	var wg sync.WaitGroup

	for i, e := range listing {
		wg.Add(1)

		go func(i int, sid string) {
			defer wg.Done()

			sem <- struct{}{}
			defer func() { <-sem }()

			jsonl, err := loadStoreEntriesAsJSONL(ctx, store, sid, directory)
			settled[i] = outcome{jsonl: jsonl, err: err}
		}(i, e.SessionID)
	}

	wg.Wait()

	results := []SDKSessionInfo{}

	for i, entry := range listing {
		o := settled[i]
		if o.err != nil {
			results = append(results, SDKSessionInfo{SessionID: entry.SessionID, Summary: "", LastModified: entry.Mtime})

			continue
		}

		if o.jsonl == "" {
			continue
		}

		parsed := parseSessionInfoFromLite(entry.SessionID, jsonlToLite(o.jsonl, entry.Mtime), projectPath)
		if parsed == nil {
			continue
		}

		parsed.LastModified = entry.Mtime
		results = append(results, *parsed)
	}

	return results
}

// slot is a unified listing position routed through the summary fast-path or
// the per-session gap-fill load.
type slot struct {
	mtime     int64
	sessionID string
	info      *SDKSessionInfo
}

// ListSessionsFromStore lists sessions from a Store, sorted by
// LastModified descending. It uses the summary fast-path when the store is a
// SummarizableStore, gap-filling missing/stale sidecars via bounded
// concurrent Load; otherwise it falls back to one Load per session.
//
// It returns an error if the store implements neither SummarizableStore nor
// ListableStore. limit nil/<=0 means unbounded; offset<=0 means no skip.
func ListSessionsFromStore(ctx context.Context, store Store, directory string, limit *int, offset int) ([]SDKSessionInfo, error) {
	projectPath := canonicalizePath(orDot(directory))
	projectKey := sanitizePath(projectPath)
	lister, hasList := store.(ListableStore)

	if summarizer, ok := store.(SummarizableStore); ok {
		return listViaSummaries(ctx, store, summarizer, lister, hasList, directory, projectKey, projectPath, limit, offset)
	}

	if !hasList {
		return nil, &Error{Msg: "session_store implements neither " +
			"list_session_summaries() nor list_sessions() -- cannot list sessions"}
	}

	listing, err := lister.ListSessions(ctx, projectKey)
	if err != nil {
		return nil, &Error{Msg: "Store.list_sessions() failed", Err: err}
	}

	results := deriveInfosViaLoad(ctx, store, listing, directory, projectPath)

	return applySortLimitOffset(results, limit, offset), nil
}

// listViaSummaries runs the summary fast-path with gap-fill, mirroring Python's
// list_sessions_from_store.
func listViaSummaries(ctx context.Context, store Store, summarizer SummarizableStore, lister ListableStore, hasList bool, directory, projectKey, projectPath string, limit *int, offset int) ([]SDKSessionInfo, error) {
	summaries, err := summarizer.ListSessionSummaries(ctx, projectKey)
	if err != nil {
		return nil, &Error{Msg: "Store.list_session_summaries() failed", Err: err}
	}

	var (
		listing     []StoreListEntry
		knownMtimes = map[string]int64{}
	)

	if hasList {
		listing, err = lister.ListSessions(ctx, projectKey)
		if err != nil {
			return nil, &Error{Msg: "Store.list_sessions() failed", Err: err}
		}

		for _, e := range listing {
			knownMtimes[e.SessionID] = e.Mtime
		}
	}

	slots, freshIDs := summarySlots(summaries, knownMtimes, hasList, projectPath)
	if hasList {
		for _, e := range listing {
			if !freshIDs[e.SessionID] {
				slots = append(slots, slot{mtime: e.Mtime, sessionID: e.SessionID, info: nil})
			}
		}
	}

	page := paginateSlots(slots, limit, offset)
	gapFillSlots(ctx, store, page, directory, projectPath)

	out := []SDKSessionInfo{}

	for _, sl := range page {
		if sl.info != nil {
			out = append(out, *sl.info)
		}
	}

	return out, nil
}

// summarySlots builds the up-front slots from fresh summaries and the set of
// session ids a summary already covered (fresh or dropped).
func summarySlots(summaries []SummaryEntry, knownMtimes map[string]int64, hasList bool, projectPath string) ([]slot, map[string]bool) {
	slots := []slot{}
	freshIDs := map[string]bool{}

	for _, s := range summaries {
		if hasList {
			known, ok := knownMtimes[s.SessionID]
			if !ok || s.Mtime < known {
				continue
			}
		}

		info := summaryEntryToSDKInfo(s, projectPath)
		freshIDs[s.SessionID] = true

		if info != nil {
			slots = append(slots, slot{mtime: s.Mtime, sessionID: s.SessionID, info: info})
		}
	}

	return slots, freshIDs
}

// paginateSlots sorts slots by mtime descending and applies offset/limit,
// mirroring Python's pre-gap-fill pagination.
func paginateSlots(slots []slot, limit *int, offset int) []slot {
	sort.SliceStable(slots, func(i, j int) bool { return slots[i].mtime > slots[j].mtime })

	if offset > 0 {
		if offset >= len(slots) {
			return []slot{}
		}

		slots = slots[offset:]
	}

	if limit != nil && *limit > 0 && *limit < len(slots) {
		slots = slots[:*limit]
	}

	return slots
}

// gapFillSlots loads source entries for placeholder slots and sets their info.
func gapFillSlots(ctx context.Context, store Store, page []slot, directory, projectPath string) {
	toFill := []StoreListEntry{}

	for _, sl := range page {
		if sl.info == nil {
			toFill = append(toFill, StoreListEntry{SessionID: sl.sessionID, Mtime: sl.mtime})
		}
	}

	if len(toFill) == 0 {
		return
	}

	filled := deriveInfosViaLoad(ctx, store, toFill, directory, projectPath)

	bySID := map[string]*SDKSessionInfo{}
	for i := range filled {
		bySID[filled[i].SessionID] = &filled[i]
	}

	for i := range page {
		if page[i].info == nil {
			page[i].info = bySID[page[i].sessionID]
		}
	}
}

// GetSessionInfoFromStore reads metadata for a single session from a store,
// returning nil if not found, the id is not a valid UUID, the session is a
// sidechain, or it has no extractable summary.
func GetSessionInfoFromStore(ctx context.Context, store Store, sessionID, directory string) (*SDKSessionInfo, error) {
	if validateUUID(sessionID) == "" {
		return nil, nil
	}

	jsonl, err := loadStoreEntriesAsJSONL(ctx, store, sessionID, directory)
	if err != nil {
		return nil, &Error{Msg: "Store.load() failed", Err: err}
	}

	if jsonl == "" {
		return nil, nil
	}

	lite := jsonlToLite(jsonl, mtimeFromJSONLTail(jsonl))
	projectPath := canonicalizePath(orDot(directory))

	return parseSessionInfoFromLite(sessionID, lite, projectPath), nil
}

// GetSessionMessagesFromStore reads a session's conversation messages from a
// store. It returns an empty slice for an invalid id or a missing session.
func GetSessionMessagesFromStore(ctx context.Context, store Store, sessionID, directory string, limit *int, offset int) ([]Message, error) {
	if validateUUID(sessionID) == "" {
		return []Message{}, nil
	}

	key := Key{ProjectKey: ProjectKeyForDirectory(directory), SessionID: sessionID}

	entries, err := store.Load(ctx, key)
	if err != nil {
		return nil, &Error{Msg: "Store.load() failed", Err: err}
	}

	if len(entries) == 0 {
		return []Message{}, nil
	}

	return entriesToSessionMessages(filterTranscriptEntries(entries), limit, offset), nil
}

// ListSubagentsFromStore lists subagent IDs for a session from a store. It
// returns an error if the store is not a SubkeyListableStore.
func ListSubagentsFromStore(ctx context.Context, store Store, sessionID, directory string) ([]string, error) {
	if validateUUID(sessionID) == "" {
		return []string{}, nil
	}

	lister, ok := store.(SubkeyListableStore)
	if !ok {
		return nil, &Error{Msg: "session_store does not implement list_subkeys() -- cannot list subagents"}
	}

	subkeys, err := lister.ListSubkeys(ctx, ListSubkeysKey{
		ProjectKey: ProjectKeyForDirectory(directory),
		SessionID:  sessionID,
	})
	if err != nil {
		return nil, &Error{Msg: "Store.list_subkeys() failed", Err: err}
	}

	seen := map[string]bool{}
	ids := []string{}

	for _, subpath := range subkeys {
		if !strings.HasPrefix(subpath, "subagents/") {
			continue
		}

		last := subpath
		if i := strings.LastIndexByte(subpath, '/'); i >= 0 {
			last = subpath[i+1:]
		}

		if id, ok := strings.CutPrefix(last, "agent-"); ok && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// GetSubagentMessagesFromStore reads a subagent's conversation messages from a
// store. Subagents may live at subagents/agent-<id> or nested under
// subagents/workflows/<runId>/agent-<id>. agent_metadata entries are dropped.
func GetSubagentMessagesFromStore(ctx context.Context, store Store, sessionID, agentID, directory string, limit *int, offset int) ([]Message, error) {
	if validateUUID(sessionID) == "" || agentID == "" {
		return []Message{}, nil
	}

	projectKey := ProjectKeyForDirectory(directory)
	subpath := "subagents/agent-" + agentID

	if lister, ok := store.(SubkeyListableStore); ok {
		subkeys, err := lister.ListSubkeys(ctx, ListSubkeysKey{ProjectKey: projectKey, SessionID: sessionID})
		if err != nil {
			return nil, &Error{Msg: "Store.list_subkeys() failed", Err: err}
		}

		match := matchSubagentSubkey(subkeys, agentID)
		if match == "" {
			return []Message{}, nil
		}

		subpath = match
	}

	sub := subpath
	key := Key{ProjectKey: projectKey, SessionID: sessionID, Subpath: &sub}

	entries, err := store.Load(ctx, key)
	if err != nil {
		return nil, &Error{Msg: "Store.load() failed", Err: err}
	}

	transcript := dropAgentMetadata(entries)
	if len(transcript) == 0 {
		return []Message{}, nil
	}

	return entriesToSubagentMessages(filterTranscriptEntries(transcript), limit, offset), nil
}

// matchSubagentSubkey finds the subkey under subagents/ whose last component is
// agent-<agentID>, or "" if none.
func matchSubagentSubkey(subkeys []string, agentID string) string {
	target := "agent-" + agentID

	for _, sk := range subkeys {
		if !strings.HasPrefix(sk, "subagents/") {
			continue
		}

		last := sk
		if i := strings.LastIndexByte(sk, '/'); i >= 0 {
			last = sk[i+1:]
		}

		if last == target {
			return sk
		}
	}

	return ""
}

// dropAgentMetadata removes synthetic agent_metadata entries.
func dropAgentMetadata(entries []StoreEntry) []StoreEntry {
	out := []StoreEntry{}

	for _, raw := range entries {
		var e map[string]any
		if err := json.Unmarshal(raw, &e); err == nil && e["type"] == "agent_metadata" {
			continue
		}

		out = append(out, raw)
	}

	return out
}

func orDot(directory string) string {
	if directory == "" {
		return "."
	}

	return directory
}
