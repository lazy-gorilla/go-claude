// Command agents ports the Python SDK examples/agents.py: defining and using
// custom subagents with specific tools, prompts, and models via Options.
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// strptr returns a pointer to s, for AgentDefinition.Model.
func strptr(s string) *string { return &s }

// printResponse drains a stream, printing assistant text and the final cost.
func printResponse(stream *claude.MessageStream) error {
	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Printf("Claude: %s\n", tb.Text)
				}
			}
		case *claude.ResultMessage:
			if m.TotalCostUSD != nil && *m.TotalCostUSD > 0 {
				fmt.Printf("\nCost: $%.4f\n", *m.TotalCostUSD)
			}
		}
	}

	return nil
}

// codeReviewerExample runs a single custom code-reviewer agent.
func codeReviewerExample(ctx context.Context) error {
	fmt.Println("=== Code Reviewer Agent Example ===")

	stream, err := claude.Query(
		ctx,
		"Use the code-reviewer agent to review the code in main.go",
		claude.WithAgents(map[string]claude.AgentDefinition{
			"code-reviewer": {
				Description: "Reviews code for best practices and potential issues",
				Prompt: "You are a code reviewer. Analyze code for bugs, performance " +
					"issues, security vulnerabilities, and adherence to best practices. " +
					"Provide constructive feedback.",
				Tools: []string{"Read", "Grep"},
				Model: strptr("sonnet"),
			},
		}),
	)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	return printResponse(stream)
}

// multipleAgentsExample registers two agents and constrains setting sources.
func multipleAgentsExample(ctx context.Context) error {
	fmt.Println("=== Multiple Agents Example ===")

	stream, err := claude.Query(
		ctx,
		"Use the analyzer agent to find all Go files in the examples/ directory",
		claude.WithAgents(map[string]claude.AgentDefinition{
			"analyzer": {
				Description: "Analyzes code structure and patterns",
				Prompt:      "You are a code analyzer. Examine code structure, patterns, and architecture.",
				Tools:       []string{"Read", "Grep", "Glob"},
			},
			"tester": {
				Description: "Creates and runs tests",
				Prompt:      "You are a testing expert. Write comprehensive tests and ensure code quality.",
				Tools:       []string{"Read", "Write", "Bash"},
				Model:       strptr("sonnet"),
			},
		}),
		claude.WithSettingSources([]claude.SettingSource{
			claude.SourceUser,
			claude.SourceProject,
		}),
	)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

	return printResponse(stream)
}

func main() {
	ctx := context.Background()

	if err := codeReviewerExample(ctx); err != nil {
		log.Fatal(err)
	}

	if err := multipleAgentsExample(ctx); err != nil {
		log.Fatal(err)
	}
}
