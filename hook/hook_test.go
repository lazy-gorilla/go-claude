package hook

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/samber/lo"
)

func TestSyncOutputMarshalKeys(t *testing.T) {
	out := &SyncHookJSONOutput{
		Continue: lo.ToPtr(false),
		Decision: "block",
		Reason:   "nope",
		HookSpecificOutput: &PreToolUseHookSpecificOutput{
			HookEventName:      PreToolUse,
			PermissionDecision: PermissionDeny,
		},
	}

	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}

	if m["continue"] != false || m["decision"] != "block" || m["reason"] != "nope" {
		t.Fatalf("sync keys wrong: %s", b)
	}

	if _, present := m["suppressOutput"]; present {
		t.Fatalf("unset fields must be omitted: %s", b)
	}

	hso, ok := m["hookSpecificOutput"].(map[string]any)
	if !ok || hso["hookEventName"] != string(PreToolUse) || hso["permissionDecision"] != "deny" {
		t.Fatalf("hookSpecificOutput wrong: %s", b)
	}
}

func TestAsyncOutputMarshal(t *testing.T) {
	timeout := 30
	b, err := json.Marshal(&AsyncHookJSONOutput{AsyncTimeout: &timeout})
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any
	_ = json.Unmarshal(b, &m)

	if m["async"] != true || m["asyncTimeout"].(float64) != 30 {
		t.Fatalf("async output wrong: %s", b)
	}
}

// TestUserPromptSubmitOutputMarshal pins the UserPromptSubmit-specific output
// wire keys.
func TestUserPromptSubmitOutputMarshal(t *testing.T) {
	out := &SyncHookJSONOutput{
		HookSpecificOutput: &UserPromptSubmitHookSpecificOutput{
			HookEventName:     UserPromptSubmit,
			AdditionalContext: "extra",
		},
	}

	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}

	hso, ok := m["hookSpecificOutput"].(map[string]any)
	if !ok ||
		hso["hookEventName"] != string(UserPromptSubmit) ||
		hso["additionalContext"] != "extra" {
		t.Fatalf("hookSpecificOutput wrong: %s", b)
	}
}

func TestHookInputDecode(t *testing.T) {
	in := Input{
		HookEventName: string(PreToolUse),
		Raw:           json.RawMessage(`{"tool_name":"Bash","tool_input":{"command":"ls"}}`),
	}

	var payload struct {
		ToolName string `json:"tool_name"`
	}
	if err := in.Decode(&payload); err != nil {
		t.Fatal(err)
	}

	if payload.ToolName != "Bash" {
		t.Fatalf("decode wrong: %+v", payload)
	}
}

// base is the common fixture fragment carrying the InputBase fields (without
// the closing brace so per-event fields can be appended).
const base = `{"session_id":"s1","transcript_path":"/tmp/t.jsonl",` +
	`"cwd":"/work","permission_mode":"default"`

// checkBase asserts the shared InputBase fields decoded from the fixture.
func checkBase(t *testing.T, b InputBase) {
	t.Helper()

	if b.SessionID != "s1" || b.TranscriptPath != "/tmp/t.jsonl" || b.Cwd != "/work" {
		t.Fatalf("InputBase wrong: %+v", b)
	}

	if b.PermissionMode == nil || *b.PermissionMode != "default" {
		t.Fatalf("PermissionMode wrong: %v", b.PermissionMode)
	}
}

// TestTypedDecodesAllEvents routes a fixture for each of the ten events
// through Typed and checks the variant type plus its per-event fields.
func TestTypedDecodesAllEvents(t *testing.T) {
	tests := []struct {
		event Event
		raw   string
		check func(t *testing.T, p InputPayload)
	}{
		{
			event: PreToolUse,
			raw:   base + `,"tool_name":"Bash","tool_input":{"command":"ls"}}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*PreToolUseHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.ToolName != "Bash" || string(v.ToolInput) != `{"command":"ls"}` {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: PostToolUse,
			raw: base + `,"tool_name":"Bash","tool_input":{"command":"ls"},` +
				`"tool_response":{"stdout":"ok"}}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*PostToolUseHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.ToolName != "Bash" || string(v.ToolResponse) != `{"stdout":"ok"}` {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: PostToolUseFailure,
			raw: base + `,"tool_name":"Bash","tool_input":{"command":"ls"},` +
				`"tool_response":{"error":"boom"}}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*PostToolUseFailureHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.ToolName != "Bash" || string(v.ToolResponse) != `{"error":"boom"}` {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: UserPromptSubmit,
			raw:   base + `,"prompt":"hello"}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*UserPromptSubmitHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.Prompt != "hello" {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: Stop,
			raw:   base + `,"stop_hook_active":true}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*StopHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if !v.StopHookActive {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: SubagentStop,
			raw:   base + `,"stop_hook_active":true}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*SubagentStopHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if !v.StopHookActive {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: PreCompact,
			raw:   base + `,"trigger":"manual","custom_instructions":"keep tests"}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*PreCompactHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.Trigger != "manual" || v.CustomInstructions != "keep tests" {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: Notification,
			raw:   base + `,"message":"needs input","title":"Claude"}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*NotificationHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.Message != "needs input" || v.Title != "Claude" {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: SubagentStart,
			raw:   base + `,"agent_id":"a1","agent_type":"reviewer"}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*SubagentStartHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.AgentID != "a1" || v.AgentType != "reviewer" {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
		{
			event: PermissionRequest,
			raw: base + `,"tool_name":"Write","tool_input":{"file_path":"x"},` +
				`"permission_suggestions":[{"type":"addRules"}]}`,
			check: func(t *testing.T, p InputPayload) {
				v, ok := p.(*PermissionRequestHookInput)
				if !ok {
					t.Fatalf("type %T", p)
				}

				checkBase(t, v.InputBase)

				if v.ToolName != "Write" ||
					string(v.PermissionSuggestions) != `[{"type":"addRules"}]` {
					t.Fatalf("fields wrong: %+v", v)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.event), func(t *testing.T) {
			in := Input{
				HookEventName: string(tt.event),
				SessionID:     "s1",
				Raw:           json.RawMessage(tt.raw),
			}

			payload, err := in.Typed()
			if err != nil {
				t.Fatal(err)
			}

			tt.check(t, payload)
		})
	}
}

// TestTypedUnknownEvent confirms the sentinel error and that Raw stays usable
// through Decode after Typed declines.
func TestTypedUnknownEvent(t *testing.T) {
	in := Input{
		HookEventName: "SomeFutureEvent",
		Raw:           json.RawMessage(`{"session_id":"s1"}`),
	}

	payload, err := in.Typed()
	if payload != nil {
		t.Fatalf("expected nil payload, got %T", payload)
	}

	if !errors.Is(err, ErrUnknownHookEvent) {
		t.Fatalf("expected ErrUnknownHookEvent, got %v", err)
	}

	var fallback struct {
		SessionID string `json:"session_id"`
	}
	if err := in.Decode(&fallback); err != nil || fallback.SessionID != "s1" {
		t.Fatalf("Raw must stay usable: %v %+v", err, fallback)
	}
}

// TestTypedBadJSON confirms malformed payloads surface the unmarshal error
// rather than the unknown-event sentinel.
func TestTypedBadJSON(t *testing.T) {
	in := Input{
		HookEventName: string(PreToolUse),
		Raw:           json.RawMessage(`{`),
	}

	if _, err := in.Typed(); err == nil || errors.Is(err, ErrUnknownHookEvent) {
		t.Fatalf("expected unmarshal error, got %v", err)
	}
}

// TestMatchHelpers pins the matcher-builder outputs.
func TestMatchHelpers(t *testing.T) {
	tests := []struct {
		name  string
		got   *string
		want  string
		isNil bool
	}{
		{name: "all", got: MatchAll(), isNil: true},
		{name: "single", got: MatchTool("Bash"), want: "Bash"},
		{name: "joined", got: MatchTool("Write", "Edit"), want: "Write|Edit"},
		{name: "empty", got: MatchTool(), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.isNil {
				if tt.got != nil {
					t.Fatalf("want nil, got %q", *tt.got)
				}

				return
			}

			if tt.got == nil || *tt.got != tt.want {
				t.Fatalf("got %v, want %q", tt.got, tt.want)
			}
		})
	}
}
