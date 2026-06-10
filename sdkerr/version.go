package sdkerr

// VersionMismatchError is reported when strict version checking is enabled
// and the installed claude CLI is older than the minimum the SDK supports.
// It reports through ErrClaudeSDK.
type VersionMismatchError struct {
	// Found is the version string the CLI reported.
	Found string
	// Minimum is the lowest supported CLI version.
	Minimum string
	// Path is the CLI executable that was probed.
	Path string
}

func (e *VersionMismatchError) Error() string {
	return "claude CLI version " + e.Found + " at " + e.Path +
		" is below the minimum supported version " + e.Minimum
}

// Is reports whether target is the shared SDK error sentinel (ErrClaudeSDK).
func (e *VersionMismatchError) Is(target error) bool {
	return target == ErrClaudeSDK
}
