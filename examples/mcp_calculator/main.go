// Command mcp_calculator ports the Python SDK examples/mcp_calculator.py: an
// in-process SDK MCP server exposing calculator tools, wired into a streaming
// client whose calculator tools are pre-approved.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// numberArgs is the {a, b} input shared by the binary calculator tools.
type numberArgs struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
}

// textResult builds a single-text-block ToolResult.
func textResult(text string) *claude.ToolResult {
	return &claude.ToolResult{
		Content: []any{map[string]any{"type": "text", "text": text}},
	}
}

// errorResult builds a single-text-block ToolResult flagged as an error.
func errorResult(text string) *claude.ToolResult {
	return &claude.ToolResult{
		Content: []any{map[string]any{"type": "text", "text": text}},
		IsError: true,
	}
}

// binaryArgsSchema is the JSON Schema for a two-number tool input.
var binaryArgsSchema = json.RawMessage(`{
  "type": "object",
  "properties": {"a": {"type": "number"}, "b": {"type": "number"}},
  "required": ["a", "b"]
}`)

// buildCalculator constructs the calculator SDK MCP server.
func buildCalculator() (*claude.McpSdkServerConfig, error) {
	add, err := claude.NewTool(
		"add",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a numberArgs
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			return textResult(fmt.Sprintf("%v + %v = %v", a.A, a.B, a.A+a.B)), nil
		},
		claude.WithToolDescription("Add two numbers"),
		claude.WithToolInputSchema(binaryArgsSchema),
	)
	if err != nil {
		return nil, err
	}

	subtract, err := claude.NewTool(
		"subtract",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a numberArgs
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			return textResult(fmt.Sprintf("%v - %v = %v", a.A, a.B, a.A-a.B)), nil
		},
		claude.WithToolDescription("Subtract one number from another"),
		claude.WithToolInputSchema(binaryArgsSchema),
	)
	if err != nil {
		return nil, err
	}

	multiply, err := claude.NewTool(
		"multiply",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a numberArgs
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			return textResult(fmt.Sprintf("%v * %v = %v", a.A, a.B, a.A*a.B)), nil
		},
		claude.WithToolDescription("Multiply two numbers"),
		claude.WithToolInputSchema(binaryArgsSchema),
	)
	if err != nil {
		return nil, err
	}

	divide, err := claude.NewTool(
		"divide",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a numberArgs
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			if a.B == 0 {
				return errorResult("Error: Division by zero is not allowed"), nil
			}

			return textResult(fmt.Sprintf("%v / %v = %v", a.A, a.B, a.A/a.B)), nil
		},
		claude.WithToolDescription("Divide one number by another"),
		claude.WithToolInputSchema(binaryArgsSchema),
	)
	if err != nil {
		return nil, err
	}

	sqrt, err := claude.NewTool(
		"sqrt",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a struct {
				N float64 `json:"n"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			if a.N < 0 {
				return errorResult(fmt.Sprintf("Error: Cannot take sqrt of negative number %v", a.N)), nil
			}

			return textResult(fmt.Sprintf("sqrt(%v) = %v", a.N, math.Sqrt(a.N))), nil
		},
		claude.WithToolDescription("Calculate square root"),
		claude.WithToolInputSchema(json.RawMessage(`{
  "type": "object",
  "properties": {"n": {"type": "number"}},
  "required": ["n"]
}`)),
	)
	if err != nil {
		return nil, err
	}

	power, err := claude.NewTool(
		"power",
		func(_ context.Context, raw json.RawMessage) (*claude.ToolResult, error) {
			var a struct {
				Base     float64 `json:"base"`
				Exponent float64 `json:"exponent"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}

			return textResult(fmt.Sprintf("%v^%v = %v", a.Base, a.Exponent, math.Pow(a.Base, a.Exponent))), nil
		},
		claude.WithToolDescription("Raise a number to a power"),
		claude.WithToolInputSchema(json.RawMessage(`{
  "type": "object",
  "properties": {"base": {"type": "number"}, "exponent": {"type": "number"}},
  "required": ["base", "exponent"]
}`)),
	)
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
