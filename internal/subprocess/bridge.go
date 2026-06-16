// Package subprocess is the default claude-CLI transport machinery: process
// spawn/reap, NDJSON framing, stderr capture, CLI discovery, and the version
// probe. The interface and error vocabulary it implements live in the public
// transport package; the aliases below keep this package's files reading
// naturally after the split.
package subprocess

import "github.com/lazy-gorilla/go-claude/transport"

type (
	// Transport aliases the public transport.Transport interface.
	Transport = transport.Transport
	// ErrCLINotFound aliases transport.ErrCLINotFound.
	ErrCLINotFound = transport.ErrCLINotFound
	// ErrCLIConnection aliases transport.ErrCLIConnection.
	ErrCLIConnection = transport.ErrCLIConnection
	// ProcessError aliases transport.ProcessError.
	ProcessError = transport.ProcessError
	// CLIJSONDecodeError aliases transport.CLIJSONDecodeError.
	CLIJSONDecodeError = transport.CLIJSONDecodeError
)
