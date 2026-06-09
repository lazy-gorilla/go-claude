// Command max_budget_usd ports the Python SDK examples/max_budget_usd.py:
// capping spend with max_budget_usd and observing the result subtype, including
// the error_max_budget_usd terminal status when the cap is exceeded.
package main

import (
	"context"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// runQuery runs one prompt with the given options and reports cost and status.
func runQuery(ctx context.Context, label, prompt string, opts ...claude.Option) error {
	fmt.Printf("=== %s ===\n", label)

	stream, err := claude.Query(ctx, prompt, opts...)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()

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
			if m.TotalCostUSD != nil {
				fmt.Printf("Total cost: $%.4f\n", *m.TotalCostUSD)
			}

			fmt.Printf("Status: %s\n", m.Subtype)

			if m.Subtype == "error_max_budget_usd" {
				fmt.Println("Budget limit exceeded!")
			}
		}
	}

	fmt.Println()

	return nil
}

func main() {
	ctx := context.Background()

	if err := runQuery(ctx, "Without Budget Limit", "What is 2 + 2?"); err != nil {
		log.Fatal(err)
	}

	if err := runQuery(
		ctx,
		"With Reasonable Budget ($0.10)",
		"What is 2 + 2?",
		claude.WithMaxBudgetUSD(0.10),
	); err != nil {
		log.Fatal(err)
	}

	if err := runQuery(
		ctx,
		"With Tight Budget ($0.0001)",
		"Read the README.md file and summarize it",
		claude.WithMaxBudgetUSD(0.0001),
	); err != nil {
		log.Fatal(err)
	}
}
