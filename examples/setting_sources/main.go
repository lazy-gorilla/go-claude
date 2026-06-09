// Command setting_sources ports the Python SDK examples/setting_sources.py:
// controlling which filesystem settings layers the CLI loads (nil = all, empty
// = none, a subset list), observed through the init SystemMessage's available
// slash commands.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

// extractSlashCommands reads slash_commands from an init SystemMessage.
func extractSlashCommands(msg *claude.SystemMessage) []string {
	if msg.Subtype != "init" {
		return nil
	}

	var data struct {
		SlashCommands []string `json:"slash_commands"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		return nil
	}

	return data.SlashCommands
}

// hasCommit reports whether commit is among the available slash commands.
func hasCommit(commands []string) bool {
	for _, c := range commands {
		if c == "commit" {
			return true
		}
	}

	return false
}

// runWithSources runs one query and prints the available slash commands.
// sources nil means the CLI default (user, project, local); a non-nil (even
// empty) slice constrains the loaded layers.
func runWithSources(ctx context.Context, label string, sources []claude.SettingSource, set bool) error {
	fmt.Printf("=== %s ===\n", label)

	opts := []claude.Option{claude.WithCWD(".")}
	if set {
		opts = append(opts, claude.WithSettingSources(sources))
	}

	client, err := claude.NewClient(opts...)
	if err != nil {
		return err
	}

	if err := client.Connect(ctx); err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	stream, err := client.Query(ctx, "What is 2 + 2?")
	if err != nil {
		return err
	}

	for msg, err := range stream.Seq() {
		if err != nil {
			return err
		}

		sm, ok := msg.(*claude.SystemMessage)
		if !ok || sm.Subtype != "init" {
			continue
		}

		commands := extractSlashCommands(sm)
		fmt.Printf("Available slash commands: %v\n", commands)

		if hasCommit(commands) {
			fmt.Println("/commit is available")
		} else {
			fmt.Println("/commit is NOT available")
		}

		break
	}

	fmt.Println()

	return nil
}

func main() {
	ctx := context.Background()

	if err := runWithSources(ctx, "Default Behavior (nil)", nil, false); err != nil {
		log.Fatal(err)
	}

	if err := runWithSources(ctx, "Disable All Sources ([])", []claude.SettingSource{}, true); err != nil {
		log.Fatal(err)
	}

	if err := runWithSources(ctx, "User Settings Only", []claude.SettingSource{claude.SourceUser}, true); err != nil {
		log.Fatal(err)
	}

	if err := runWithSources(
		ctx,
		"Project + User Settings",
		[]claude.SettingSource{claude.SourceUser, claude.SourceProject},
		true,
	); err != nil {
		log.Fatal(err)
	}
}
