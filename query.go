package claude

import (
	"context"
	"fmt"
	"io"
	"strings"
)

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
	// SDK MCP servers or hooks the engine first waits for the first result so
	// the bidirectional control round-trip can complete — but that wait MUST
	// happen concurrently with the caller draining the stream: the result only
	// arrives once the turn's messages (and any hook/MCP round-trips) flow, and
	// with no consumer the engine's buffer fills and everything stalls. Waiting
	// inline here before returning the stream deadlocked exactly that way.
	if c.engine.HasSDKServers() || c.engine.HasHooks() {
		go func() { _ = c.engine.WaitForFirstResultAndEndInput(ctx) }()
	} else if err := c.engine.WaitForFirstResultAndEndInput(ctx); err != nil {
		_ = c.Close()

		return nil, err
	}

	stream.owner = c

	return stream, nil
}

// QueryText runs a one-shot Query and returns just the final text: the
// ResultMessage's result string when present, otherwise the concatenated text
// of the turn's assistant messages. It drains and closes the stream. A turn
// the CLI reports as failed (ResultMessage.IsError) returns an error.
//
//	answer, err := claude.QueryText(ctx, "What is the capital of France?")
func QueryText(ctx context.Context, prompt string, opts ...Option) (string, error) {
	stream, err := Query(ctx, prompt, opts...)
	if err != nil {
		return "", err
	}
	defer stream.Close()

	var assistant strings.Builder

	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			return assistant.String(), nil
		}

		if err != nil {
			return "", err
		}

		switch m := msg.(type) {
		case *AssistantMessage:
			if assistant.Len() > 0 {
				assistant.WriteString("\n")
			}

			assistant.WriteString(m.Text())
		case *ResultMessage:
			if m.IsError {
				return "", fmt.Errorf("claude: turn failed: %s", resultFailureText(m))
			}

			if m.Result != nil {
				return *m.Result, nil
			}
		}
	}
}

// resultFailureText renders the most specific failure description a failed
// ResultMessage carries.
func resultFailureText(m *ResultMessage) string {
	if len(m.Errors) > 0 && string(m.Errors) != "null" {
		return string(m.Errors)
	}

	if m.Subtype != "" {
		return m.Subtype
	}

	return "unknown error"
}
