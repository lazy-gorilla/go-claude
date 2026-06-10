// Package sdkerr holds the shared error vocabulary for the SDK. It is the
// innermost foundational package and depends on nothing.
package sdkerr

import "errors"

// ErrClaudeSDK is the umbrella sentinel every SDK error reports through
// errors.Is, mirroring the Python base class ClaudeSDKError. Concrete error
// types implement an Is method returning true for this sentinel.
var ErrClaudeSDK = errors.New("claude agent sdk error")
