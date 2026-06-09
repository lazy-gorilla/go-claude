package claude

import "context"

// Query runs a one-shot, unidirectional interaction with the claude CLI,
// mirroring the Python top-level query() function. It connects a fresh session,
// sends prompt as a single user message, closes stdin, and returns a
// MessageStream over the resulting messages up to and including the
// ResultMessage.
//
// Unlike Client, a Query session is fire-and-forget: there is no interrupt or
// follow-up. The returned stream owns the underlying subprocess; drain it to
// completion (Recv until io.EOF, or range over Seq) and then call its Close to
// reap the process. For interactive, stateful conversations use NewClient.
//
//	stream, err := claude.Query(ctx, "What is the capital of France?")
//	if err != nil { return err }
//	defer stream.Close()
//	for msg, err := range stream.Seq() {
//	    ...
//	}
//
// CanUseTool requires streaming mode, so it is rejected here with a *ConfigError
// — use NewClient + Send for a custom permission callback.
func Query(ctx context.Context, prompt string, opts ...Option) (*MessageStream, error) {
	c, err := NewClient(opts...)
	if err != nil {
		return nil, err
	}

	if c.opts.CanUseTool != nil {
		return nil, &ConfigError{Msg: "can_use_tool callback requires streaming mode; " +
			"use NewClient with Send instead of the one-shot Query"}
	}

	if err := c.Connect(ctx); err != nil {
		return nil, err
	}

	stream, err := c.Query(ctx, prompt)
	if err != nil {
		_ = c.Close()

		return nil, err
	}

	// One-shot: no more input. Close stdin so the CLI finalizes the turn. With
	// SDK MCP servers or hooks this waits for the first result so the
	// bidirectional control round-trip can complete first (handled by the
	// engine).
	if err := c.engine.WaitForFirstResultAndEndInput(ctx); err != nil {
		_ = c.Close()

		return nil, err
	}

	stream.owner = c

	return stream, nil
}
