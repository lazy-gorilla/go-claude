package session

import "testing"

func TestPageSessionsNegativeOffsetClamps(t *testing.T) {
	t.Parallel()

	infos := []SDKSessionInfo{{SessionID: "a"}, {SessionID: "b"}, {SessionID: "c"}}

	// Reachable via ListSessions(offset int); panicked before the clamp.
	limit := 2

	got := pageSessions(infos, &limit, -1)
	if len(got) != 2 || got[0].SessionID != "a" || got[1].SessionID != "b" {
		t.Errorf("pageSessions(limit=2, offset=-1) = %+v, want first two", got)
	}

	if got := pageSessions(infos, nil, -5); len(got) != 3 {
		t.Errorf("pageSessions(nil limit, offset=-5) = %+v, want all", got)
	}
}
