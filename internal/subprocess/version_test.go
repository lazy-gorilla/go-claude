package subprocess

import (
	"context"
	"errors"
	"testing"

	"github.com/lazy-gorilla/go-claude/sdkerr"
)

func TestCompareVersions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		a, b string
		want int
	}{
		{"2.0.0", "2.0.0", 0},
		{"1.9.9", "2.0.0", -1},
		{"2.1.0", "2.0.0", 1},
		{"2.0", "2.0.0", 0},
		{"2.0.1", "2.0", 1},
		{"10.0.0", "9.0.0", 1},
		{"2.1.169", "2.0.0", 1},
	}

	for _, tc := range cases {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckVersionNeverPanicsOnMissingBinary(t *testing.T) {
	t.Parallel()

	// A non-existent binary must be swallowed: the version probe is best-effort.
	_ = checkVersion(context.Background(), "/no/such/claude", false)
}

func TestCheckVersionParsesStub(t *testing.T) {
	t.Parallel()

	stub := writeStubCLI(t, "#!/bin/sh\necho '1.0.0 (Claude Code)'\n")
	// Below minimum — should log a warning but never panic or block.
	_ = checkVersion(context.Background(), stub, false)
}

func TestCheckVersionStrictMode(t *testing.T) {
	// A stub reporting a below-minimum version must error in strict mode and
	// stay silent (nil) in default mode.
	stub := writeStubCLI(t, "#!/bin/sh\necho 1.0.0\n")

	if err := checkVersion(context.Background(), stub, false); err != nil {
		t.Fatalf("default mode must not error: %v", err)
	}

	err := checkVersion(context.Background(), stub, true)

	var vm *sdkerr.VersionMismatchError
	if !errors.As(err, &vm) {
		t.Fatalf("strict mode = %v, want *VersionMismatchError", err)
	}

	if vm.Found != "1.0.0" || vm.Minimum != minimumClaudeCodeVersion {
		t.Fatalf("mismatch fields wrong: %+v", vm)
	}

	if !errors.Is(err, sdkerr.ErrClaudeSDK) {
		t.Fatal("VersionMismatchError must report through ErrClaudeSDK")
	}

	// Probe failure (missing binary) never blocks, even in strict mode.
	if err := checkVersion(context.Background(), "/no/such/claude", true); err != nil {
		t.Fatalf("probe failure must be swallowed in strict mode: %v", err)
	}
}
