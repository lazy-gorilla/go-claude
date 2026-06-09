// Command include_partial_messages ports the Python SDK
// examples/include_partial_messages.py: enabling partial-message streaming so
// StreamEvent frames carrying incremental updates are interleaved with regular
// messages.
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

func main() {
	ctx := context.Background()

	client, err := claude.NewClient(
		claude.WithIncludePartialMessages(true),
		claude.WithModel("claude-sonnet-4-5"),
		claude.WithMaxTurns(2),
		claude.WithEnv(map[string]string{"MAX_THINKING_TOKENS": "8000"}),
	)
	if err != nil {
		log.Fatal(err)
	}

	if err := client.Connect(ctx); err != nil {
		log.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	prompt := "Think of three jokes, then tell one"
	fmt.Printf("Prompt: %s\n\n", prompt)
	fmt.Println("==================================================")

	stream, err := client.Query(ctx, prompt)
	if err != nil {
		log.Fatal(err)
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		switch m := msg.(type) {
		case *claude.StreamEvent:
			fmt.Printf("StreamEvent: %s\n", string(m.Event))
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Printf("Claude: %s\n", tb.Text)
				}
			}
		case *claude.ResultMessage:
			fmt.Println("Result ended")
		}
	}
}
