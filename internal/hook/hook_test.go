package hook

import (
	"encoding/json"
	"testing"
)

func TestSyncOutputMarshalKeys(t *testing.T) {
	cont := false
	out := &SyncHookJSONOutput{
		Continue: &cont,
		Decision: "block",
		Reason:   "nope",
		HookSpecificOutput: &PreToolUseHookSpecificOutput{
			HookEventName:      PreToolUse,
			PermissionDecision: "deny",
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
	if !ok || hso["hookEventName"] != PreToolUse || hso["permissionDecision"] != "deny" {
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

func TestHookInputDecode(t *testing.T) {
	in := Input{
		HookEventName: PreToolUse,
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
