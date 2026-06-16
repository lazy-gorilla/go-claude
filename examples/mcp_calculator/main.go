// Command mcp_calculator ports the Python SDK examples/mcp_calculator.py: an
// in-process SDK MCP server exposing calculator tools, wired into a streaming
// client whose calculator tools are pre-approved.
package main

import (
	"context"
	"fmt"
	"log"
	"math"

	claude "github.com/lazy-gorilla/go-claude"
)

// numberArgs is the {a, b} input shared by the binary calculator tools. The
// JSON Schema each tool advertises is derived from this struct by NewToolFor.
type numberArgs struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
}

// buildCalculator constructs the calculator SDK MCP server. Every tool is
// declared with NewToolFor: the schema comes from the args struct and the
// handler receives typed args — no hand-written schema strings, no manual
// unmarshaling.
func buildCalculator() (*claude.McpSdkServerConfig, error) {
	add, err := claude.NewToolFor("add", "Add two numbers",
		func(_ context.Context, a numberArgs) (*claude.ToolResult, error) {
			return claude.TextResult(fmt.Sprintf("%v + %v = %v", a.A, a.B, a.A+a.B)), nil
		})
	if err != nil {
		return nil, err
	}

	subtract, err := claude.NewToolFor("subtract", "Subtract one number from another",
		func(_ context.Context, a numberArgs) (*claude.ToolResult, error) {
			return claude.TextResult(fmt.Sprintf("%v - %v = %v", a.A, a.B, a.A-a.B)), nil
		})
	if err != nil {
		return nil, err
	}

	multiply, err := claude.NewToolFor("multiply", "Multiply two numbers",
		func(_ context.Context, a numberArgs) (*claude.ToolResult, error) {
			return claude.TextResult(fmt.Sprintf("%v * %v = %v", a.A, a.B, a.A*a.B)), nil
		})
	if err != nil {
		return nil, err
	}

	divide, err := claude.NewToolFor("divide", "Divide one number by another",
		func(_ context.Context, a numberArgs) (*claude.ToolResult, error) {
			if a.B == 0 {
				return claude.ErrorResult("Error: Division by zero is not allowed"), nil
			}

			return claude.TextResult(fmt.Sprintf("%v / %v = %v", a.A, a.B, a.A/a.B)), nil
		})
	if err != nil {
		return nil, err
	}

	type sqrtArgs struct {
		N float64 `json:"n"`
	}

	sqrt, err := claude.NewToolFor("sqrt", "Calculate square root",
		func(_ context.Context, a sqrtArgs) (*claude.ToolResult, error) {
			if a.N < 0 {
				return claude.ErrorResult(fmt.Sprintf("Error: Cannot take sqrt of negative number %v", a.N)), nil
			}

			return claude.TextResult(fmt.Sprintf("sqrt(%v) = %v", a.N, math.Sqrt(a.N))), nil
		})
	if err != nil {
		return nil, err
	}

	type powerArgs struct {
		Base     float64 `json:"base"`
		Exponent float64 `json:"exponent"`
	}

	power, err := claude.NewToolFor("power", "Raise a number to a power",
		func(_ context.Context, a powerArgs) (*claude.ToolResult, error) {
			return claude.TextResult(fmt.Sprintf("%v^%v = %v", a.Base, a.Exponent, math.Pow(a.Base, a.Exponent))), nil
		})
	if err != nil {
		return nil, err
	}

	return claude.CreateSdkMcpServer(
		"calculator",
		"2.0.0",
		[]*claude.SdkMcpTool{add, subtract, multiply, divide, sqrt, power},
	), nil
}

// displayMessage prints user/assistant/tool/result frames compactly.
func displayMessage(msg claude.Message) {
	switch m := msg.(type) {
	case *claude.AssistantMessage:
		for _, block := range m.Content {
			switch b := block.(type) {
			case *claude.TextBlock:
				fmt.Printf("Claude: %s\n", b.Text)
			case *claude.ToolUseBlock:
				fmt.Printf("Using tool: %s\n", b.Name)
				fmt.Printf("  Input: %s\n", string(b.Input))
			}
		}
	case *claude.ResultMessage:
		fmt.Println("Result ended")

		if m.TotalCostUSD != nil {
			fmt.Printf("Cost: $%.6f\n", *m.TotalCostUSD)
		}
	}
}

func main() {
	ctx := context.Background()

	calculator, err := buildCalculator()
	if err != nil {
		log.Fatal(err)
	}

	prompts := []string{
		"List your tools",
		"Calculate 15 + 27",
		"What is 100 divided by 7?",
		"Calculate the square root of 144",
		"What is 2 raised to the power of 8?",
		"Calculate (12 + 8) * 3 - 10",
	}

	for _, prompt := range prompts {
		fmt.Printf("\n%s\nPrompt: %s\n%s\n",
			"==================================================",
			prompt,
			"==================================================")

		client, err := claude.NewClient(
			claude.WithMCPServers(map[string]claude.McpServerConfig{"calc": calculator}),
			claude.WithAllowedTools(
				"mcp__calc__add",
				"mcp__calc__subtract",
				"mcp__calc__multiply",
				"mcp__calc__divide",
				"mcp__calc__sqrt",
				"mcp__calc__power",
			),
		)
		if err != nil {
			log.Fatal(err)
		}

		if err := client.Connect(ctx); err != nil {
			log.Fatal(err)
		}

		stream, err := client.Query(ctx, prompt)
		if err != nil {
			_ = client.Close()

			log.Fatal(err)
		}

		for msg, err := range stream.Seq() {
			if err != nil {
				_ = client.Close()

				log.Fatal(err)
			}

			displayMessage(msg)
		}

		_ = client.Close()
	}
}
