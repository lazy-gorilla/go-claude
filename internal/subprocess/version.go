package subprocess

import (
	"context"
	"log/slog"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lazy-gorilla/go-claude/sdkerr"
)

// sdkVersion is reported to the CLI via CLAUDE_AGENT_SDK_VERSION. It tracks the
// bundled-CLI version pin from the Python SDK's _cli_version.__cli_version__.
const sdkVersion = "2.1.169"

// minimumClaudeCodeVersion is the lowest CLI version the SDK supports. A lower
// version triggers a non-fatal warning (mirrors Python's
// MINIMUM_CLAUDE_CODE_VERSION).
const minimumClaudeCodeVersion = "2.0.0"

// versionCheckTimeout bounds the `claude -v` probe (mirrors Python's 2s).
const versionCheckTimeout = 2 * time.Second

// versionPattern extracts a leading semantic version from `claude -v` output.
var versionPattern = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)`)

// checkVersion runs `claude -v`, parses the version, and handles a
// below-minimum CLI according to strict: in default (non-strict) mode it emits
// a non-fatal slog.Warn, matching the Python SDK's best-effort behavior; in
// strict mode it returns a *sdkerr.VersionMismatchError. Probe failures
// (missing binary, timeout, unparseable output) are always swallowed — strict
// mode hardens the BELOW-MINIMUM verdict, not the probe, so flaky environments
// cannot block connect.
func checkVersion(ctx context.Context, cliPath string, strict bool) error {
	cctx, cancel := context.WithTimeout(ctx, versionCheckTimeout)
	defer cancel()

	out, err := exec.CommandContext(cctx, cliPath, "-v").Output()
	if err != nil {
		return nil
	}

	match := versionPattern.FindStringSubmatch(strings.TrimSpace(string(out)))
	if match == nil {
		return nil
	}

	if compareVersions(match[1], minimumClaudeCodeVersion) >= 0 {
		return nil
	}

	if strict {
		return &sdkerr.VersionMismatchError{
			Found:   match[1],
			Minimum: minimumClaudeCodeVersion,
			Path:    cliPath,
		}
	}

	slog.Warn(
		"claude code version is unsupported in the agent sdk; some features may not work",
		"version", match[1],
		"path", cliPath,
		"minimum", minimumClaudeCodeVersion,
	)

	return nil
}

// compareVersions compares two dotted numeric versions field by field,
// returning -1, 0, or 1. Non-numeric or missing fields compare as 0, matching
// the lexicographic-on-int-lists comparison the Python SDK performs.
func compareVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")

	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}

	for i := 0; i < n; i++ {
		va := versionField(pa, i)
		vb := versionField(pb, i)

		if va < vb {
			return -1
		}

		if va > vb {
			return 1
		}
	}

	return 0
}

// versionField returns the int value of the i-th dotted field, or 0 when absent
// or non-numeric.
func versionField(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}

	n, err := strconv.Atoi(parts[i])
	if err != nil {
		return 0
	}

	return n
}
