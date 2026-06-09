package transport

import (
	"strings"
	"testing"

	"github.com/thanatorn/claude-agent-sdk-go/internal/config"
)

func envMap(pairs []string) map[string]string {
	m := map[string]string{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if ok {
			m[k] = v
		}
	}

	return m
}

func TestBuildEnvStripsClaudeCodeAndSetsEntrypoint(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("UNRELATED", "keep")

	env := envMap(buildEnv(&config.Options{}, ""))

	if _, ok := env["CLAUDECODE"]; ok {
		t.Fatal("CLAUDECODE should be stripped")
	}

	if env["UNRELATED"] != "keep" {
		t.Fatal("unrelated inherited env should pass through")
	}

	if env["CLAUDE_CODE_ENTRYPOINT"] != "sdk-go" {
		t.Fatalf("CLAUDE_CODE_ENTRYPOINT = %q, want sdk-go", env["CLAUDE_CODE_ENTRYPOINT"])
	}

	if env["CLAUDE_AGENT_SDK_VERSION"] != sdkVersion {
		t.Fatalf("CLAUDE_AGENT_SDK_VERSION = %q, want %q", env["CLAUDE_AGENT_SDK_VERSION"], sdkVersion)
	}
}

func TestBuildEnvOptionsOverrideEntrypointButNotVersion(t *testing.T) {
	o := &config.Options{
		Env: map[string]string{
			"CLAUDE_CODE_ENTRYPOINT":   "custom",
			"CLAUDE_AGENT_SDK_VERSION": "0.0.0",
		},
	}

	env := envMap(buildEnv(o, ""))

	if env["CLAUDE_CODE_ENTRYPOINT"] != "custom" {
		t.Fatalf("Options.Env should override entrypoint, got %q", env["CLAUDE_CODE_ENTRYPOINT"])
	}

	if env["CLAUDE_AGENT_SDK_VERSION"] != sdkVersion {
		t.Fatalf("SDK version must not be overridable, got %q", env["CLAUDE_AGENT_SDK_VERSION"])
	}
}

func TestBuildEnvSetsPWDAndCheckpointing(t *testing.T) {
	o := &config.Options{EnableFileCheckpointing: true}

	env := envMap(buildEnv(o, "/work/dir"))

	if env["PWD"] != "/work/dir" {
		t.Fatalf("PWD = %q, want /work/dir", env["PWD"])
	}

	if env["CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING"] != "true" {
		t.Fatal("file checkpointing env var not set")
	}
}

func TestBuildEnvNoCwdLeavesInheritedPWD(t *testing.T) {
	t.Setenv("PWD", "/inherited/pwd")

	env := envMap(buildEnv(&config.Options{}, ""))
	if env["PWD"] != "/inherited/pwd" {
		t.Fatalf("PWD = %q, want inherited /inherited/pwd when cwd is empty", env["PWD"])
	}
}
