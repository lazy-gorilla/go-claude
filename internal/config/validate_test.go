package config

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
	"github.com/thanatorn/claude-agent-sdk-go/internal/permission"
	"github.com/thanatorn/claude-agent-sdk-go/internal/session"
)

// nonListableStore implements only the base SessionStore (no ListSessions), to
// exercise the continue+store validation branch.
type nonListableStore struct{}

func (nonListableStore) Append(
	ctx context.Context,
	key session.Key,
	entries []session.StoreEntry,
) error {
	return nil
}

func (nonListableStore) Load(
	ctx context.Context,
	key session.Key,
) ([]session.StoreEntry, error) {
	return nil, nil
}

func TestValidateRejectsCanUseToolWithPromptTool(t *testing.T) {
	cb := func(
		ctx context.Context,
		toolName string,
		input json.RawMessage,
		pc permission.ToolPermissionContext,
	) (permission.Result, error) {
		return nil, nil
	}

	o := &Options{
		CanUseTool:               cb,
		PermissionPromptToolName: "stdio",
	}

	err := o.Validate()
	if err == nil {
		t.Fatal("expected mutual-exclusion error")
	}

	if !errors.Is(err, errs.ErrClaudeSDK) {
		t.Fatalf("error should report ErrClaudeSDK, got %v", err)
	}
}

func TestValidateAllowsCanUseToolAlone(t *testing.T) {
	cb := func(
		ctx context.Context,
		toolName string,
		input json.RawMessage,
		pc permission.ToolPermissionContext,
	) (permission.Result, error) {
		return nil, nil
	}

	o := &Options{CanUseTool: cb}
	if err := o.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRejectsStoreWithCheckpointing(t *testing.T) {
	o := &Options{
		SessionStore:            session.NewInMemorySessionStore(),
		EnableFileCheckpointing: true,
	}

	err := o.Validate()
	if err == nil {
		t.Fatal("expected store+checkpointing error")
	}

	if !errors.Is(err, errs.ErrClaudeSDK) {
		t.Fatalf("error should report ErrClaudeSDK, got %v", err)
	}
}

func TestValidateRejectsContinueWithNonListableStore(t *testing.T) {
	o := &Options{
		SessionStore:         nonListableStore{},
		ContinueConversation: true,
	}

	if err := o.Validate(); err == nil {
		t.Fatal("expected continue+non-listable-store error")
	}
}

func TestValidateContinueWithResumeSkipsListableCheck(t *testing.T) {
	o := &Options{
		SessionStore:         nonListableStore{},
		ContinueConversation: true,
		Resume:               "sess-9",
	}

	if err := o.Validate(); err != nil {
		t.Fatalf("resume should bypass the listable check, got %v", err)
	}
}

func TestNewOptionsAppliesAndValidates(t *testing.T) {
	o, err := NewOptions(
		WithModel("claude-sonnet-4-5"),
		WithAllowedTools("Bash", "Read"),
		WithPermissionMode(permission.ModePlan),
	)
	if err != nil {
		t.Fatalf("NewOptions: %v", err)
	}

	if o.Model != "claude-sonnet-4-5" ||
		len(o.AllowedTools) != 2 ||
		o.PermissionMode != permission.ModePlan {
		t.Fatalf("options not applied: %#v", o)
	}
}

func TestNewOptionsReturnsValidationError(t *testing.T) {
	cb := func(
		ctx context.Context,
		toolName string,
		input json.RawMessage,
		pc permission.ToolPermissionContext,
	) (permission.Result, error) {
		return nil, nil
	}

	_, err := NewOptions(
		WithCanUseTool(cb),
		WithPermissionPromptToolName("stdio"),
	)
	if err == nil {
		t.Fatal("expected NewOptions to surface validation error")
	}
}
