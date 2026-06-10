package session

import "encoding/json"

// transcriptEntry is a parsed JSONL transcript entry, kept as a loose map so
// optional fields (parentUuid, isSidechain, teamName, isMeta, etc.) are
// accessible without a rigid schema.
type transcriptEntry map[string]any

// transcriptEntryTypes are the entry types kept by filterTranscriptEntries
// when building a conversation chain.
var transcriptEntryTypes = map[string]bool{
	"user":       true,
	"assistant":  true,
	"progress":   true,
	"system":     true,
	"attachment": true,
}

// filterTranscriptEntries keeps only transcript message types that carry a
// string uuid, mirroring the disk parser so chain-building never sees
// metadata-only entries.
func filterTranscriptEntries(entries []StoreEntry) []transcriptEntry {
	result := []transcriptEntry{}

	for _, raw := range entries {
		var e transcriptEntry
		if err := json.Unmarshal(raw, &e); err != nil || e == nil {
			continue
		}

		t, _ := e["type"].(string)

		uuid, _ := e["uuid"].(string)
		if transcriptEntryTypes[t] && uuid != "" {
			result = append(result, e)
		}
	}

	return result
}

func entryString(e transcriptEntry, key string) string {
	s, _ := e[key].(string)

	return s
}

// buildConversationChain finds the main-chain leaf and walks parentUuid back to
// the root, returning entries in chronological order (root -> leaf).
// logicalParentUuid (compact-boundary backpointers) is intentionally not
// followed, matching VS Code IDE behavior.
func buildConversationChain(entries []transcriptEntry) []transcriptEntry {
	if len(entries) == 0 {
		return nil
	}

	byUUID := make(map[string]transcriptEntry, len(entries))
	entryIndex := make(map[string]int, len(entries))

	for i, e := range entries {
		uid := entryString(e, "uuid")
		byUUID[uid] = e
		entryIndex[uid] = i
	}

	parentUUIDs := map[string]bool{}

	for _, e := range entries {
		if p := entryString(e, "parentUuid"); p != "" {
			parentUUIDs[p] = true
		}
	}

	leaves := collectLeaves(entries, byUUID, parentUUIDs)
	if len(leaves) == 0 {
		return nil
	}

	mainLeaves := mainChainLeaves(leaves)

	var leaf transcriptEntry
	if len(mainLeaves) > 0 {
		leaf = pickBest(mainLeaves, entryIndex)
	} else {
		leaf = pickBest(leaves, entryIndex)
	}

	return walkToRoot(leaf, byUUID)
}

// collectLeaves walks back from each terminal (an entry no other entry points
// at) to the nearest user/assistant entry.
func collectLeaves(entries []transcriptEntry, byUUID map[string]transcriptEntry, parentUUIDs map[string]bool) []transcriptEntry {
	var leaves []transcriptEntry

	for _, e := range entries {
		if parentUUIDs[entryString(e, "uuid")] {
			continue
		}

		cur := e
		seen := map[string]bool{}

		for {
			uid := entryString(cur, "uuid")
			if seen[uid] {
				break
			}

			seen[uid] = true

			t := entryString(cur, "type")
			if t == "user" || t == "assistant" {
				leaves = append(leaves, cur)

				break
			}

			parent := entryString(cur, "parentUuid")

			next, ok := byUUID[parent]
			if parent == "" || !ok {
				break
			}

			cur = next
		}
	}

	return leaves
}

// mainChainLeaves drops sidechain, team, and meta leaves.
func mainChainLeaves(leaves []transcriptEntry) []transcriptEntry {
	var out []transcriptEntry

	for _, leaf := range leaves {
		if leaf["isSidechain"] == true || leaf["isMeta"] == true {
			continue
		}

		if tn, ok := leaf["teamName"].(string); ok && tn != "" {
			continue
		}

		out = append(out, leaf)
	}

	return out
}

// pickBest returns the candidate with the highest file position (most recent).
func pickBest(candidates []transcriptEntry, entryIndex map[string]int) transcriptEntry {
	best := candidates[0]
	bestIdx := entryIndex[entryString(best, "uuid")]

	for _, cur := range candidates[1:] {
		idx := entryIndex[entryString(cur, "uuid")]
		if idx > bestIdx {
			best = cur
			bestIdx = idx
		}
	}

	return best
}

// walkToRoot follows parentUuid from leaf to root and returns the reversed
// chronological chain.
func walkToRoot(leaf transcriptEntry, byUUID map[string]transcriptEntry) []transcriptEntry {
	var chain []transcriptEntry

	seen := map[string]bool{}
	cur := leaf

	for cur != nil {
		uid := entryString(cur, "uuid")
		if seen[uid] {
			break
		}

		seen[uid] = true

		chain = append(chain, cur)

		parent := entryString(cur, "parentUuid")

		next, ok := byUUID[parent]
		if parent == "" || !ok {
			break
		}

		cur = next
	}

	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}

	return chain
}

// buildSubagentChain builds a subagent transcript's chain. Subagent
// transcripts are linear — the last user/assistant entry is the leaf.
func buildSubagentChain(entries []transcriptEntry) []transcriptEntry {
	if len(entries) == 0 {
		return nil
	}

	byUUID := make(map[string]transcriptEntry, len(entries))
	for _, e := range entries {
		byUUID[entryString(e, "uuid")] = e
	}

	var leaf transcriptEntry

	for i := len(entries) - 1; i >= 0; i-- {
		t := entryString(entries[i], "type")
		if t == "user" || t == "assistant" {
			leaf = entries[i]

			break
		}
	}

	if leaf == nil {
		return nil
	}

	return walkToRoot(leaf, byUUID)
}

// isVisibleMessage reports whether a chain entry should surface as a message.
// isCompactSummary messages are intentionally kept (matching VS Code IDE).
func isVisibleMessage(e transcriptEntry) bool {
	t := entryString(e, "type")
	if t != "user" && t != "assistant" {
		return false
	}

	if e["isMeta"] == true || e["isSidechain"] == true {
		return false
	}

	tn, _ := e["teamName"].(string)

	return tn == ""
}

// toSessionMessage converts a transcript entry into a Message.
func toSessionMessage(e transcriptEntry) Message {
	msgType := "assistant"
	if entryString(e, "type") == "user" {
		msgType = "user"
	}

	var message json.RawMessage
	if m, ok := e["message"]; ok {
		message, _ = json.Marshal(m)
	}

	return Message{
		Type:            msgType,
		UUID:            entryString(e, "uuid"),
		SessionID:       entryString(e, "sessionId"),
		Message:         message,
		ParentToolUseID: nil,
	}
}

// entriesToSessionMessages builds the conversation chain, filters to visible
// messages, and applies offset/limit (shared by disk and store paths).
func entriesToSessionMessages(entries []transcriptEntry, limit *int, offset int) []Message {
	chain := buildConversationChain(entries)

	messages := []Message{}

	for _, e := range chain {
		if isVisibleMessage(e) {
			messages = append(messages, toSessionMessage(e))
		}
	}

	return pageMessages(messages, limit, offset)
}

// entriesToSubagentMessages builds the subagent chain and applies paging.
func entriesToSubagentMessages(entries []transcriptEntry, limit *int, offset int) []Message {
	chain := buildSubagentChain(entries)

	messages := []Message{}

	for _, e := range chain {
		t := entryString(e, "type")
		if t == "user" || t == "assistant" {
			messages = append(messages, toSessionMessage(e))
		}
	}

	return pageMessages(messages, limit, offset)
}

// pageMessages applies Python's offset/limit semantics: when limit>0, slice
// [offset:offset+limit]; else when offset>0, slice [offset:]. A negative
// offset (reachable via the exported API) is clamped to 0 — slicing with it
// would panic.
func pageMessages(messages []Message, limit *int, offset int) []Message {
	if offset < 0 {
		offset = 0
	}

	if limit != nil && *limit > 0 {
		if offset >= len(messages) {
			return []Message{}
		}

		end := offset + *limit
		if end > len(messages) {
			end = len(messages)
		}

		return messages[offset:end]
	}

	if offset > 0 {
		if offset >= len(messages) {
			return []Message{}
		}

		return messages[offset:]
	}

	return messages
}
