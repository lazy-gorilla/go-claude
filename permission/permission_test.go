package permission

import (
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
