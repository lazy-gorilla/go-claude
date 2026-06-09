package config

import (
	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
	"github.com/thanatorn/claude-agent-sdk-go/internal/session"
)

// Error reports an invalid Options combination detected before subprocess
// spawn (mirrors the Python SDK's ValueError from option validation). It
// reports through errs.ErrClaudeSDK via Is.
type Error struct {
	Msg string
}

func (e *Error) Error() string {
	return e.Msg
}

// Is reports whether target is the shared SDK error sentinel (errs.ErrClaudeSDK).
func (e *Error) Is(target error) bool {
	return target == errs.ErrClaudeSDK
}

// Validate runs the cross-field constraints and is the exported entrypoint.
func (o *Options) Validate() error {
	return o.validate()
}

// validate enforces the mutual constraints between options:
//
//   - CanUseTool and PermissionPromptToolName are mutually exclusive (the Python
//     client raises when both are set).
//   - the session_store combinations are delegated to
//     session.ValidateSessionStoreOptions (continue+store requires a
//     ListableStore unless resume is set; store excludes file checkpointing).
func (o *Options) validate() error {
	if o.CanUseTool != nil && o.PermissionPromptToolName != "" {
		return &Error{Msg: "can_use_tool callback cannot be used with " +
			"permission_prompt_tool_name; use one or the other"}
	}

	var resume *string

	if o.Resume != "" {
		r := o.Resume
		resume = &r
	}

	return session.ValidateSessionStoreOptions(session.StoreValidationOptions{
		Store:                   o.SessionStore,
		ContinueConversation:    o.ContinueConversation,
		Resume:                  resume,
		EnableFileCheckpointing: o.EnableFileCheckpointing,
	})
}
