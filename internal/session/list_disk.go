package session

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// defaultProjectsDir resolves the directory that holds the local Claude Code
// session transcripts: $CLAUDE_CONFIG_DIR/projects, or ~/.claude/projects when
// the env var is unset, matching the CLI.
func defaultProjectsDir() string {
	base := os.Getenv("CLAUDE_CONFIG_DIR")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = ""
		}

		base = filepath.Join(home, ".claude")
	}

	return filepath.Join(base, "projects")
}

// readLiteFromDisk builds the head/tail/size/mtime lite shape for a transcript
// file using stat plus bounded head and tail reads (no full JSONL parse).
func readLiteFromDisk(path string) (liteSessionFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return liteSessionFile{}, err
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return liteSessionFile{}, err
	}

	size := st.Size()
	mtime := st.ModTime().UnixMilli()

	headBuf := make([]byte, int(min64(size, litReadBufSize)))
	if _, err := io.ReadFull(f, headBuf); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return liteSessionFile{}, err
	}

	head := decodeReplace(headBuf)

	tail := head

	if size > litReadBufSize {
		tailBuf := make([]byte, litReadBufSize)
		if _, err := f.ReadAt(tailBuf, size-litReadBufSize); err != nil && !errors.Is(err, io.EOF) {
			return liteSessionFile{}, err
		}

		tail = decodeReplace(tailBuf)
	}

	return liteSessionFile{mtime: mtime, size: size, head: head, tail: tail}, nil
}

// ListSessions lists the local Claude Code session transcripts recorded for
// directory, newest first. It scans <projects>/<project_key>/*.jsonl using stat
// plus head/tail reads. A missing project directory yields an empty slice, not
// an error; sidechain and metadata-only transcripts are skipped.
func ListSessions(directory string, limit *int, offset int) ([]SDKSessionInfo, error) {
	dir := filepath.Join(defaultProjectsDir(), ProjectKeyForDirectory(directory))

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []SDKSessionInfo{}, nil
		}

		return nil, err
	}

	infos := []SDKSessionInfo{}

	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".jsonl") {
			continue
		}

		lite, rerr := readLiteFromDisk(filepath.Join(dir, de.Name()))
		if rerr != nil {
			continue
		}

		sessionID := strings.TrimSuffix(de.Name(), ".jsonl")
		if info := parseSessionInfoFromLite(sessionID, lite, directory); info != nil {
			infos = append(infos, *info)
		}
	}

	sort.SliceStable(infos, func(i, j int) bool {
		if infos[i].LastModified != infos[j].LastModified {
			return infos[i].LastModified > infos[j].LastModified
		}

		return infos[i].SessionID < infos[j].SessionID
	})

	return pageSessions(infos, limit, offset), nil
}

// GetSessionInfo reads metadata for a single local session transcript. It
// returns (nil, nil) when the transcript does not exist or is metadata-only.
func GetSessionInfo(directory, sessionID string) (*SDKSessionInfo, error) {
	path := filepath.Join(defaultProjectsDir(), ProjectKeyForDirectory(directory), sessionID+".jsonl")

	lite, err := readLiteFromDisk(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, err
	}

	return parseSessionInfoFromLite(sessionID, lite, directory), nil
}

// GetSessionMessages reads a local session transcript and returns its main
// conversation chain as user/assistant messages, applying offset/limit. A
// missing transcript yields an empty slice, not an error.
func GetSessionMessages(directory, sessionID string, limit *int, offset int) ([]Message, error) {
	path := filepath.Join(defaultProjectsDir(), ProjectKeyForDirectory(directory), sessionID+".jsonl")

	entries, err := readTranscriptEntries(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Message{}, nil
		}

		return nil, err
	}

	return entriesToSessionMessages(entries, limit, offset), nil
}

// readTranscriptEntries reads a JSONL transcript from disk into transcript
// entries, keeping only message types that carry a string uuid.
func readTranscriptEntries(path string) ([]transcriptEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	out := []transcriptEntry{}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var e transcriptEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil || e == nil {
			continue
		}

		t, _ := e["type"].(string)

		uuid, _ := e["uuid"].(string)
		if transcriptEntryTypes[t] && uuid != "" {
			out = append(out, e)
		}
	}

	return out, nil
}

// pageSessions applies Python's offset/limit slicing semantics to a session
// list (limit>0 -> [offset:offset+limit]; else offset>0 -> [offset:]). A
// negative offset (reachable via the exported API) is clamped to 0 — slicing
// with it would panic.
func pageSessions(infos []SDKSessionInfo, limit *int, offset int) []SDKSessionInfo {
	if offset < 0 {
		offset = 0
	}

	if limit != nil && *limit > 0 {
		if offset >= len(infos) {
			return []SDKSessionInfo{}
		}

		end := offset + *limit
		if end > len(infos) {
			end = len(infos)
		}

		return infos[offset:end]
	}

	if offset > 0 {
		if offset >= len(infos) {
			return []SDKSessionInfo{}
		}

		return infos[offset:]
	}

	return infos
}
