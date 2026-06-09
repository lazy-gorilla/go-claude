// Command system_prompt ports the Python SDK examples/system_prompt.py: the
// different SystemPrompt configurations — none, a custom string, a built-in
// preset, and a preset with appended instructions.
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// strptr returns a pointer to s, for SystemPromptPreset.Append.
func strptr(s string) *string { return &s }

// runQuery runs one prompt with an optional system-prompt union and prints the
// assistant text. A nil sp means no system prompt (vanilla Claude).
func runQuery(ctx context.Context, label string, sp claude.SystemPrompt) error {
	fmt.Printf("=== %s ===\n", label)

	var opts []claude.Option
	if sp != nil {
		opts = append(opts, claude.WithSystemPrompt(sp))
	}

	stream, err := claude.Query(ctx, "What is 2 + 2?", opts...)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		if am, ok := msg.(*claude.AssistantMessage); ok {
			for _, block := range am.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Printf("Claude: %s\n", tb.Text)
				}
			}
		}
	}

	fmt.Println()

	return nil
}

func main() {
	ctx := context.Background()

	if err := runQuery(ctx, "No System Prompt (Vanilla Claude)", nil); err != nil {
		log.Fatal(err)
	}

	if err := runQuery(
		ctx,
		"String System Prompt",
		&claude.SystemPromptString{Text: "You are a pirate assistant. Respond in pirate speak."},
	); err != nil {
		log.Fatal(err)
	}

	if err := runQuery(
		ctx,
		"Preset System Prompt (Default)",
		&claude.SystemPromptPreset{Preset: "claude_code"},
	); err != nil {
		log.Fatal(err)
	}

	if err := runQuery(
		ctx,
		"Preset System Prompt with Append",
		&claude.SystemPromptPreset{
			Preset: "claude_code",
			Append: strptr("Always end your response with a fun fact."),
		},
	); err != nil {
		log.Fatal(err)
	}
}
