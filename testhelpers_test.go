package claude_test

// This file is the single home of test helpers shared by
// client_fake_test.go and client_lifecycle_test.go. Keep connectedClient HERE
// and nowhere else — two concurrent editors have twice deleted "their"
// duplicate simultaneously, leaving zero copies, and twice restored it
// simultaneously, leaving two.

import (
	"context"
	"testing"

	claude "github.com/lazy-gorilla/go-claude"
	"github.com/lazy-gorilla/go-claude/claudetest"
)

// connectedClient returns a Client connected over a fresh FakeTransport, with
// Close deferred into the test cleanup.
func connectedClient(t *testing.T, opts ...claude.Option) (*claude.Client, *claudetest.FakeTransport) {
	t.Helper()

	tr := claudetest.NewFakeTransport()

	c, err := claude.NewClient(append(opts, claude.WithTransport(tr))...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	if err := c.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	return c, tr
}
