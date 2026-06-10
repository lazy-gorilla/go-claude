// Package transport defines the low-level I/O boundary to the claude process
// — the Transport interface and the connection/process/decode error types.
// The default subprocess implementation lives in internal machinery; custom
// implementations (fakes, remote bridges) satisfy Transport and are injected
// via the root package's WithTransport option.
package transport

import (
	"context"
	"encoding/json"
	"iter"
)

// Transport is the low-level I/O boundary to the claude process. The control
// engine builds the protocol and message routing on top of it. It mirrors the
// Python SDK's abstract Transport: Connect starts the process, Write sends a raw
// framed line, ReadMessages streams decoded NDJSON frames, EndInput closes
// stdin, and Close reaps the process. Custom implementations (e.g. a remote
// transport) may satisfy this interface.
type Transport interface {
	// Connect starts the subprocess (or establishes the connection) and
	// prepares the streams. It is idempotent: a second call on a live transport
	// is a no-op.
	Connect(ctx context.Context) error

	// Write sends one raw framed payload (typically JSON + newline) to the
	// process stdin. It returns *ErrCLIConnection if the transport is not ready
	// or the process has exited.
	Write(ctx context.Context, p []byte) error

	// ReadMessages returns an iterator over decoded NDJSON frames from stdout.
	// Each frame is yielded as a raw JSON object; a per-frame decode/size
	// failure or a non-zero process exit is yielded as the paired error and ends
	// iteration.
	ReadMessages() iter.Seq2[json.RawMessage, error]

	// EndInput closes stdin, signaling end of input to the CLI without tearing
	// down the rest of the transport.
	EndInput() error

	// Close shuts the transport down and reaps the subprocess, releasing all
	// stream resources.
	Close() error
}
