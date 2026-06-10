package config

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
)

// ToFlags renders the Options into the exact CLI argv (excluding the executable
// path itself) that the Python SDK's SubprocessCLITransport._build_command
// produces. The fixed prefix --output-format stream-json --verbose and the
// fixed suffix --input-format stream-json bracket the option-derived flags, in
// the same order the Python builder emits them. Agents and Hooks are NOT
// rendered here — they ride on the initialize control request (see
// InitializePayload).
func (o *Options) ToFlags() []string {
	cmd := []string{"--output-format", "stream-json", "--verbose"}

	cmd = o.appendSystemPrompt(cmd)
	cmd = o.appendTools(cmd)

	allowed, sources := o.applySkillsDefaults()
	if len(allowed) > 0 {
		cmd = append(cmd, "--allowedTools", joinComma(allowed))
	}

	cmd = o.appendScalars(cmd)
	cmd = o.appendSettingsAndDirs(cmd)
	cmd = o.appendMCPConfig(cmd)
	cmd = o.appendBoolFlags(cmd)

	if sources != nil {
		cmd = append(cmd, "--setting-sources="+joinComma(sources))
	}

	cmd = o.appendPlugins(cmd)
	cmd = o.appendExtraArgs(cmd)
	cmd = o.appendThinking(cmd)

	if o.Effort != "" {
		cmd = append(cmd, "--effort", o.Effort)
	}

	cmd = o.appendOutputFormat(cmd)

	return append(cmd, "--input-format", "stream-json")
}

// appendSystemPrompt mirrors the system_prompt branch: nil renders an empty
// --system-prompt; a string renders --system-prompt <text>; a file renders
// --system-prompt-file; a preset with Append renders --append-system-prompt
// (a bare preset emits nothing — it is conveyed via initialize).
func (o *Options) appendSystemPrompt(cmd []string) []string {
	switch sp := o.SystemPrompt.(type) {
	case nil:
		return append(cmd, "--system-prompt", "")
	case *SystemPromptString:
		return append(cmd, "--system-prompt", sp.Text)
	case *SystemPromptFile:
		return append(cmd, "--system-prompt-file", sp.Path)
	case *SystemPromptPreset:
		if sp.Append != nil {
			return append(cmd, "--append-system-prompt", *sp.Append)
		}

		return cmd
	default:
		return cmd
	}
}

// appendTools mirrors the tools branch: nil omits the flag; an empty list
// renders --tools ""; a list renders the comma-joined names; the preset renders
// --tools default.
func (o *Options) appendTools(cmd []string) []string {
	if o.Tools == nil {
		return cmd
	}

	if o.Tools.IsPreset() {
		return append(cmd, "--tools", "default")
	}

	if len(o.Tools.Names()) == 0 {
		return append(cmd, "--tools", "")
	}

	return append(cmd, "--tools", joinComma(o.Tools.Names()))
}

// appendScalars renders the value-bearing scalar flags in the Python builder's
// order: max-turns, max-budget-usd, disallowedTools, model, fallback-model,
// betas, permission-prompt-tool, permission-mode, resume, session-id. Note
// continue is appended in this run too, between permission-mode and resume,
// matching the Python order.
func (o *Options) appendScalars(cmd []string) []string {
	if o.MaxTurns != nil && *o.MaxTurns != 0 {
		cmd = append(cmd, "--max-turns", strconv.Itoa(*o.MaxTurns))
	}

	if o.MaxBudgetUSD != nil {
		cmd = append(cmd, "--max-budget-usd", formatFloat(*o.MaxBudgetUSD))
	}

	if len(o.DisallowedTools) > 0 {
		cmd = append(cmd, "--disallowedTools", joinComma(o.DisallowedTools))
	}

	if o.Model != "" {
		cmd = append(cmd, "--model", o.Model)
	}

	if o.FallbackModel != "" {
		cmd = append(cmd, "--fallback-model", o.FallbackModel)
	}

	if len(o.Betas) > 0 {
		cmd = append(cmd, "--betas", joinComma(o.Betas))
	}

	if o.PermissionPromptToolName != "" {
		cmd = append(cmd, "--permission-prompt-tool", o.PermissionPromptToolName)
	}

	if o.PermissionMode != "" {
		cmd = append(cmd, "--permission-mode", o.PermissionMode)
	}

	if o.ContinueConversation {
		cmd = append(cmd, "--continue")
	}

	if o.Resume != "" {
		cmd = append(cmd, "--resume", o.Resume)
	}

	if o.SessionID != "" {
		cmd = append(cmd, "--session-id", o.SessionID)
	}

	return cmd
}

// appendSettingsAndDirs renders --settings (merging sandbox) then a repeated
// --add-dir per directory, matching the Python order. When the sandbox merge
// fails (unreadable or unparseable settings file) the raw Settings value is
// passed through verbatim so the CLI surfaces the failure — the user's
// settings must never be silently dropped.
func (o *Options) appendSettingsAndDirs(cmd []string) []string {
	v, err := o.settingsValue()
	if err != nil {
		v = o.Settings
	}

	if v != "" {
		cmd = append(cmd, "--settings", v)
	}

	for _, dir := range o.AddDirs {
		cmd = append(cmd, "--add-dir", dir)
	}

	return cmd
}

// appendMCPConfig renders --mcp-config from the configured servers. SDK servers
// are passed through as {type:"sdk", name, version} (no tools/instance), and
// external servers are passed verbatim, wrapped in {"mcpServers": {...}}.
func (o *Options) appendMCPConfig(cmd []string) []string {
	if len(o.MCPServers) == 0 {
		return cmd
	}

	servers := make(map[string]any, len(o.MCPServers))
	for name, cfg := range o.MCPServers {
		servers[name] = mcpServerToWire(cfg)
	}

	blob, err := json.Marshal(map[string]any{"mcpServers": servers})
	if err != nil {
		return cmd
	}

	return append(cmd, "--mcp-config", string(blob))
}

// appendBoolFlags renders the bare boolean flags in the Python builder's order:
// include-partial-messages, include-hook-events, strict-mcp-config,
// fork-session, session-mirror.
func (o *Options) appendBoolFlags(cmd []string) []string {
	if o.IncludePartialMessages {
		cmd = append(cmd, "--include-partial-messages")
	}

	if o.IncludeHookEvents {
		cmd = append(cmd, "--include-hook-events")
	}

	if o.StrictMCPConfig {
		cmd = append(cmd, "--strict-mcp-config")
	}

	if o.ForkSession {
		cmd = append(cmd, "--fork-session")
	}

	if o.SessionStore != nil {
		cmd = append(cmd, "--session-mirror")
	}

	return cmd
}

// appendPlugins renders a repeated --plugin-dir per local plugin.
func (o *Options) appendPlugins(cmd []string) []string {
	for _, p := range o.Plugins {
		cmd = append(cmd, "--plugin-dir", p.Path)
	}

	return cmd
}

// appendExtraArgs renders raw extra CLI flags. A nil value is a boolean flag;
// a non-nil value is --key <value>. Keys are sorted for deterministic argv
// (Go map iteration is unordered, unlike Python's insertion-ordered dict).
func (o *Options) appendExtraArgs(cmd []string) []string {
	if len(o.ExtraArgs) == 0 {
		return cmd
	}

	keys := make([]string, 0, len(o.ExtraArgs))
	for k := range o.ExtraArgs {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		v := o.ExtraArgs[k]
		if v == nil {
			cmd = append(cmd, "--"+k)
		} else {
			cmd = append(cmd, "--"+k, *v)
		}
	}

	return cmd
}

// appendThinking renders the thinking config, taking precedence over the
// deprecated MaxThinkingTokens. Adaptive -> --thinking adaptive; Enabled ->
// --max-thinking-tokens <n>; Disabled -> --thinking disabled; a non-empty
// Display on adaptive/enabled appends --thinking-display.
func (o *Options) appendThinking(cmd []string) []string {
	if o.Thinking != nil {
		switch t := o.Thinking.(type) {
		case *ThinkingConfigAdaptive:
			cmd = append(cmd, "--thinking", "adaptive")
			if t.Display != "" {
				cmd = append(cmd, "--thinking-display", t.Display)
			}
		case *ThinkingConfigEnabled:
			cmd = append(cmd, "--max-thinking-tokens", strconv.Itoa(t.BudgetTokens))
			if t.Display != "" {
				cmd = append(cmd, "--thinking-display", t.Display)
			}
		case *ThinkingConfigDisabled:
			cmd = append(cmd, "--thinking", "disabled")
		}

		return cmd
	}

	if o.MaxThinkingTokens != nil {
		cmd = append(cmd, "--max-thinking-tokens", strconv.Itoa(*o.MaxThinkingTokens))
	}

	return cmd
}

// appendOutputFormat renders --json-schema from a json_schema output format
// carrying a schema.
func (o *Options) appendOutputFormat(cmd []string) []string {
	if o.OutputFormat == nil || o.OutputFormat.Type != "json_schema" {
		return cmd
	}

	if len(o.OutputFormat.Schema) == 0 {
		return cmd
	}

	return append(cmd, "--json-schema", string(o.OutputFormat.Schema))
}

// applySkillsDefaults computes the effective allowed-tools and setting-sources
// for the skills feature, mirroring Python's _apply_skills_defaults: "all"
// injects the bare Skill tool; a named list injects Skill(name) per entry; and
// in either set case setting_sources defaults to {user, project} when unset.
// SkillsUnset is a no-op. It never mutates the Options.
func (o *Options) applySkillsDefaults() (allowed []string, sources []SettingSource) {
	allowed = append([]string{}, o.AllowedTools...)
	if o.SettingSources != nil {
		sources = append([]SettingSource{}, o.SettingSources...)
	}

	if !o.Skills.IsSet() {
		return allowed, sources
	}

	if o.Skills.IsAll() {
		allowed = appendUnique(allowed, "Skill")
	} else {
		for _, name := range o.Skills.Names() {
			allowed = appendUnique(allowed, "Skill("+name+")")
		}
	}

	if sources == nil {
		sources = []SettingSource{SourceUser, SourceProject}
	}

	return allowed, sources
}

// settingsValue mirrors _build_settings_value: when only Settings is set it is
// passed through verbatim; when Sandbox is set the sandbox is merged into the
// settings JSON object under "sandbox" (the sandbox key wins) and the merged
// JSON is returned. A Settings value that is not itself a JSON object is
// treated as a file path: the file's JSON object is loaded and merged. An
// unreadable or unparseable file is an error so the user's settings are never
// silently dropped.
func (o *Options) settingsValue() (string, error) {
	hasSettings := o.Settings != ""
	hasSandbox := o.Sandbox != nil

	if !hasSettings && !hasSandbox {
		return "", nil
	}

	if hasSettings && !hasSandbox {
		return o.Settings, nil
	}

	obj := map[string]any{}

	if hasSettings {
		var parsed map[string]any
		if json.Unmarshal([]byte(o.Settings), &parsed) == nil {
			if parsed != nil {
				obj = parsed
			}
		} else {
			loaded, err := loadSettingsFile(o.Settings)
			if err != nil {
				return "", err
			}

			obj = loaded
		}
	}

	obj["sandbox"] = o.Sandbox

	blob, err := json.Marshal(obj)
	if err != nil {
		return "", fmt.Errorf("marshal merged settings: %w", err)
	}

	return string(blob), nil
}

// loadSettingsFile reads the settings file referenced by Options.Settings for
// sandbox merging. The file must contain a JSON object.
func loadSettingsFile(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read settings file %q: %w", path, err)
	}

	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("parse settings file %q: %w", path, err)
	}

	if obj == nil {
		return nil, fmt.Errorf("parse settings file %q: not a JSON object", path)
	}

	return obj, nil
}
