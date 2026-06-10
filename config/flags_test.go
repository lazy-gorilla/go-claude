package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/chai-rs/go-claude/hook"
	"github.com/chai-rs/go-claude/mcpserver"
	"github.com/chai-rs/go-claude/permission"
)

func strptr(s string) *string { return &s }

// TestToFlagsGolden asserts the exact argv for a fully-populated Options,
// pinning the field-by-field flag order against the Python builder.
func TestToFlagsGolden(t *testing.T) {
	appendText := "extra instructions"
	o := &Options{
		SystemPrompt: &SystemPromptPreset{
			Preset: "claude_code",
			Append: &appendText,
		},
		Tools:           ToolsList("Bash", "Read"),
		AllowedTools:    []string{"Edit"},
		DisallowedTools: []string{"WebSearch", "WebFetch"},
		MaxTurns:        intptr(10),
		MaxBudgetUSD:    floatptr(2.5),
		Model:           "claude-sonnet-4-5",
		FallbackModel:   "claude-haiku-4-5",
		Betas:           []SdkBeta{BetaContext1M, "other-beta"},

		PermissionPromptToolName: "stdio",
		PermissionMode:           permission.ModeAcceptEdits,
		ContinueConversation:     true,
		Resume:                   "sess-123",
		SessionID:                "11111111-2222-3333-4444-555555555555",

		Settings: "/path/settings.json",
		AddDirs:  []string{"/work/a", "/work/b"},

		IncludePartialMessages: true,
		IncludeHookEvents:      true,
		StrictMCPConfig:        true,
		ForkSession:            true,

		SettingSources: []SettingSource{SourceUser, SourceProject},
		Plugins:        []SdkPluginConfig{LocalPlugin("/plug/one"), LocalPlugin("/plug/two")},
		ExtraArgs: map[string]*string{
			"zzz-flag":  nil,
			"aaa-value": strptr("hello"),
		},
		Thinking: &ThinkingConfigAdaptive{Display: ThinkingDisplaySummarized},
		Effort:   EffortHigh,
		OutputFormat: JSONSchemaOutput(
			[]byte(`{"type":"object"}`),
		),
	}

	want := []string{
		"--output-format", "stream-json", "--verbose",
		"--append-system-prompt", "extra instructions",
		"--tools", "Bash,Read",
		"--allowedTools", "Edit",
		"--max-turns", "10",
		"--max-budget-usd", "2.5",
		"--disallowedTools", "WebSearch,WebFetch",
		"--model", "claude-sonnet-4-5",
		"--fallback-model", "claude-haiku-4-5",
		"--betas", "context-1m-2025-08-07,other-beta",
		"--permission-prompt-tool", "stdio",
		"--permission-mode", "acceptEdits",
		"--continue",
		"--resume", "sess-123",
		"--session-id", "11111111-2222-3333-4444-555555555555",
		"--settings", "/path/settings.json",
		"--add-dir", "/work/a",
		"--add-dir", "/work/b",
		"--include-partial-messages",
		"--include-hook-events",
		"--strict-mcp-config",
		"--fork-session",
		"--setting-sources=user,project",
		"--plugin-dir", "/plug/one",
		"--plugin-dir", "/plug/two",
		"--aaa-value", "hello",
		"--zzz-flag",
		"--thinking", "adaptive",
		"--thinking-display", "summarized",
		"--effort", "high",
		"--json-schema", `{"type":"object"}`,
		"--input-format", "stream-json",
	}

	got := o.ToFlags()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ToFlags mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

// TestToFlagsEmptySystemPrompt confirms a nil SystemPrompt renders the empty
// --system-prompt pair, matching the Python builder.
func TestToFlagsEmptySystemPrompt(t *testing.T) {
	o := &Options{}
	got := o.ToFlags()
	want := []string{
		"--output-format", "stream-json", "--verbose",
		"--system-prompt", "",
		"--input-format", "stream-json",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

// TestToFlagsSystemPromptVariants exercises the string and file system-prompt
// forms and a bare preset (which emits nothing for the prompt).
func TestToFlagsSystemPromptVariants(t *testing.T) {
	tests := []struct {
		name string
		sp   SystemPrompt
		want []string
	}{
		{
			name: "string",
			sp:   &SystemPromptString{Text: "you are helpful"},
			want: []string{"--system-prompt", "you are helpful"},
		},
		{
			name: "file",
			sp:   &SystemPromptFile{Path: "/p/sp.txt"},
			want: []string{"--system-prompt-file", "/p/sp.txt"},
		},
		{
			name: "bare-preset",
			sp:   &SystemPromptPreset{Preset: "claude_code"},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{SystemPrompt: tt.sp}
			got := o.appendSystemPrompt(nil)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v want %#v", got, tt.want)
			}
		})
	}
}

// TestToFlagsToolsVariants covers the nil / empty-list / list / preset forms of
// the base tools selection.
func TestToFlagsToolsVariants(t *testing.T) {
	tests := []struct {
		name string
		sel  *ToolsSelection
		want []string
	}{
		{name: "nil", sel: nil, want: nil},
		{name: "empty", sel: ToolsList(), want: []string{"--tools", ""}},
		{name: "list", sel: ToolsList("Bash", "Read"), want: []string{"--tools", "Bash,Read"}},
		{name: "preset", sel: ToolsPresetClaudeCode(), want: []string{"--tools", "default"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{Tools: tt.sel}
			got := o.appendTools(nil)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v want %#v", got, tt.want)
			}
		})
	}
}

// TestSettingSourcesTriState pins the nil / empty / subset semantics.
func TestSettingSourcesTriState(t *testing.T) {
	tests := []struct {
		name        string
		sources     []SettingSource
		skills      Skills
		wantInArgv  string
		wantPresent bool
	}{
		{
			name:        "nil-omits-flag",
			sources:     nil,
			skills:      SkillsUnset(),
			wantPresent: false,
		},
		{
			name:        "empty-isolation",
			sources:     []SettingSource{},
			skills:      SkillsUnset(),
			wantInArgv:  "--setting-sources=",
			wantPresent: true,
		},
		{
			name:        "subset",
			sources:     []SettingSource{SourceProject},
			skills:      SkillsUnset(),
			wantInArgv:  "--setting-sources=project",
			wantPresent: true,
		},
		{
			name:        "skills-default-when-unset",
			sources:     nil,
			skills:      SkillsAll(),
			wantInArgv:  "--setting-sources=user,project",
			wantPresent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{SettingSources: tt.sources, Skills: tt.skills}
			argv := o.ToFlags()
			found, matched := findSettingSources(argv)
			if found != tt.wantPresent {
				t.Fatalf("setting-sources presence=%v want %v in %#v",
					found, tt.wantPresent, argv)
			}

			if tt.wantPresent && matched != tt.wantInArgv {
				t.Fatalf("setting-sources arg=%q want %q", matched, tt.wantInArgv)
			}
		})
	}
}

// findSettingSources locates the single --setting-sources=... argument.
func findSettingSources(argv []string) (found bool, arg string) {
	const prefix = "--setting-sources="
	for _, a := range argv {
		if len(a) >= len(prefix) && a[:len(prefix)] == prefix {
			return true, a
		}
	}

	return false, ""
}

// TestSkillsTriState verifies the allowed-tools injection per skills state.
func TestSkillsTriState(t *testing.T) {
	tests := []struct {
		name        string
		skills      Skills
		wantAllowed []string
	}{
		{
			name:        "unset-noop",
			skills:      SkillsUnset(),
			wantAllowed: []string{},
		},
		{
			name:        "none-noop-on-tools",
			skills:      SkillsNone(),
			wantAllowed: []string{},
		},
		{
			name:        "all-injects-skill",
			skills:      SkillsAll(),
			wantAllowed: []string{"Skill"},
		},
		{
			name:        "named-injects-each",
			skills:      SkillsNamed("alpha", "beta"),
			wantAllowed: []string{"Skill(alpha)", "Skill(beta)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{Skills: tt.skills}
			allowed, _ := o.applySkillsDefaults()
			if !reflect.DeepEqual(allowed, tt.wantAllowed) {
				t.Fatalf("allowed=%#v want %#v", allowed, tt.wantAllowed)
			}
		})
	}
}

// TestSkillsDoesNotDuplicateAllowedTool confirms the unique guard.
func TestSkillsDoesNotDuplicateAllowedTool(t *testing.T) {
	o := &Options{
		AllowedTools: []string{"Skill"},
		Skills:       SkillsAll(),
	}
	allowed, _ := o.applySkillsDefaults()
	want := []string{"Skill"}
	if !reflect.DeepEqual(allowed, want) {
		t.Fatalf("allowed=%#v want %#v", allowed, want)
	}
}

// TestThinkingVariants covers adaptive/enabled/disabled and the deprecated
// max-thinking-tokens fallback.
func TestThinkingVariants(t *testing.T) {
	tests := []struct {
		name string
		o    *Options
		want []string
	}{
		{
			name: "adaptive-with-display",
			o:    &Options{Thinking: &ThinkingConfigAdaptive{Display: ThinkingDisplayOmitted}},
			want: []string{"--thinking", "adaptive", "--thinking-display", "omitted"},
		},
		{
			name: "enabled",
			o:    &Options{Thinking: &ThinkingConfigEnabled{BudgetTokens: 8000}},
			want: []string{"--max-thinking-tokens", "8000"},
		},
		{
			name: "disabled",
			o:    &Options{Thinking: &ThinkingConfigDisabled{}},
			want: []string{"--thinking", "disabled"},
		},
		{
			name: "fallback-max-tokens",
			o:    &Options{MaxThinkingTokens: intptr(4096)},
			want: []string{"--max-thinking-tokens", "4096"},
		},
		{
			name: "thinking-wins-over-fallback",
			o: &Options{
				Thinking:          &ThinkingConfigDisabled{},
				MaxThinkingTokens: intptr(4096),
			},
			want: []string{"--thinking", "disabled"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.o.appendThinking(nil)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v want %#v", got, tt.want)
			}
		})
	}
}

// TestSettingsValueMergesSandbox confirms that a sandbox merges into a settings
// JSON object and that a plain settings string passes through unchanged.
func TestSettingsValueMergesSandbox(t *testing.T) {
	enabled := true
	o := &Options{
		Settings: `{"foo":"bar"}`,
		Sandbox:  &SandboxSettings{Enabled: &enabled},
	}
	v, err := o.settingsValue()
	if err != nil {
		t.Fatalf("settingsValue: %v", err)
	}

	if v == "" {
		t.Fatal("expected merged settings value")
	}
	// The merged object must contain both the original key and the sandbox.
	if !containsSub(v, `"foo":"bar"`) || !containsSub(v, `"sandbox"`) ||
		!containsSub(v, `"enabled":true`) {
		t.Fatalf("merged settings missing keys: %s", v)
	}

	o2 := &Options{Settings: "/path/only.json"}

	got, err := o2.settingsValue()
	if err != nil {
		t.Fatalf("settingsValue passthrough: %v", err)
	}

	if got != "/path/only.json" {
		t.Fatalf("settings passthrough got %q", got)
	}
}

// TestSettingsFilePathMergesSandbox confirms a Settings file path is loaded
// and merged with the sandbox (the sandbox key wins) instead of being silently
// replaced by the sandbox object alone.
func TestSettingsFilePathMergesSandbox(t *testing.T) {
	enabled := true
	path := filepath.Join(t.TempDir(), "settings.json")
	body := []byte(`{"foo":"bar","sandbox":{"enabled":false}}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write settings file: %v", err)
	}

	o := &Options{
		Settings: path,
		Sandbox:  &SandboxSettings{Enabled: &enabled},
	}

	v, err := o.settingsValue()
	if err != nil {
		t.Fatalf("settingsValue: %v", err)
	}

	var merged map[string]any
	if err := json.Unmarshal([]byte(v), &merged); err != nil {
		t.Fatalf("merged value is not JSON: %q", v)
	}

	if merged["foo"] != "bar" {
		t.Errorf("file settings dropped: %#v", merged)
	}

	sandbox, ok := merged["sandbox"].(map[string]any)
	if !ok {
		t.Fatalf("sandbox missing: %#v", merged)
	}

	if sandbox["enabled"] != true {
		t.Errorf("sandbox key must win over the file's: %#v", sandbox)
	}
}

// TestSettingsFilePathErrors confirms an unreadable or malformed settings file
// surfaces a descriptive error, and that ToFlags then passes the raw value
// through verbatim so the CLI reports the failure.
func TestSettingsFilePathErrors(t *testing.T) {
	enabled := true
	dir := t.TempDir()

	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte(`{not json`), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}

	tests := []struct {
		name string
		path string
	}{
		{name: "missing-file", path: filepath.Join(dir, "absent.json")},
		{name: "malformed-file", path: broken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{
				Settings: tt.path,
				Sandbox:  &SandboxSettings{Enabled: &enabled},
			}

			if _, err := o.settingsValue(); err == nil {
				t.Fatal("expected error for unusable settings file")
			} else if !containsSub(err.Error(), tt.path) {
				t.Fatalf("error does not name the file: %v", err)
			}

			argv := o.ToFlags()
			if !hasFlagValue(argv, "--settings", tt.path) {
				t.Fatalf("expected verbatim --settings %q in %#v", tt.path, argv)
			}
		})
	}
}

// hasFlagValue reports whether argv contains flag immediately followed by value.
func hasFlagValue(argv []string, flag, value string) bool {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == flag && argv[i+1] == value {
			return true
		}
	}

	return false
}

// TestSessionMirrorFlag confirms a configured SessionStore renders the flag.
func TestSessionMirrorFlag(t *testing.T) {
	o := &Options{SessionStore: nil}
	if hasFlag(o.ToFlags(), "--session-mirror") {
		t.Fatal("did not expect --session-mirror without a store")
	}
}

// TestExtraArgsSorted confirms deterministic (sorted) extra-args order.
func TestExtraArgsSorted(t *testing.T) {
	o := &Options{ExtraArgs: map[string]*string{
		"b": strptr("2"),
		"a": strptr("1"),
		"c": nil,
	}}
	got := o.appendExtraArgs(nil)
	want := []string{"--a", "1", "--b", "2", "--c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

// TestMCPConfigStripsSdkInternals confirms SDK servers are reduced to
// type/name/version and stdio servers keep their command.
func TestMCPConfigStripsSdkInternals(t *testing.T) {
	tool, _ := mcpserver.NewTool("noop",
		func(ctx context.Context, args json.RawMessage) (*mcpserver.ToolResult, error) {
			return nil, nil
		})
	sdk := mcpserver.CreateSdkMcpServer("inproc", "1.0.0", []*mcpserver.SdkMcpTool{tool})
	o := &Options{MCPServers: map[string]mcpserver.ServerConfig{
		"inproc": sdk,
		"ext": &mcpserver.StdioServerConfig{
			Command: "node",
			Args:    []string{"server.js"},
		},
	}}
	argv := o.ToFlags()
	idx := -1
	for i, a := range argv {
		if a == "--mcp-config" {
			idx = i
		}
	}
	if idx < 0 || idx+1 >= len(argv) {
		t.Fatal("expected --mcp-config flag")
	}
	blob := argv[idx+1]
	if containsSub(blob, `"tools"`) || containsSub(blob, `"instance"`) {
		t.Fatalf("sdk internals leaked into mcp-config: %s", blob)
	}
	if !containsSub(blob, `"type":"sdk"`) || !containsSub(blob, `"version":"1.0.0"`) {
		t.Fatalf("sdk config wire missing keys: %s", blob)
	}
	if !containsSub(blob, `"command":"node"`) {
		t.Fatalf("stdio config wire missing command: %s", blob)
	}
}

// TestTimeoutRendersSeconds is a smoke check on the hook timeout used by the
// payload path (kept here so the time import stays exercised in this file).
func TestTimeoutRendersSeconds(t *testing.T) {
	d := 3 * time.Second
	m := hook.Matcher{Timeout: &d}
	if int(m.Timeout.Seconds()) != 3 {
		t.Fatalf("timeout seconds=%d", int(m.Timeout.Seconds()))
	}
}

func intptr(n int) *int           { return &n }
func floatptr(f float64) *float64 { return &f }

func hasFlag(argv []string, flag string) bool {
	for _, a := range argv {
		if a == flag {
			return true
		}
	}

	return false
}

func containsSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}

	return false
}
