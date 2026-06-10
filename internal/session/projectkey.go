package session

import (
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// maxSanitizedLength caps a single filesystem path component. Most filesystems
// limit components to 255 bytes; 200 leaves room for the hash suffix and
// separator. Paths longer than this are truncated and suffixed with a djb2
// hash so the same path yields the same key across runtimes.
const maxSanitizedLength = 200

const litReadBufSize = 65536

var (
	uuidRE = regexp.MustCompile(
		`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
	)
	// skipFirstPromptPattern matches auto-generated/system messages skipped
	// when looking for the first meaningful user prompt. (?s) makes . match
	// newlines, mirroring Python's [\s\S].
	skipFirstPromptPattern = regexp.MustCompile(
		`(?s)^(?:<local-command-stdout>|<session-start-hook>|<tick>|<goal>|` +
			`\[Request interrupted by user[^\]]*\]|` +
			`\s*<ide_opened_file>.*</ide_opened_file>\s*$|` +
			`\s*<ide_selection>.*</ide_selection>\s*$)`,
	)
	commandNameRE = regexp.MustCompile(`<command-name>(.*?)</command-name>`)
	sanitizeRE    = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

// validateUUID returns the string if it is a valid UUID, else "".
func validateUUID(maybeUUID string) string {
	if uuidRE.MatchString(maybeUUID) {
		return maybeUUID
	}

	return ""
}

// simpleHash is the 32-bit djb2-style integer hash rendered to base36 the CLI
// uses for directory naming. It is byte-exact with the Python/TS
// implementation: 32-bit signed coercion (JS `hash |= 0`), then abs, then
// JS Number.toString(36).
func simpleHash(s string) string {
	var h int64
	for _, ch := range s {
		h = (h << 5) - h + int64(ch)
		h &= 0xFFFFFFFF

		if h >= 0x80000000 {
			h -= 0x100000000
		}
	}

	if h < 0 {
		h = -h
	}

	if h == 0 {
		return "0"
	}

	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"

	var out []byte
	for h > 0 {
		out = append(out, digits[h%36])
		h /= 36
	}

	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}

	return string(out)
}

// sanitizePath makes a string safe for use as a directory name: every
// non-alphanumeric rune becomes a hyphen, and over-long results are truncated
// and suffixed with simpleHash. Truncation is by rune count to match Python's
// str slicing.
func sanitizePath(name string) string {
	sanitized := sanitizeRE.ReplaceAllString(name, "-")

	runes := []rune(sanitized)
	if len(runes) <= maxSanitizedLength {
		return sanitized
	}

	return string(runes[:maxSanitizedLength]) + "-" + simpleHash(name)
}

// canonicalizePath resolves a directory to its canonical form: EvalSymlinks
// (realpath), then absolute, then NFC normalization. When resolution fails
// (e.g. the path does not exist) abs+clean still apply — the CLI always
// canonicalizes that far, and skipping it would make "/x/" and "/x" (or a
// relative spelling) yield different project keys.
func canonicalizePath(d string) string {
	resolved, err := filepath.EvalSymlinks(d)
	if err != nil {
		abs, absErr := filepath.Abs(d)
		if absErr != nil {
			return norm.NFC.String(filepath.Clean(d))
		}

		return norm.NFC.String(abs)
	}

	abs, err := filepath.Abs(resolved)
	if err != nil {
		return norm.NFC.String(resolved)
	}

	return norm.NFC.String(abs)
}

// nfkc applies Unicode NFKC normalization (compatibility composition).
func nfkc(s string) string {
	return norm.NFKC.String(s)
}

// ProjectKeyForDirectory derives the Store project_key for a directory.
// An empty dir defaults to the current working directory ("."). It uses the
// same realpath + NFC normalization + djb2-hashed sanitization the CLI uses
// for project directory names, so keys match between local-disk transcripts
// and store-mirrored transcripts even on filesystems that decompose Unicode.
func ProjectKeyForDirectory(dir string) string {
	if dir == "" {
		dir = "."
	}

	return sanitizePath(canonicalizePath(dir))
}

// applySortLimitOffset sorts infos by LastModified descending and applies
// offset then limit, mirroring Python's _apply_sort_limit_offset guards
// (offset only applied when >0, limit only when >0).
func applySortLimitOffset(infos []SDKSessionInfo, limit *int, offset int) []SDKSessionInfo {
	sortByLastModifiedDesc(infos)

	if offset > 0 {
		if offset >= len(infos) {
			return []SDKSessionInfo{}
		}

		infos = infos[offset:]
	}

	if limit != nil && *limit > 0 && *limit < len(infos) {
		infos = infos[:*limit]
	}

	return infos
}

// firstLine returns the substring of s up to the first newline.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}

	return s
}
