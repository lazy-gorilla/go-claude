package sdkerr

// ProtocolError is reported when a control request fails: an error
// control_response from the CLI, a timeout, a cancelled context, an unknown
// inbound subtype, or a missing callback. It reports through ErrClaudeSDK.
type ProtocolError struct {
	// Msg is the human-readable diagnostic.
	Msg string
	// Err is an optional wrapped cause (write failure, marshal error, ctx err).
	Err error
}

func (e *ProtocolError) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}

	return e.Msg
}

func (e *ProtocolError) Unwrap() error {
	return e.Err
}

// Is reports whether target is the shared SDK error sentinel (ErrClaudeSDK).
func (e *ProtocolError) Is(target error) bool {
	return target == ErrClaudeSDK
}
