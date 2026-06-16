package config

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/lazy-gorilla/go-claude/hook"
	"github.com/samber/lo"
)

// TestInitializePayloadEmpty confirms the minimal payload carries a null hooks
// field and no optional keys.
func TestInitializePayloadEmpty(t *testing.T) {
	o := &Options{}
	payload, registered := o.InitializePayload()

	if payload["subtype"] != "initialize" {
		t.Fatalf("subtype=%v", payload["subtype"])
	}

	if payload["hooks"] != nil {
		t.Fatalf("expected nil hooks, got %v", payload["hooks"])
	}

	if _, ok := payload["agents"]; ok {
		t.Fatal("did not expect agents key")
	}

	if _, ok := payload["skills"]; ok {
		t.Fatal("did not expect skills key")
	}

	if len(registered) != 0 {
		t.Fatalf("expected no registered hooks, got %d", len(registered))
	}
}

// TestInitializePayloadHooks asserts callback IDs are assigned sequentially and
// the matcher entries carry the expected keys.
func TestInitializePayloadHooks(t *testing.T) {
	cb := func(
		ctx context.Context,
		in hook.Input,
		toolUseID *string,
		hctx hook.Context,
	) (hook.JSONOutput, error) {
		return nil, nil
	}

	matcher := "Write|Edit"
	o := &Options{
		Hooks: map[hook.Event][]hook.Matcher{
			hook.PreToolUse: {
				{Matcher: &matcher, Hooks: []hook.Callback{cb, cb}},
			},
		},
	}

	payload, registered := o.InitializePayload()

	hooksField, ok := payload["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("hooks field type %T", payload["hooks"])
	}

	entries, ok := hooksField[string(hook.PreToolUse)].([]map[string]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("PreToolUse entries=%#v", hooksField[string(hook.PreToolUse)])
	}

	entry := entries[0]
	if entry["matcher"] != "Write|Edit" {
		t.Fatalf("matcher=%v", entry["matcher"])
	}

	ids, ok := entry["hookCallbackIds"].([]string)
	if !ok || !reflect.DeepEqual(ids, []string{"hook_0", "hook_1"}) {
		t.Fatalf("hookCallbackIds=%#v", entry["hookCallbackIds"])
	}

	if len(registered) != 2 ||
		registered[0].CallbackID != "hook_0" ||
		registered[1].CallbackID != "hook_1" {
		t.Fatalf("registered=%#v", registered)
	}
}

// TestInitializePayloadNilMatcher confirms a nil matcher renders an explicit
// JSON null (key present, value nil).
func TestInitializePayloadNilMatcher(t *testing.T) {
	cb := func(
		ctx context.Context,
		in hook.Input,
		toolUseID *string,
		hctx hook.Context,
	) (hook.JSONOutput, error) {
		return nil, nil
	}

	o := &Options{
		Hooks: map[hook.Event][]hook.Matcher{
			hook.Stop: {{Hooks: []hook.Callback{cb}}},
		},
	}

	payload, _ := o.InitializePayload()
	entries := payload["hooks"].(map[string]any)[string(hook.Stop)].([]map[string]any)
	v, present := entries[0]["matcher"]
	if !present || v != nil {
		t.Fatalf("expected present nil matcher, got present=%v v=%v", present, v)
	}
}

// TestInitializePayloadHookTimeout pins the timeout wire rendering: omitted
// when unset, fractional seconds when set so sub-second values survive.
func TestInitializePayloadHookTimeout(t *testing.T) {
	cb := func(
		ctx context.Context,
		in hook.Input,
		toolUseID *string,
		hctx hook.Context,
	) (hook.JSONOutput, error) {
		return nil, nil
	}

	tests := []struct {
		name        string
		timeout     *time.Duration
		wantPresent bool
		want        float64
	}{
		{name: "unset-omits", timeout: nil, wantPresent: false},
		{
			name:        "sub-second",
			timeout:     durptr(500 * time.Millisecond),
			wantPresent: true,
			want:        0.5,
		},
		{
			name:        "whole-seconds",
			timeout:     durptr(3 * time.Second),
			wantPresent: true,
			want:        3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{
				Hooks: map[hook.Event][]hook.Matcher{
					hook.PreToolUse: {
						{Hooks: []hook.Callback{cb}, Timeout: tt.timeout},
					},
				},
			}

			payload, _ := o.InitializePayload()
			entries := payload["hooks"].(map[string]any)[string(hook.PreToolUse)].([]map[string]any)

			v, present := entries[0]["timeout"]
			if present != tt.wantPresent {
				t.Fatalf("timeout present=%v want %v", present, tt.wantPresent)
			}

			if !tt.wantPresent {
				return
			}

			secs, ok := v.(float64)
			if !ok {
				t.Fatalf("timeout = %#v (%T), want float64 seconds", v, v)
			}

			if secs != tt.want {
				t.Errorf("timeout = %v, want %v", secs, tt.want)
			}
		})
	}
}

func durptr(d time.Duration) *time.Duration { return &d }

// TestInitializePayloadAgents confirms agent definitions are serialized with the
// camelCase wire keys, dropping unset fields.
func TestInitializePayloadAgents(t *testing.T) {
	o := &Options{
		Agents: map[string]AgentDefinition{
			"reviewer": {
				Description:     "reviews code",
				Prompt:          "You review.",
				Tools:           []string{"Read"},
				DisallowedTools: []string{"Bash"},
				Model:           lo.ToPtr("opus"),
				Memory:          AgentMemoryProject,
				MaxTurns:        lo.ToPtr(5),
			},
		},
	}

	payload, _ := o.InitializePayload()
	agents, ok := payload["agents"].(map[string]any)
	if !ok {
		t.Fatalf("agents type %T", payload["agents"])
	}

	def, ok := agents["reviewer"].(map[string]any)
	if !ok {
		t.Fatalf("reviewer type %T", agents["reviewer"])
	}

	if def["description"] != "reviews code" || def["prompt"] != "You review." {
		t.Fatalf("required fields missing: %#v", def)
	}

	if def["model"] != "opus" || def["memory"] != "project" || def["maxTurns"] != 5 {
		t.Fatalf("optional fields wrong: %#v", def)
	}

	if !reflect.DeepEqual(def["tools"], []string{"Read"}) ||
		!reflect.DeepEqual(def["disallowedTools"], []string{"Bash"}) {
		t.Fatalf("tool lists wrong: %#v", def)
	}

	// Unset pointer fields must be absent, not present-with-zero.
	for _, k := range []string{"skills", "initialPrompt", "background", "effort", "permissionMode"} {
		if _, present := def[k]; present {
			t.Fatalf("unexpected key %q in agent wire: %#v", k, def)
		}
	}
}

// TestInitializePayloadExcludeDynamicSections confirms the preset flag rides on
// the payload, and is absent for non-preset prompts.
func TestInitializePayloadExcludeDynamicSections(t *testing.T) {
	o := &Options{
		SystemPrompt: &SystemPromptPreset{
			Preset:                 "claude_code",
			ExcludeDynamicSections: lo.ToPtr(true),
		},
	}

	payload, _ := o.InitializePayload()
	if payload["excludeDynamicSections"] != true {
		t.Fatalf("excludeDynamicSections=%v", payload["excludeDynamicSections"])
	}

	o2 := &Options{SystemPrompt: &SystemPromptString{Text: "hi"}}
	payload2, _ := o2.InitializePayload()
	if _, present := payload2["excludeDynamicSections"]; present {
		t.Fatal("did not expect excludeDynamicSections for non-preset prompt")
	}
}

// TestInitializePayloadSkills confirms only an explicit list is sent; "all" and
// unset omit the field.
func TestInitializePayloadSkills(t *testing.T) {
	tests := []struct {
		name        string
		skills      Skills
		wantPresent bool
		wantValue   []string
	}{
		{name: "unset", skills: SkillsUnset(), wantPresent: false},
		{name: "all", skills: SkillsAll(), wantPresent: false},
		{name: "none", skills: SkillsNone(), wantPresent: true, wantValue: []string{}},
		{
			name:        "named",
			skills:      SkillsNamed("a", "b"),
			wantPresent: true,
			wantValue:   []string{"a", "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &Options{Skills: tt.skills}
			payload, _ := o.InitializePayload()
			v, present := payload["skills"]
			if present != tt.wantPresent {
				t.Fatalf("skills present=%v want %v", present, tt.wantPresent)
			}

			if tt.wantPresent && !reflect.DeepEqual(v, tt.wantValue) {
				t.Fatalf("skills=%#v want %#v", v, tt.wantValue)
			}
		})
	}
}
