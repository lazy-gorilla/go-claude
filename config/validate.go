package config

import (
	"github.com/lazy-gorilla/go-claude/internal/sessionrt"
	"github.com/lazy-gorilla/go-claude/sdkerr"
)

// Error reports an invalid Options combination detected before subprocess
// spawn (mirrors the Python SDK's ValueError from option validation). It
// reports through sdkerr.ErrClaudeSDK via Is.
type Error struct {
	Msg string
}

func (e *Error) Error() string {
	return e.Msg
}

// Is reports whether target is the shared SDK error sentinel (sdkerr.ErrClaudeSDK).
func (e *Error) Is(target error) bool {
	return target == sdkerr.ErrClaudeSDK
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
//     sessionrt.ValidateSessionStoreOptions (continue+store requires a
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

	return sessionrt.ValidateSessionStoreOptions(sessionrt.StoreValidationOptions{
		Store:                   o.SessionStore,
		ContinueConversation:    o.ContinueConversation,
		Resume:                  resume,
		EnableFileCheckpointing: o.EnableFileCheckpointing,
	})
}
