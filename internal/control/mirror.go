package control

import (
	"context"
	"encoding/json"

	"github.com/thanatorn/claude-agent-sdk-go/internal/conversation"
	"github.com/thanatorn/claude-agent-sdk-go/internal/session"
)

// ReportMirrorError surfaces a SessionStore.Append failure as a system message
// on the out channel, mirroring the Python SDK's Query.report_mirror_error. It
// is the MirrorErrorCallback the caller wires into NewTranscriptMirrorBatcher.
// Delivery is non-blocking: if the channel is full or the engine has closed, the
// message is dropped (at-most-once, like the Python buffer-full path).
func (e *Engine) ReportMirrorError(_ context.Context, key *session.Key, message string) {
	sessionID := ""
	if key != nil {
		sessionID = key.SessionID
	}

	frame := map[string]any{
		"type":       "system",
		"subtype":    "mirror_error",
		"error":      message,
		"session_id": sessionID,
	}
	if key != nil {
		frame["key"] = mirrorKeyToWire(key)
	}

	raw, err := json.Marshal(frame)
	if err != nil {
		return
	}

	msg, err := conversation.ParseMessage(raw)
	if err != nil || msg == nil {
		return
	}

	select {
	case e.out <- msg:
	case <-e.stopSend:
	default:
	}
}

// mirrorKeyToWire renders a SessionKey into the control-protocol map carried on
// a mirror_error system message.
func mirrorKeyToWire(key *session.Key) map[string]any {
	m := map[string]any{
		"project_key": key.ProjectKey,
		"session_id":  key.SessionID,
	}
	if key.Subpath != nil {
		m["subpath"] = *key.Subpath
	}

	return m
}
