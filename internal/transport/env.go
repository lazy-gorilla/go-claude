package transport

import (
	"os"
	"strings"

	"github.com/thanatorn/claude-agent-sdk-go/internal/config"
)

// entrypointValue identifies this SDK to the CLI via CLAUDE_CODE_ENTRYPOINT.
// The Python SDK reports "sdk-py"; this Go port reports "sdk-go".
const entrypointValue = "sdk-go"

// buildEnv assembles the subprocess environment, mirroring the Python SDK's
// connect() env construction. It starts from the inherited process environment
// with any CLAUDECODE entry stripped (so an SDK-spawned CLI does not believe it
// runs inside a Claude Code parent), sets CLAUDE_CODE_ENTRYPOINT=sdk-go and
// CLAUDE_AGENT_SDK_VERSION, then overlays Options.Env (which may override the
// entrypoint). CLAUDE_AGENT_SDK_VERSION is always the SDK's own pin and is set
// last so Options.Env cannot override it. When cwd is non-empty PWD is set, and
// when file checkpointing is enabled the corresponding flag env var is set.
func buildEnv(o *config.Options, cwd string) []string {
	env := map[string]string{}

	for _, kv := range os.Environ() {
		key, val, found := strings.Cut(kv, "=")
		if !found {
			continue
		}

		if key == "CLAUDECODE" {
			continue
		}

		env[key] = val
	}

	env["CLAUDE_CODE_ENTRYPOINT"] = entrypointValue

	for k, v := range o.Env {
		env[k] = v
	}

	env["CLAUDE_AGENT_SDK_VERSION"] = sdkVersion

	if o.EnableFileCheckpointing {
		env["CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING"] = "true"
	}

	if cwd != "" {
		env["PWD"] = cwd
	}

	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}

	return out
}
