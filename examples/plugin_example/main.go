// Command plugin_example ports the Python SDK examples/plugin_example.py:
// loading a local plugin and verifying it appears in the init SystemMessage's
// plugins list.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

func main() {
	ctx := context.Background()

	pluginPath := filepath.Join("plugins", "demo-plugin")

	fmt.Println("=== Plugin Example ===")
	fmt.Printf("Loading plugin from: %s\n\n", pluginPath)

	stream, err := claude.Query(
		ctx,
		"Hello!",
		claude.WithPlugins(claude.LocalPlugin(pluginPath)),
		claude.WithMaxTurns(1),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = stream.Close() }()

	for msg, err := range stream.Seq() {
		if err != nil {
			log.Fatal(err)
		}

		sm, ok := msg.(*claude.SystemMessage)
		if !ok || sm.Subtype != "init" {
			continue
		}

		fmt.Println("System initialized!")
		printPlugins(sm.Data)
	}
}

// printPlugins reports the plugins listed in the init system-message data.
func printPlugins(data json.RawMessage) {
	var parsed struct {
		Plugins []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		fmt.Printf("Could not parse system message data: %v\n", err)

		return
	}

	if len(parsed.Plugins) == 0 {
		fmt.Println("Note: plugin was passed via CLI but did not appear in the system message.")

		return
	}

	fmt.Println("Plugins loaded:")

	for _, p := range parsed.Plugins {
		fmt.Printf("  - %s (path: %s)\n", p.Name, p.Path)
	}
}
