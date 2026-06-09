package permission

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestPermissionUpdateToDict(t *testing.T) {
	content := "Bash(ls:*)"
	add := Update{
		Type:        UpdateAddRules,
		Rules:       []RuleValue{{ToolName: "Bash", RuleContent: &content}},
		Behavior:    BehaviorAllow,
		Destination: DestSession,
	}

	got := add.ToDict()
	if got["type"] != UpdateAddRules || got["behavior"] != BehaviorAllow || got["destination"] != DestSession {
		t.Fatalf("addRules dict wrong: %#v", got)
	}

	rules, ok := got["rules"].([]map[string]any)
	if !ok || len(rules) != 1 || rules[0]["toolName"] != "Bash" || rules[0]["ruleContent"] != content {
		t.Fatalf("rules wrong: %#v", got["rules"])
	}

	mode := Update{Type: UpdateSetMode, Mode: ModeAcceptEdits}
	gm := mode.ToDict()
	if gm["mode"] != ModeAcceptEdits {
		t.Fatalf("setMode dict wrong: %#v", gm)
	}

	if _, present := gm["rules"]; present {
		t.Fatal("setMode must not emit rules")
	}
}

func TestWireResponseAllow(t *testing.T) {
	orig := json.RawMessage(`{"path":"a"}`)

	out, err := WireResponse(&ResultAllow{}, orig)
	if err != nil {
		t.Fatal(err)
	}

	if out["behavior"] != "allow" {
		t.Fatalf("behavior wrong: %#v", out)
	}

	if !reflect.DeepEqual(out["updatedInput"], json.RawMessage(`{"path":"a"}`)) {
		t.Fatalf("updatedInput must fall back to original: %#v", out["updatedInput"])
	}

	if _, present := out["updatedPermissions"]; present {
		t.Fatal("no updatedPermissions expected when none set")
	}

	withPerms, _ := WireResponse(&ResultAllow{
		UpdatedInput:       json.RawMessage(`{"path":"b"}`),
		UpdatedPermissions: []Update{{Type: UpdateSetMode, Mode: ModePlan}},
	}, orig)
	if _, present := withPerms["updatedPermissions"]; !present {
		t.Fatal("updatedPermissions must be emitted when set")
	}
}

func TestWireResponseDeny(t *testing.T) {
	out, err := WireResponse(&ResultDeny{Message: "no", Interrupt: true}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if out["behavior"] != "deny" || out["message"] != "no" || out["interrupt"] != true {
		t.Fatalf("deny wire wrong: %#v", out)
	}

	noInt, _ := WireResponse(&ResultDeny{Message: "x"}, nil)
	if _, present := noInt["interrupt"]; present {
		t.Fatal("interrupt must be omitted when false")
	}
}
