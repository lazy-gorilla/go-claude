// Command streaming_mode ports the Python SDK examples/streaming_mode.py: the
// stateful ClaudeSDKClient streaming interface — basic streaming, multi-turn
// conversation, interrupt, manual message handling, streaming-input sends, and
// server-info retrieval.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// displayMessage prints a message in the shared compact format.
func displayMessage(msg claude.Message) {
	switch m := msg.(type) {
	case *claude.UserMessage:
		for _, block := range m.Content {
			if tb, ok := block.(*claude.TextBlock); ok {
				fmt.Printf("User: %s\n", tb.Text)
			}
		}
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

// exampleBasicStreaming opens a client and drains one response.
func exampleBasicStreaming(ctx context.Context) error {
	fmt.Println("=== Basic Streaming Example ===")

	client, err := claude.NewClient()
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("User: What is 2+2?")

	stream, err := client.Query(ctx, "What is 2+2?")
	if err != nil {
		return err
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		displayMessage(msg)
	}

	fmt.Println()

	return nil
}

// exampleMultiTurnConversation issues two follow-up turns on one client.
func exampleMultiTurnConversation(ctx context.Context) error {
	fmt.Println("=== Multi-Turn Conversation Example ===")

	client, err := claude.NewClient()
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	turns := []string{
		"What's the capital of France?",
		"What's the population of that city?",
	}

	for _, prompt := range turns {
		fmt.Printf("\nUser: %s\n", prompt)

		stream, err := client.Query(ctx, prompt)
		if err != nil {
			return err
		}

		for msg, err := range stream.Seq() {
			if err != nil {
				return err
			}

			displayMessage(msg)
		}
	}

	fmt.Println()

	return nil
}

// exampleWithInterrupt starts a long turn, interrupts it, then asks again.
func exampleWithInterrupt(ctx context.Context) error {
	fmt.Println("=== Interrupt Example ===")

	client, err := claude.NewClient()
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("\nUser: Count from 1 to 100 slowly")

	stream, err := client.Query(
		ctx,
		"Count from 1 to 100 slowly, with a brief pause between each number",
	)
	if err != nil {
		return err
	}

	consumed := make(chan struct{})
	go func() {
		defer close(consumed)

		for {
			msg, err := stream.Recv()
			if errors.Is(err, io.EOF) || err != nil {
				return
			}

			displayMessage(msg)
		}
	}()

	time.Sleep(2 * time.Second)
	fmt.Println("\n[After 2 seconds, sending interrupt...]")

	if err := client.Interrupt(ctx); err != nil {
		return err
	}

	<-consumed

	fmt.Println("\nUser: Never mind, just tell me a quick joke")

	stream2, err := client.Query(ctx, "Never mind, just tell me a quick joke")
	if err != nil {
		return err
	}

	for msg, err := range stream2.Seq() {
		if err != nil {
			return err
		}

		displayMessage(msg)
	}

	fmt.Println()

	return nil
}

// exampleManualMessageHandling drives the stream by hand with custom logic.
func exampleManualMessageHandling(ctx context.Context) error {
	fmt.Println("=== Manual Message Handling Example ===")

	client, err := claude.NewClient()
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	stream, err := client.Query(
		ctx,
		"List 5 programming languages and their main use cases",
	)
	if err != nil {
		return err
	}

	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}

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

		if _, ok := msg.(*claude.ResultMessage); ok {
			displayMessage(msg)

			break
		}
	}

	fmt.Println()

	return nil
}

// exampleWithOptions configures the client with tools and env.
func exampleWithOptions(ctx context.Context) error {
	fmt.Println("=== Custom Options Example ===")

	client, err := claude.NewClient(
		claude.WithAllowedTools("Read", "Write"),
		claude.WithSystemPrompt(&claude.SystemPromptString{
			Text: "You are a helpful coding assistant.",
		}),
		claude.WithEnv(map[string]string{"ANTHROPIC_MODEL": "claude-sonnet-4-5"}),
	)
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("User: Create a simple hello.txt file with a greeting message")

	stream, err := client.Query(
		ctx,
		"Create a simple hello.txt file with a greeting message",
	)
	if err != nil {
		return err
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		displayMessage(msg)
	}

	fmt.Println()

	return nil
}

// exampleControlProtocol retrieves server info, then interrupts a long turn.
func exampleControlProtocol(ctx context.Context) error {
	fmt.Println("=== Control Protocol Example ===")

	client, err := claude.NewClient()
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("1. Getting server info...")

	info := client.GetServerInfo()
	if info != nil {
		fmt.Printf("Server info retrieved (%d bytes)\n", len(info))
	} else {
		fmt.Println("No server info available")
	}

	fmt.Println("\n2. Testing interrupt capability...")
	fmt.Println("User: Count from 1 to 20 slowly")

	stream, err := client.Query(
		ctx,
		"Count from 1 to 20 slowly, pausing between each number",
	)
	if err != nil {
		return err
	}

	done := make(chan struct{})
	go func() {
		defer close(done)

		for {
			msg, err := stream.Recv()
			if errors.Is(err, io.EOF) || err != nil {
				return
			}

			displayMessage(msg)
		}
	}()

	time.Sleep(2 * time.Second)
	fmt.Println("\n[Sending interrupt after 2 seconds...]")

	if err := client.Interrupt(ctx); err != nil {
		fmt.Printf("Interrupt failed: %v\n", err)
	}

	<-done

	fmt.Println()

	return nil
}

func main() {
	ctx := context.Background()

	examples := []func(context.Context) error{
		exampleBasicStreaming,
		exampleMultiTurnConversation,
		exampleWithInterrupt,
		exampleManualMessageHandling,
		exampleWithOptions,
		exampleControlProtocol,
	}

	for _, ex := range examples {
		if err := ex(ctx); err != nil {
			log.Fatal(err)
		}
	}
}
