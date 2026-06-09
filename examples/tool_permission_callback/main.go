// Command tool_permission_callback ports the Python SDK
// examples/tool_permission_callback.py: a can_use_tool callback that allows,
// denies, or rewrites tool inputs. Because can_use_tool requires streaming
// mode, it runs on a stateful Client.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// myPermissionCallback controls tool permissions by tool type and input.
func myPermissionCallback(
	_ context.Context,
	toolName string,
	input json.RawMessage,
	_ claude.ToolPermissionContext,
) (claude.PermissionResult, error) {
	fmt.Printf("\nTool Permission Request: %s\n", toolName)
	fmt.Printf("   Input: %s\n", string(input))

	switch toolName {
	case "Read", "Glob", "Grep":
		fmt.Printf("   Allowing %s (read-only)\n", toolName)

		return &claude.PermissionResultAllow{}, nil
	case "Write", "Edit", "MultiEdit":
		return decideWrite(input)
	case "Bash":
		return decideBash(input)
	default:
		fmt.Printf("   Unknown tool: %s — denying\n", toolName)

		return &claude.PermissionResultDeny{Message: "Unknown tool denied by policy"}, nil
	}
}

// decideWrite denies writes to system dirs and redirects unsafe paths.
func decideWrite(input json.RawMessage) (claude.PermissionResult, error) {
	var data map[string]any
	if err := json.Unmarshal(input, &data); err != nil {
		return nil, err
	}

	filePath, _ := data["file_path"].(string)

	if strings.HasPrefix(filePath, "/etc/") || strings.HasPrefix(filePath, "/usr/") {
		fmt.Printf("   Denying write to system directory: %s\n", filePath)

		return &claude.PermissionResultDeny{
			Message: fmt.Sprintf("Cannot write to system directory: %s", filePath),
		}, nil
	}

	if !strings.HasPrefix(filePath, "/tmp/") && !strings.HasPrefix(filePath, "./") {
		parts := strings.Split(filePath, "/")
		safePath := "./safe_output/" + parts[len(parts)-1]
		fmt.Printf("   Redirecting write from %s to %s\n", filePath, safePath)

		data["file_path"] = safePath

		updated, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}

		return &claude.PermissionResultAllow{UpdatedInput: updated}, nil
	}

	return &claude.PermissionResultAllow{}, nil
}

// decideBash denies dangerous commands and allows the rest.
func decideBash(input json.RawMessage) (claude.PermissionResult, error) {
	var data map[string]any
	if err := json.Unmarshal(input, &data); err != nil {
		return nil, err
	}

	command, _ := data["command"].(string)

	for _, dangerous := range []string{"rm -rf", "sudo", "chmod 777", "dd if=", "mkfs"} {
		if strings.Contains(command, dangerous) {
			fmt.Printf("   Denying dangerous command: %s\n", command)

			return &claude.PermissionResultDeny{
				Message: fmt.Sprintf("Dangerous command pattern detected: %s", dangerous),
			}, nil
		}
	}

	fmt.Printf("   Allowing bash command: %s\n", command)

	return &claude.PermissionResultAllow{}, nil
}

func main() {
	ctx := context.Background()

	client, err := claude.NewClient(
		claude.WithCanUseTool(myPermissionCallback),
		claude.WithPermissionMode(claude.ModeDefault),
		claude.WithCWD("."),
	)
	if err != nil {
		log.Fatal(err)
	}

	if err := client.Connect(ctx); err != nil {
		log.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	fmt.Println("Sending query to Claude...")

	stream, err := client.Query(
		ctx,
		"Please do the following:\n"+
			"1. List the files in the current directory\n"+
			"2. Create a simple hello.txt file\n"+
			"3. Run a bash command to show the date",
	)
	if err != nil {
		log.Fatal(err)
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Printf("\nClaude: %s\n", tb.Text)
				}
			}
		case *claude.ResultMessage:
			fmt.Println("\nTask completed!")
			fmt.Printf("   Duration: %dms\n", m.DurationMs)

			if m.TotalCostUSD != nil {
				fmt.Printf("   Cost: $%.4f\n", *m.TotalCostUSD)
			}
		}
	}
}
