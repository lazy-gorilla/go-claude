// Package toolinput defines the input shapes of Claude Code's built-in
// tools, for decoding ToolUseBlock.Input, CanUseTool inputs, and hook
// tool_input payloads into plain structs instead of hand-rolled types.
//
// The shapes track the CLI best-effort: decode is lenient (unknown fields
// are ignored, absent fields stay zero), optional fields are pointers so
// absence is distinguishable from a zero value, and the raw JSON remains
// authoritative for tools — or fields — not modeled here. It is a
// self-contained vocabulary package (stdlib only).
package toolinput

// Bash is the input of the Bash tool (shell command execution).
// Timeout is in milliseconds.
type Bash struct {
	Command         string  `json:"command"`
	Timeout         *int    `json:"timeout,omitempty"`
	Description     *string `json:"description,omitempty"`
	RunInBackground *bool   `json:"run_in_background,omitempty"`
}

// Edit is the input of the Edit tool (exact string replacement in a file).
type Edit struct {
	FilePath   string `json:"file_path"`
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll *bool  `json:"replace_all,omitempty"`
}

// Write is the input of the Write tool (create or overwrite a file).
type Write struct {
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

// Read is the input of the Read tool (read a file, optionally a line range).
type Read struct {
	FilePath string `json:"file_path"`
	Offset   *int   `json:"offset,omitempty"`
	Limit    *int   `json:"limit,omitempty"`
}

// Glob is the input of the Glob tool (file-pattern matching).
type Glob struct {
	Pattern string  `json:"pattern"`
	Path    *string `json:"path,omitempty"`
}

// Grep is the input of the Grep tool (ripgrep-backed content search).
//
// The context and flag fields keep ripgrep's flag spellings as their wire
// keys ("-B", "-A", "-C", "-n", "-i") — the CLI emits them verbatim, dashes
// and all. OutputMode is "content", "files_with_matches", or "count".
type Grep struct {
	Pattern         string  `json:"pattern"`
	Path            *string `json:"path,omitempty"`
	Glob            *string `json:"glob,omitempty"`
	OutputMode      *string `json:"output_mode,omitempty"`
	Before          *int    `json:"-B,omitempty"` // lines of context before each match
	After           *int    `json:"-A,omitempty"` // lines of context after each match
	Context         *int    `json:"-C,omitempty"` // lines of context around each match
	LineNumbers     *bool   `json:"-n,omitempty"` // show line numbers
	CaseInsensitive *bool   `json:"-i,omitempty"` // case-insensitive matching
	Type            *string `json:"type,omitempty"`
	HeadLimit       *int    `json:"head_limit,omitempty"`
	Multiline       *bool   `json:"multiline,omitempty"`
}

// TodoWrite is the input of the TodoWrite tool (replace the task list).
type TodoWrite struct {
	Todos []Todo `json:"todos"`
}

// Todo is one task-list entry in a TodoWrite input. Status is "pending",
// "in_progress", or "completed"; ActiveForm is the present-continuous
// label shown while the task is in progress (camelCase on the wire).
type Todo struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm"`
}

// WebSearch is the input of the WebSearch tool.
type WebSearch struct {
	Query          string   `json:"query"`
	AllowedDomains []string `json:"allowed_domains,omitempty"`
	BlockedDomains []string `json:"blocked_domains,omitempty"`
}

// WebFetch is the input of the WebFetch tool (fetch a URL and analyze it
// with the given prompt).
type WebFetch struct {
	URL    string `json:"url"`
	Prompt string `json:"prompt"`
}

// NotebookEdit is the input of the NotebookEdit tool (edit a Jupyter
// notebook cell). EditMode is "replace", "insert", or "delete"; CellType
// is "code" or "markdown".
type NotebookEdit struct {
	NotebookPath string  `json:"notebook_path"`
	CellID       *string `json:"cell_id,omitempty"`
	NewSource    string  `json:"new_source"`
	CellType     *string `json:"cell_type,omitempty"`
	EditMode     *string `json:"edit_mode,omitempty"`
}

// Task is the input of the Task tool (spawn a subagent).
type Task struct {
	Description  string `json:"description"`
	Prompt       string `json:"prompt"`
	SubagentType string `json:"subagent_type"`
}

// ExitPlanMode is the input of the ExitPlanMode tool. Plan is the proposed
// plan presented to the user for approval (markdown).
type ExitPlanMode struct {
	Plan string `json:"plan"`
}
