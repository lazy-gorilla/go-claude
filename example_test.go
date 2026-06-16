package claude_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	claude "github.com/lazy-gorilla/go-claude"
)

// QueryText is the one-liner for "ask a question, get the text back": it runs
// a one-shot Query, drains the stream, and returns the final result text.
func ExampleQueryText() {
	ctx := context.Background()

	answer, err := claude.QueryText(ctx, "What is the capital of France?")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(answer)
}

// The one-shot Query connects a fresh session, sends a single prompt, and
// streams messages up to the terminal ResultMessage. AssistantMessage.Text
// extracts the plain text without a content-block type switch.
func ExampleQuery() {
	ctx := context.Background()

	stream, err := claude.Query(ctx, "What is the capital of France?")
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err) // e.g. *claude.ProcessError if the CLI died mid-turn
		}

		if am, ok := msg.(*claude.AssistantMessage); ok {
			fmt.Println(am.Text())
		}
	}
}

// Client is the stateful, multi-turn session: Connect once, then any number of
// Query turns, then Close. The ResultMessage carries the session ID needed to
// resume the conversation in a later process (see ExampleQuery_resume).
func ExampleClient() {
	ctx := context.Background()

	c, err := claude.NewClient(claude.WithSystemPromptText("You are terse."))
	if err != nil {
		log.Fatal(err)
	}

	if err := c.Connect(ctx); err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	stream, err := c.Query(ctx, "What is 2 + 2?")
	if err != nil {
		log.Fatal(err)
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		if res, ok := msg.(*claude.ResultMessage); ok {
			fmt.Println("session to resume later:", res.SessionID)
		}
	}
}

// Resuming continues a previous conversation: pass the session ID captured
// from an earlier turn's ResultMessage (or found via ListSessions) to
// WithResume.
func ExampleQuery_resume() {
	ctx := context.Background()

	stream, err := claude.Query(ctx, "And what is its population?",
		claude.WithResume("11111111-2222-4333-8444-555555555555"))
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		if am, ok := msg.(*claude.AssistantMessage); ok {
			fmt.Println(am.Text())
		}
	}
}

// An in-process MCP server exposes Go functions as tools. The model addresses
// each tool as mcp__<server>__<tool> — here mcp__calc__add — and that full
// name is what tool-permission rules and AllowedTools match against.
func ExampleNewTool() {
	add, err := claude.NewTool(
		"add",
		func(_ context.Context, args json.RawMessage) (*claude.ToolResult, error) {
			var in struct{ A, B float64 }
			if err := json.Unmarshal(args, &in); err != nil {
				return claude.ErrorResult("bad arguments"), nil
			}

			return claude.TextResult(fmt.Sprintf("%g", in.A+in.B)), nil
		},
		claude.WithToolDescription("Add two numbers."),
		claude.WithToolInputSchema(json.RawMessage(`{
			"type": "object",
			"properties": {"a": {"type": "number"}, "b": {"type": "number"}},
			"required": ["a", "b"]
		}`)),
	)
	if err != nil {
		log.Fatal(err)
	}

	server := claude.CreateSdkMcpServer("calc", "1.0.0", []*claude.SdkMcpTool{add})

	_, err = claude.NewClient(
		claude.WithMCPServers(map[string]claude.McpServerConfig{"calc": server}),
		claude.WithAllowedTools("mcp__calc__add"),
	)
	if err != nil {
		log.Fatal(err)
	}
}
