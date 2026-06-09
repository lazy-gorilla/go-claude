package sessionstoretest_test

import (
	"context"
	"testing"

	claude "github.com/thanatorn/claude-agent-sdk-go"
	"github.com/thanatorn/claude-agent-sdk-go/sessionstoretest"
)

// TestInMemoryStoreConformance runs the full conformance suite against the
// reference InMemorySessionStore, which implements every optional capability.
func TestInMemoryStoreConformance(t *testing.T) {
	sessionstoretest.RunSessionStoreConformance(t, func() claude.SessionStore {
		return claude.NewInMemorySessionStore()
	})
}

// appendOnlyStore implements only the required SessionStore surface (Append +
// Load), so the optional contracts must be detected as absent and skipped.
type appendOnlyStore struct {
	inner *claude.InMemorySessionStore
}

func (s *appendOnlyStore) Append(ctx context.Context, key claude.SessionKey, entries []claude.SessionStoreEntry) error {
	return s.inner.Append(ctx, key, entries)
}

func (s *appendOnlyStore) Load(ctx context.Context, key claude.SessionKey) ([]claude.SessionStoreEntry, error) {
	return s.inner.Load(ctx, key)
}

// TestAppendOnlyStoreConformance verifies a minimal store passes the required
// contracts and skips the optional ones without a failed type assertion.
func TestAppendOnlyStoreConformance(t *testing.T) {
	sessionstoretest.RunSessionStoreConformance(t, func() claude.SessionStore {
		return &appendOnlyStore{inner: claude.NewInMemorySessionStore()}
	})
}

// TestSkipOptionalSkipsContracts verifies that naming a capability in
// skipOptional skips its contracts even on a fully-capable store (the run must
// still pass — skipping a contract is not a failure).
func TestSkipOptionalSkipsContracts(t *testing.T) {
	sessionstoretest.RunSessionStoreConformance(
		t,
		func() claude.SessionStore { return claude.NewInMemorySessionStore() },
		sessionstoretest.OptDelete,
		sessionstoretest.OptListSubkeys,
	)
}
