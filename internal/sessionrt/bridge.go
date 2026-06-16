// Package sessionrt holds the session-layer runtime machinery — transcript
// mirroring, resume materialization, and option validation — split out of the
// public session vocabulary package so the public surface carries only types
// and store operations. The aliases below keep the moved files reading
// naturally; they are not re-exported anywhere.
package sessionrt

import (
	"encoding/json"
	"regexp"

	"github.com/lazy-gorilla/go-claude/session"
)

type (
	// Key aliases session.Key for the moved files.
	Key = session.Key
	// ListSubkeysKey aliases session.ListSubkeysKey for the moved files.
	ListSubkeysKey = session.ListSubkeysKey
	// ListableStore aliases session.ListableStore for the moved files.
	ListableStore = session.ListableStore
	// Store aliases session.Store for the moved files.
	Store = session.Store
	// StoreEntry aliases session.StoreEntry for the moved files.
	StoreEntry = session.StoreEntry
	// StoreFlushMode aliases session.StoreFlushMode for the moved files.
	StoreFlushMode = session.StoreFlushMode
	// SubkeyListableStore aliases session.SubkeyListableStore for the moved files.
	SubkeyListableStore = session.SubkeyListableStore
	// ValidationError aliases session.ValidationError for the moved files.
	ValidationError = session.ValidationError
	// MirrorErrorCallback aliases session.MirrorErrorCallback for the moved files.
	MirrorErrorCallback = session.MirrorErrorCallback
	// Error aliases session.Error for the moved files.
	Error = session.Error
)

// Flush-mode aliases for the moved files.
const (
	// FlushBatched aliases session.FlushBatched.
	FlushBatched = session.FlushBatched
	// FlushEager aliases session.FlushEager.
	FlushEager = session.FlushEager
)

// ProjectKeyForDirectory and ListSessions are the public package's functions;
// rebinding them keeps the moved call sites unchanged.
var (
	ProjectKeyForDirectory  = session.ProjectKeyForDirectory
	ListSessions            = session.ListSessions
	NewInMemorySessionStore = session.NewInMemorySessionStore
)

// mustJSON marshals v, panicking on failure — used only for values the package
// itself constructs. Copy of session.mustJSON (unexported there); keep in sync.
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}

	return b
}

var uuidRE = regexp.MustCompile(
	`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

// validateUUID returns the string if it is a valid UUID, else "". Copy of
// session.validateUUID (unexported there); keep in sync.
func validateUUID(maybeUUID string) string {
	if uuidRE.MatchString(maybeUUID) {
		return maybeUUID
	}

	return ""
}
