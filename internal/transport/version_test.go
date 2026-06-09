package transport

import (
	"context"
	"testing"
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
	checkVersion(context.Background(), "/no/such/claude")
}

func TestCheckVersionParsesStub(t *testing.T) {
	t.Parallel()

	stub := writeStubCLI(t, "#!/bin/sh\necho '1.0.0 (Claude Code)'\n")
	// Below minimum — should log a warning but never panic or block.
	checkVersion(context.Background(), stub)
}
