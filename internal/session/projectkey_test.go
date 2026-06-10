package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimpleHashGolden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"hello", "1n1e4y"},
		{"", "0"},
		{"/Users/chai", "q7srcz"},
	}
	for _, tc := range cases {
		if got := simpleHash(tc.in); got != tc.want {
			t.Errorf("simpleHash(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizePathGolden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"/Users/chai/Projects/claude-agent-sdk-go", "-Users-chai-Projects-claude-agent-sdk-go"},
		{"/home/user/My Project (2024)!", "-home-user-My-Project--2024--"},
	}
	for _, tc := range cases {
		if got := sanitizePath(tc.in); got != tc.want {
			t.Errorf("sanitizePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizePathLongTruncatesWithHash(t *testing.T) {
	t.Parallel()

	long := "/very/long/" + strings.Repeat("a", 250)

	got := sanitizePath(long)
	// Matches Python golden: 200-char prefix of the sanitized form + "-" + hash.
	want := "-very-long-" + strings.Repeat("a", 189) + "-xtcsnr"
	if got != want {
		t.Errorf("sanitizePath(long) = %q\nwant %q", got, want)
	}
}

func TestProjectKeyForDirectoryDeterministic(t *testing.T) {
	t.Parallel()

	a := ProjectKeyForDirectory("/tmp")
	b := ProjectKeyForDirectory("/tmp")
	if a != b {
		t.Errorf("ProjectKeyForDirectory not deterministic: %q vs %q", a, b)
	}

	if strings.ContainsAny(a, "/ ") {
		t.Errorf("project key %q contains illegal chars", a)
	}
}

func TestProjectKeyForNonexistentDirectoryAppliesAbsClean(t *testing.T) {
	t.Parallel()

	// EvalSymlinks fails for missing paths; abs+clean must still apply so
	// trailing-slash and relative spellings agree with the CLI's keys.
	withSlash := ProjectKeyForDirectory("/no/such/dir-xyz/")

	without := ProjectKeyForDirectory("/no/such/dir-xyz")
	if withSlash != without {
		t.Errorf("trailing slash changed key: %q vs %q", withSlash, without)
	}

	if want := "-no-such-dir-xyz"; without != want {
		t.Errorf("ProjectKeyForDirectory(/no/such/dir-xyz) = %q, want %q", without, want)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	rel := ProjectKeyForDirectory("no-such-rel-dir-xyz")

	abs := ProjectKeyForDirectory(filepath.Join(wd, "no-such-rel-dir-xyz"))
	if rel != abs {
		t.Errorf("relative nonexistent path not absolutized: %q vs %q", rel, abs)
	}
}

func TestValidateUUID(t *testing.T) {
	t.Parallel()

	valid := "550e8400-e29b-41d4-a716-446655440000"
	if validateUUID(valid) != valid {
		t.Errorf("validateUUID rejected a valid UUID")
	}

	if validateUUID("not-a-uuid") != "" {
		t.Errorf("validateUUID accepted an invalid UUID")
	}
}
