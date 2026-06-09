// Command stderr_callback ports the Python SDK
// examples/stderr_callback_example.py: capturing the CLI's stderr output line
// by line through a callback.
package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

func main() {
	ctx := context.Background()

	var (
		mu             sync.Mutex
		stderrMessages []string
	)

	stderrCallback := func(message string) {
		mu.Lock()

		stderrMessages = append(stderrMessages, message)
		mu.Unlock()

		if strings.Contains(message, "[ERROR]") {
			fmt.Printf("Error detected: %s\n", message)
		}
	}

	fmt.Println("Running query with stderr capture...")

	stream, err := claude.Query(
		ctx,
		"What is 2+2?",
		claude.WithStderr(stderrCallback),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		if am, ok := msg.(*claude.AssistantMessage); ok {
			for _, block := range am.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Printf("Response: %s\n", tb.Text)
				}
			}
		}
	}

	mu.Lock()
	defer mu.Unlock()

	fmt.Printf("\nCaptured %d stderr lines\n", len(stderrMessages))

	if len(stderrMessages) > 0 {
		first := stderrMessages[0]
		if len(first) > 100 {
			first = first[:100]
		}

		fmt.Printf("First stderr line: %s\n", first)
	}
}
