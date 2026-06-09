package transport

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/thanatorn/claude-agent-sdk-go/internal/errs"
)

func TestFindCLIOverrideExists(t *testing.T) {
	t.Parallel()

	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")

	got, err := findCLI(stub)
	if err != nil {
		t.Fatalf("findCLI(%q) error: %v", stub, err)
	}

	if got != stub {
		t.Fatalf("findCLI = %q, want %q", got, stub)
	}
}

func TestFindCLIOverrideMissing(t *testing.T) {
	t.Parallel()

	_, err := findCLI("/definitely/not/here/claude")

	var nf *ErrCLINotFound
	if !errors.As(err, &nf) {
		t.Fatalf("expected *ErrCLINotFound, got %T", err)
	}

	if nf.Path != "/definitely/not/here/claude" {
		t.Fatalf("ErrCLINotFound.Path = %q", nf.Path)
	}

	if !errors.Is(err, errs.ErrClaudeSDK) {
		t.Fatal("expected errs.ErrClaudeSDK")
	}
}

func TestFindCLIFromEnvVar(t *testing.T) {
	stub := writeStubCLI(t, "#!/bin/sh\nexit 0\n")
	t.Setenv("CLAUDE_CLI_PATH", stub)
	t.Setenv("PATH", "/nonexistent")

	got, err := findCLI("")
	if err != nil {
		t.Fatalf("findCLI error: %v", err)
	}

	if got != stub {
		t.Fatalf("findCLI = %q, want env stub %q", got, stub)
	}
}

func TestFindCLIAbsent(t *testing.T) {
	t.Setenv("CLAUDE_CLI_PATH", "")
	t.Setenv("PATH", filepath.Join(t.TempDir(), "empty"))
	t.Setenv("HOME", t.TempDir())

	_, err := findCLI("")

	var nf *ErrCLINotFound
	if !errors.As(err, &nf) {
		t.Fatalf("expected *ErrCLINotFound, got %T", err)
	}
}

func TestFileExists(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if fileExists(dir) {
		t.Fatal("fileExists returned true for a directory")
	}

	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !fileExists(file) {
		t.Fatal("fileExists returned false for a regular file")
	}
}

// writeStubCLI writes an executable stub script to a temp dir and returns its
// path.
func writeStubCLI(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	return path
}
