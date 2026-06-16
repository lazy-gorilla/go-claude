package control

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/lazy-gorilla/go-claude/permission"
)

func TestPermissionWireResponseAllow(t *testing.T) {
	orig := json.RawMessage(`{"path":"a"}`)

	out, err := permissionWireResponse(&permission.ResultAllow{}, orig)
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

	withPerms, _ := permissionWireResponse(&permission.ResultAllow{
		UpdatedInput:       json.RawMessage(`{"path":"b"}`),
		UpdatedPermissions: []permission.Update{{Type: permission.UpdateSetMode, Mode: permission.ModePlan}},
	}, orig)
	if _, present := withPerms["updatedPermissions"]; !present {
		t.Fatal("updatedPermissions must be emitted when set")
	}
}

func TestPermissionWireResponseDeny(t *testing.T) {
	out, err := permissionWireResponse(&permission.ResultDeny{Message: "no", Interrupt: true}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if out["behavior"] != "deny" || out["message"] != "no" || out["interrupt"] != true {
		t.Fatalf("deny wire wrong: %#v", out)
	}

	noInt, _ := permissionWireResponse(&permission.ResultDeny{Message: "x"}, nil)
	if _, present := noInt["interrupt"]; present {
		t.Fatal("interrupt must be omitted when false")
	}
}
