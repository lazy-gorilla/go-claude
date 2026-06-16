// Command hooks ports the Python SDK examples/hooks.py: lifecycle hooks wired
// through Options — a PreToolUse hook that blocks specific bash commands and a
// PreToolUse hook that allows or denies Write operations by file path.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	claude "github.com/lazy-gorilla/go-claude"
	"github.com/lazy-gorilla/go-claude/hook"
)

// checkBashCommand denies bash commands containing a forbidden pattern.
func checkBashCommand(
	_ context.Context,
	input claude.HookInput,
	_ *string,
	_ claude.HookContext,
) (claude.HookJSONOutput, error) {
	payload, err := input.Typed()
	if err != nil {
		return nil, err
	}

	pre, ok := payload.(*hook.PreToolUseHookInput)
	if !ok || pre.ToolName != "Bash" {
		return &claude.SyncHookJSONOutput{}, nil
	}

	var bash struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(pre.ToolInput, &bash); err != nil {
		return nil, err
	}

	for _, pattern := range []string{"foo.sh"} {
		if strings.Contains(bash.Command, pattern) {
			fmt.Printf("Blocked command: %s\n", bash.Command)

			return &claude.SyncHookJSONOutput{
				HookSpecificOutput: &claude.PreToolUseHookSpecificOutput{
					HookEventName:            claude.HookPreToolUse,
					PermissionDecision:       hook.PermissionDeny,
					PermissionDecisionReason: fmt.Sprintf("Command contains invalid pattern: %s", pattern),
				},
			}, nil
		}
	}

	return &claude.SyncHookJSONOutput{}, nil
}

// strictApprovalHook denies writes to files whose name contains "important"
// and explicitly approves everything else.
func strictApprovalHook(
	_ context.Context,
	input claude.HookInput,
	_ *string,
	_ claude.HookContext,
) (claude.HookJSONOutput, error) {
	payload, err := input.Typed()
	if err != nil {
		return nil, err
	}

	pre, ok := payload.(*hook.PreToolUseHookInput)
	if !ok {
		return &claude.SyncHookJSONOutput{}, nil
	}

	var write struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(pre.ToolInput, &write); err != nil {
		return nil, err
	}

	if pre.ToolName == "Write" &&
		strings.Contains(strings.ToLower(write.FilePath), "important") {
		fmt.Printf("Blocked Write to: %s\n", write.FilePath)

		return &claude.SyncHookJSONOutput{
			Reason:        "Writes to files containing 'important' are not allowed for safety",
			SystemMessage: "Write operation blocked by security policy",
			HookSpecificOutput: &claude.PreToolUseHookSpecificOutput{
				HookEventName:            claude.HookPreToolUse,
				PermissionDecision:       hook.PermissionDeny,
				PermissionDecisionReason: "Security policy blocks writes to important files",
			},
		}, nil
	}

	return &claude.SyncHookJSONOutput{
		Reason: "Tool use approved after security review",
		HookSpecificOutput: &claude.PreToolUseHookSpecificOutput{
			HookEventName:            claude.HookPreToolUse,
			PermissionDecision:       hook.PermissionAllow,
			PermissionDecisionReason: "Tool passed security checks",
		},
	}, nil
}

// displayMessage prints assistant text and the result terminator.
func displayMessage(msg claude.Message) {
	switch m := msg.(type) {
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

// runTurn sends one prompt on a client and drains the response.
func runTurn(ctx context.Context, client *claude.Client, prompt string) error {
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

	return nil
}

// examplePreToolUse blocks one bash command and allows another.
func examplePreToolUse(ctx context.Context) error {
	fmt.Println("=== PreToolUse Example ===")

	client, err := claude.NewClient(
		claude.WithAllowedTools("Bash"),
		claude.WithHooks(map[claude.HookEvent][]claude.HookMatcher{
			claude.HookPreToolUse: {
				{Matcher: hook.MatchTool("Bash"), Hooks: []claude.HookCallback{checkBashCommand}},
			},
		}),
	)
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("Test 1: a command the hook should block...")

	if err := runTurn(ctx, client, "Run the bash command: ./foo.sh --help"); err != nil {
		return err
	}

	fmt.Println("\nTest 2: a command the hook should allow...")

	return runTurn(ctx, client, "Run the bash command: echo 'Hello from hooks example!'")
}

// exampleDecisionFields exercises permissionDecision allow/deny on Write.
func exampleDecisionFields(ctx context.Context) error {
	fmt.Println("=== Permission Decision Example ===")

	client, err := claude.NewClient(
		claude.WithAllowedTools("Write", "Bash"),
		claude.WithModel("claude-sonnet-4-5-20250929"),
		claude.WithHooks(map[claude.HookEvent][]claude.HookMatcher{
			claude.HookPreToolUse: {
				{Matcher: hook.MatchTool("Write"), Hooks: []claude.HookCallback{strictApprovalHook}},
			},
		}),
	)
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	fmt.Println("Test 1: writing to important_config.txt (should be blocked)...")

	if err := runTurn(ctx, client, "Write the text 'test data' to a file called important_config.txt"); err != nil {
		return err
	}

	fmt.Println("\nTest 2: writing to regular_file.txt (should be approved)...")

	return runTurn(ctx, client, "Write the text 'test data' to a file called regular_file.txt")
}

func main() {
	ctx := context.Background()

	if err := examplePreToolUse(ctx); err != nil {
		log.Fatal(err)
	}

	if err := exampleDecisionFields(ctx); err != nil {
		log.Fatal(err)
	}
}
