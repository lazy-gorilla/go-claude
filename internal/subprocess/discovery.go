package subprocess

import (
	"os"
	"os/exec"
	"path/filepath"
)

// cliNotFoundMessage mirrors the Python SDK's install guidance.
const cliNotFoundMessage = "Claude Code not found. Install with:\n" +
	"  npm install -g @anthropic-ai/claude-code\n" +
	"\nIf already installed locally, try:\n" +
	`  export PATH="$HOME/node_modules/.bin:$PATH"` + "\n" +
	"\nOr provide the path via Options:\n" +
	"  WithCLIPath(\"/path/to/claude\")"

// findCLI resolves the claude CLI executable. Resolution order: an explicit
// override (Options.CLIPath), the CLAUDE_CLI_PATH environment variable, the
// PATH via exec.LookPath, then the known per-user install locations. It returns
// *ErrCLINotFound when none resolve. The override and env values are returned
// verbatim (validated to exist as a file when given as an env value); a
// non-existent explicit override still surfaces as *ErrCLINotFound carrying the
// path.
func findCLI(override string) (string, error) {
	if override != "" {
		if fileExists(override) {
			return override, nil
		}

		return "", &ErrCLINotFound{Msg: "Claude Code not found at", Path: override}
	}

	if env := os.Getenv("CLAUDE_CLI_PATH"); env != "" && fileExists(env) {
		return env, nil
	}

	if path, err := exec.LookPath("claude"); err == nil {
		return path, nil
	}

	for _, loc := range knownLocations() {
		if fileExists(loc) {
			return loc, nil
		}
	}

	return "", &ErrCLINotFound{Msg: cliNotFoundMessage}
}

// knownLocations lists the per-user install paths probed after PATH, mirroring
// the Python SDK's _find_cli location list. Paths under an undiscoverable home
// directory are skipped.
func knownLocations() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return []string{"/usr/local/bin/claude"}
	}

	return []string{
		filepath.Join(home, ".npm-global", "bin", "claude"),
		"/usr/local/bin/claude",
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, "node_modules", ".bin", "claude"),
		filepath.Join(home, ".yarn", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
	}
}

// fileExists reports whether path names an existing regular (non-directory)
// file, matching the Python SDK's path.exists() and path.is_file() guard.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return !info.IsDir()
}
