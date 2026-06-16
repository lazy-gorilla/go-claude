package toolinput_test

import (
	"encoding/json"
	"fmt"

	"github.com/lazy-gorilla/go-claude/toolinput"
)

// A ToolUseBlock carries its arguments as raw JSON; when Name is "Bash",
// decode the Input bytes into toolinput.Bash to inspect the command without
// hand-rolling a struct. Optional fields are pointers and stay nil when the
// CLI omits them.
func ExampleBash() {
	input := json.RawMessage(`{"command":"go build ./...","timeout":120000,"description":"Build all packages"}`)

	var bash toolinput.Bash
	if err := json.Unmarshal(input, &bash); err != nil {
		fmt.Println("decode:", err)
		return
	}

	fmt.Println(bash.Command)
	fmt.Println(*bash.Timeout)
	fmt.Println(bash.RunInBackground == nil)
	// Output:
	// go build ./...
	// 120000
	// true
}
