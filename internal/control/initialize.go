package control

import (
	"context"
	"encoding/json"
)

// Initialize sends the initialize control request built from the configured
// options (subtype:"initialize" plus the hooks/agents/skills conditionals from
// config.InitializePayload) and caches the result for GetServerInfo. It uses the
// long initialize timeout because MCP servers may take time to start. The
// returned raw result is the CLI's initialize response object.
func (e *Engine) Initialize(ctx context.Context) (json.RawMessage, error) {
	payload, _ := e.cfg.InitializePayload()

	result, err := e.send(ctx, payload, initializeTimeout())
	if err != nil {
		return nil, err
	}

	e.initMu.Lock()
	e.initResult = result
	e.initMu.Unlock()

	return result, nil
}

// Interrupt sends an interrupt control request.
func (e *Engine) Interrupt(ctx context.Context) error {
	_, err := e.send(ctx, map[string]any{"subtype": subtypeInterrupt}, defaultControlTimeout)

	return err
}

// SetPermissionMode changes the global permission mode.
func (e *Engine) SetPermissionMode(ctx context.Context, mode string) error {
	_, err := e.send(ctx, map[string]any{
		"subtype": subtypeSetPermissionMode,
		"mode":    mode,
	}, defaultControlTimeout)

	return err
}

// SetModel changes the AI model. A nil model clears the override (sends null).
func (e *Engine) SetModel(ctx context.Context, model *string) error {
	var m any
	if model != nil {
		m = *model
	}

	_, err := e.send(ctx, map[string]any{
		"subtype": subtypeSetModel,
		"model":   m,
	}, defaultControlTimeout)

	return err
}

// RewindFiles rewinds tracked files to their state at userMessageID. Requires
// file checkpointing to be enabled.
func (e *Engine) RewindFiles(ctx context.Context, userMessageID string) error {
	_, err := e.send(ctx, map[string]any{
		"subtype":         subtypeRewindFiles,
		"user_message_id": userMessageID,
	}, defaultControlTimeout)

	return err
}

// ReconnectMCPServer reconnects a disconnected or failed MCP server by name.
func (e *Engine) ReconnectMCPServer(ctx context.Context, serverName string) error {
	_, err := e.send(ctx, map[string]any{
		"subtype":    subtypeMcpReconnect,
		"serverName": serverName,
	}, defaultControlTimeout)

	return err
}

// ToggleMCPServer enables or disables an MCP server by name.
func (e *Engine) ToggleMCPServer(ctx context.Context, serverName string, enabled bool) error {
	_, err := e.send(ctx, map[string]any{
		"subtype":    subtypeMcpToggle,
		"serverName": serverName,
		"enabled":    enabled,
	}, defaultControlTimeout)

	return err
}

// StopTask stops a running task by its task_notification ID.
func (e *Engine) StopTask(ctx context.Context, taskID string) error {
	_, err := e.send(ctx, map[string]any{
		"subtype": subtypeStopTask,
		"task_id": taskID,
	}, defaultControlTimeout)

	return err
}

// GetMCPStatus returns the current MCP server connection status as the raw CLI
// response object.
func (e *Engine) GetMCPStatus(ctx context.Context) (json.RawMessage, error) {
	return e.send(ctx, map[string]any{"subtype": subtypeMcpStatus}, defaultControlTimeout)
}

// GetContextUsage returns the current context-window usage breakdown as the raw
// CLI response object.
func (e *Engine) GetContextUsage(ctx context.Context) (json.RawMessage, error) {
	return e.send(ctx, map[string]any{"subtype": subtypeGetContextUsage}, defaultControlTimeout)
}

// GetServerInfo returns the cached initialize result. It is available only after
// Initialize has completed; before that it returns nil.
func (e *Engine) GetServerInfo() json.RawMessage {
	e.initMu.Lock()
	defer e.initMu.Unlock()

	return e.initResult
}
