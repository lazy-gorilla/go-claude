package claude

import (
	"fmt"

	"github.com/lazy-gorilla/go-claude/config"
	"github.com/lazy-gorilla/go-claude/conversation"
	"github.com/lazy-gorilla/go-claude/sdkerr"
	"github.com/lazy-gorilla/go-claude/session"
	"github.com/lazy-gorilla/go-claude/transport"
)

// ErrClaudeSDK is the umbrella sentinel every SDK error reports through
// errors.Is, mirroring the Python base class ClaudeSDKError. Match any SDK error
// with errors.Is(err, claude.ErrClaudeSDK).
var ErrClaudeSDK = sdkerr.ErrClaudeSDK

// Transport is the low-level I/O boundary to the claude process: Connect
// starts it, Write sends one framed NDJSON line, ReadMessages streams decoded
// frames, EndInput closes the input side, Close reaps everything. Supply a
// custom implementation via WithTransport to test against a fake CLI (see the
// claudetest package) or to reach a remote process.
type Transport = transport.Transport

// CLINotFoundError is reported when the claude CLI cannot be located on PATH,
// via CLAUDE_CLI_PATH, in the known install locations, or at an explicit
// override. It mirrors the Python SDK's CLINotFoundError.
type CLINotFoundError = transport.ErrCLINotFound

// CLIConnectionError is reported when the subprocess cannot be started or the
// transport is used while not ready, mirroring the Python SDK's
// CLIConnectionError.
type CLIConnectionError = transport.ErrCLIConnection

// ProcessError is reported when the CLI subprocess exits non-zero. It carries
// the exit code and any captured stderr, mirroring the Python SDK's
// ProcessError.
type ProcessError = transport.ProcessError

// CLIJSONDecodeError is reported when a single CLI stdout frame cannot be
// decoded as JSON even after buffering up to MaxBufferSize bytes, mirroring the
// Python SDK's CLIJSONDecodeError.
type CLIJSONDecodeError = transport.CLIJSONDecodeError

// MessageParseError is reported when a known wire message type is malformed.
// Unknown message types are skipped, not reported as errors.
type MessageParseError = conversation.MessageParseError

// TurnError is reported when a turn completes but the CLI marks it failed
// (ResultMessage.IsError) — e.g. budget exceeded or max turns. The full
// ResultMessage is retained on the error for inspection.
type TurnError = conversation.TurnError

// VersionMismatchError is reported by Connect when WithStrictVersionCheck is
// enabled and the installed claude CLI is older than the minimum supported
// version.
type VersionMismatchError = sdkerr.VersionMismatchError

// ControlProtocolError is reported when a control request fails: an error
// control_response from the CLI, a timeout, a cancelled context, an unknown
// inbound subtype, or a missing callback.
type ControlProtocolError = sdkerr.ProtocolError

// ConfigError reports an invalid Options combination detected before subprocess
// spawn (mirrors the Python SDK's ValueError from option validation).
type ConfigError = config.Error

// ValidationError is reported for invalid session-store option combinations
// detected before subprocess spawn.
type ValidationError = session.ValidationError

// ErrNoStructuredOutput is returned by QueryStructured when the turn
// succeeded but the result carried no structured_output (e.g. the model did
// not produce schema-conforming output). It reports through ErrClaudeSDK.
var ErrNoStructuredOutput = fmt.Errorf("%w: result carried no structured_output", ErrClaudeSDK)

// SessionError is the general session-layer error: invalid arguments, a missing
// source session, or a store/adapter call that failed during a session
// operation.
type SessionError = session.Error
