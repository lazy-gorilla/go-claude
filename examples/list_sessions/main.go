// Command list_sessions prints the local Claude Code session history for a
// directory (default: the current working directory), reading
// ~/.claude/projects/<project_key>/*.jsonl. It needs no running CLI — it reads
// the transcripts the CLI already recorded.
package main

import (
	"fmt"
	"os"

	claude "github.com/thanatorn/claude-agent-sdk-go"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	sessions, err := claude.ListSessions(dir, nil, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "list sessions:", err)
		os.Exit(1)
	}

	fmt.Printf("%s -> project_key %s -> %d sessions\n\n",
		dir, claude.ProjectKeyForDirectory(dir), len(sessions))

	for _, s := range sessions {
		branch := ""
		if s.GitBranch != nil {
			branch = "  [" + *s.GitBranch + "]"
		}

		fmt.Printf("%s  %s%s\n", s.SessionID, s.Summary, branch)
	}

	if len(sessions) == 0 {
		return
	}

	newest := sessions[0].SessionID

	msgs, err := claude.GetSessionMessages(dir, newest, nil, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "get messages:", err)
		os.Exit(1)
	}

	fmt.Printf("\nnewest session %s has %d messages in its conversation chain\n", newest, len(msgs))
}
