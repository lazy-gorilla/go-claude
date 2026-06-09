// Command quick_start ports the Python SDK examples/quick_start.py: a basic
// one-shot query, a query with custom options, and a query that uses tools.
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// basicExample asks a simple question with no options.
func basicExample(ctx context.Context) error {
	fmt.Println("=== Basic Example ===")

	stream, err := claude.Query(ctx, "What is 2 + 2?")
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		printAssistantText(msg)
	}

	fmt.Println()

	return nil
}

// withOptionsExample applies a custom system prompt and a turn cap.
func withOptionsExample(ctx context.Context) error {
	fmt.Println("=== With Options Example ===")

	stream, err := claude.Query(
		ctx,
		"Explain what Go is in one sentence.",
		claude.WithSystemPrompt(&claude.SystemPromptString{
			Text: "You are a helpful assistant that explains things simply.",
		}),
		claude.WithMaxTurns(1),
	)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		printAssistantText(msg)
	}

	fmt.Println()

	return nil
}

// withToolsExample allows file tools and prints the final cost.
func withToolsExample(ctx context.Context) error {
	fmt.Println("=== With Tools Example ===")

	stream, err := claude.Query(
		ctx,
		"Create a file called hello.txt with 'Hello, World!' in it",
		claude.WithAllowedTools("Read", "Write"),
		claude.WithSystemPrompt(&claude.SystemPromptString{
			Text: "You are a helpful file assistant.",
		}),
	)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		printAssistantText(msg)

		if r, ok := msg.(*claude.ResultMessage); ok {
			if r.TotalCostUSD != nil && *r.TotalCostUSD > 0 {
				fmt.Printf("\nCost: $%.4f\n", *r.TotalCostUSD)
			}
		}
	}

	fmt.Println()

	return nil
}

// printAssistantText prints every TextBlock in an AssistantMessage.
func printAssistantText(msg claude.Message) {
	am, ok := msg.(*claude.AssistantMessage)
	if !ok {
		return
	}

	for _, block := range am.Content {
		if tb, ok := block.(*claude.TextBlock); ok {
			fmt.Printf("Claude: %s\n", tb.Text)
		}
	}
}

func main() {
	ctx := context.Background()

	if err := basicExample(ctx); err != nil {
		log.Fatal(err)
	}

	if err := withOptionsExample(ctx); err != nil {
		log.Fatal(err)
	}

	if err := withToolsExample(ctx); err != nil {
		log.Fatal(err)
	}
}
