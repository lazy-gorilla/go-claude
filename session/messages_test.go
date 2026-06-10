package session

import "testing"

func TestBuildConversationChainWalksParentUUID(t *testing.T) {
	t.Parallel()

	entries := []transcriptEntry{
		{"type": "user", "uuid": "u1"},
		{"type": "assistant", "uuid": "a1", "parentUuid": "u1"},
		{"type": "user", "uuid": "u2", "parentUuid": "a1"},
	}

	chain := buildConversationChain(entries)
	if len(chain) != 3 {
		t.Fatalf("chain length = %d, want 3", len(chain))
	}

	want := []string{"u1", "a1", "u2"}
	for i, w := range want {
		if entryString(chain[i], "uuid") != w {
			t.Errorf("chain[%d] = %q, want %q", i, entryString(chain[i], "uuid"), w)
		}
	}
}

func TestBuildConversationChainPrefersMainOverSidechain(t *testing.T) {
	t.Parallel()

	entries := []transcriptEntry{
		{"type": "user", "uuid": "u1"},
		{"type": "assistant", "uuid": "side", "parentUuid": "u1", "isSidechain": true},
		{"type": "assistant", "uuid": "main", "parentUuid": "u1"},
	}

	chain := buildConversationChain(entries)
	leaf := chain[len(chain)-1]
	if entryString(leaf, "uuid") != "main" {
		t.Errorf("leaf = %q, want main (sidechain excluded)", entryString(leaf, "uuid"))
	}
}

func TestEntriesToSessionMessagesFiltersMeta(t *testing.T) {
	t.Parallel()

	entries := []transcriptEntry{
		{"type": "user", "uuid": "u1", "sessionId": "s"},
		{"type": "assistant", "uuid": "a1", "parentUuid": "u1", "isMeta": true, "sessionId": "s"},
		{"type": "user", "uuid": "u2", "parentUuid": "a1", "sessionId": "s"},
	}

	msgs := entriesToSessionMessages(entries, nil, 0)
	for _, m := range msgs {
		if m.UUID == "a1" {
			t.Errorf("isMeta message should be filtered out")
		}
	}
}

func TestPageMessagesOffsetLimit(t *testing.T) {
	t.Parallel()

	msgs := []Message{{UUID: "1"}, {UUID: "2"}, {UUID: "3"}, {UUID: "4"}}

	limit := 2
	got := pageMessages(msgs, &limit, 1)

	if len(got) != 2 || got[0].UUID != "2" || got[1].UUID != "3" {
		t.Errorf("pageMessages(limit=2, offset=1) = %+v", got)
	}
}

func TestPageMessagesNegativeOffsetClamps(t *testing.T) {
	t.Parallel()

	msgs := []Message{{UUID: "1"}, {UUID: "2"}, {UUID: "3"}}

	// Reachable via GetSessionMessages(offset int); panicked before the clamp.
	limit := 2

	got := pageMessages(msgs, &limit, -1)
	if len(got) != 2 || got[0].UUID != "1" || got[1].UUID != "2" {
		t.Errorf("pageMessages(limit=2, offset=-1) = %+v, want first two", got)
	}

	if got := pageMessages(msgs, nil, -5); len(got) != 3 {
		t.Errorf("pageMessages(nil limit, offset=-5) = %+v, want all", got)
	}
}
