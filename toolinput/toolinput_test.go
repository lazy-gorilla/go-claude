package toolinput

import (
	"encoding/json"
	"reflect"
	"testing"
)

func ptr[T any](v T) *T { return &v }

// roundTrip decodes raw into T, checks it against want, then re-encodes and
// decodes again so the json tags are exercised in both directions.
func roundTrip[T any](t *testing.T, raw string, want T) {
	t.Helper()

	var got T
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decode mismatch:\n got %+v\nwant %+v", got, want)
	}

	b, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	var again T
	if err := json.Unmarshal(b, &again); err != nil {
		t.Fatalf("re-decode: %v", err)
	}
	if !reflect.DeepEqual(again, want) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v\nwire %s", again, want, b)
	}
}

func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"Bash", func(t *testing.T) {
			roundTrip(t,
				`{"command":"go test ./toolinput/","timeout":120000,"description":"Run package tests","run_in_background":false}`,
				Bash{
					Command:         "go test ./toolinput/",
					Timeout:         ptr(120000),
					Description:     ptr("Run package tests"),
					RunInBackground: ptr(false),
				})
		}},
		{"Edit", func(t *testing.T) {
			roundTrip(t,
				`{"file_path":"/srv/app/main.go","old_string":"foo","new_string":"bar","replace_all":true}`,
				Edit{
					FilePath:   "/srv/app/main.go",
					OldString:  "foo",
					NewString:  "bar",
					ReplaceAll: ptr(true),
				})
		}},
		{"Write", func(t *testing.T) {
			roundTrip(t,
				`{"file_path":"/srv/app/notes.txt","content":"hello\n"}`,
				Write{FilePath: "/srv/app/notes.txt", Content: "hello\n"})
		}},
		{"Read", func(t *testing.T) {
			roundTrip(t,
				`{"file_path":"/srv/app/main.go","offset":100,"limit":50}`,
				Read{FilePath: "/srv/app/main.go", Offset: ptr(100), Limit: ptr(50)})
		}},
		{"Glob", func(t *testing.T) {
			roundTrip(t,
				`{"pattern":"**/*.go","path":"/srv/app"}`,
				Glob{Pattern: "**/*.go", Path: ptr("/srv/app")})
		}},
		{"Grep", func(t *testing.T) {
			roundTrip(t,
				`{"pattern":"TODO|FIXME","path":"/srv/app","glob":"*.go","output_mode":"content","-B":2,"-A":3,"-C":1,"-n":true,"-i":true,"type":"go","head_limit":100,"multiline":false}`,
				Grep{
					Pattern:         "TODO|FIXME",
					Path:            ptr("/srv/app"),
					Glob:            ptr("*.go"),
					OutputMode:      ptr("content"),
					Before:          ptr(2),
					After:           ptr(3),
					Context:         ptr(1),
					LineNumbers:     ptr(true),
					CaseInsensitive: ptr(true),
					Type:            ptr("go"),
					HeadLimit:       ptr(100),
					Multiline:       ptr(false),
				})
		}},
		{"TodoWrite", func(t *testing.T) {
			roundTrip(t,
				`{"todos":[{"content":"Write tests","status":"in_progress","activeForm":"Writing tests"},{"content":"Run gofmt","status":"pending","activeForm":"Running gofmt"}]}`,
				TodoWrite{Todos: []Todo{
					{Content: "Write tests", Status: "in_progress", ActiveForm: "Writing tests"},
					{Content: "Run gofmt", Status: "pending", ActiveForm: "Running gofmt"},
				}})
		}},
		{"WebSearch", func(t *testing.T) {
			roundTrip(t,
				`{"query":"go json omitempty pointer","allowed_domains":["go.dev"],"blocked_domains":["example.com"]}`,
				WebSearch{
					Query:          "go json omitempty pointer",
					AllowedDomains: []string{"go.dev"},
					BlockedDomains: []string{"example.com"},
				})
		}},
		{"WebFetch", func(t *testing.T) {
			roundTrip(t,
				`{"url":"https://go.dev/doc/","prompt":"Summarize the page"}`,
				WebFetch{URL: "https://go.dev/doc/", Prompt: "Summarize the page"})
		}},
		{"NotebookEdit", func(t *testing.T) {
			roundTrip(t,
				`{"notebook_path":"/srv/nb/analysis.ipynb","cell_id":"abc123","new_source":"print(1)","cell_type":"code","edit_mode":"replace"}`,
				NotebookEdit{
					NotebookPath: "/srv/nb/analysis.ipynb",
					CellID:       ptr("abc123"),
					NewSource:    "print(1)",
					CellType:     ptr("code"),
					EditMode:     ptr("replace"),
				})
		}},
		{"Task", func(t *testing.T) {
			roundTrip(t,
				`{"description":"Explore the repo","prompt":"List every package and its purpose","subagent_type":"Explore"}`,
				Task{
					Description:  "Explore the repo",
					Prompt:       "List every package and its purpose",
					SubagentType: "Explore",
				})
		}},
		{"ExitPlanMode", func(t *testing.T) {
			roundTrip(t,
				`{"plan":"1. Add the package\n2. Test it"}`,
				ExitPlanMode{Plan: "1. Add the package\n2. Test it"})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.run)
	}
}

// TestGrepDashKeys pins the wire keys of the ripgrep flag fields: the CLI
// emits them with leading dashes ("-B", "-n", ...), which encoding/json
// only honors via explicit tags.
func TestGrepDashKeys(t *testing.T) {
	in := Grep{
		Pattern:         "x",
		Before:          ptr(2),
		After:           ptr(3),
		Context:         ptr(1),
		LineNumbers:     ptr(true),
		CaseInsensitive: ptr(true),
	}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}

	wantKeys := map[string]any{"-B": float64(2), "-A": float64(3), "-C": float64(1), "-n": true, "-i": true}
	for k, v := range wantKeys {
		if m[k] != v {
			t.Errorf("key %q = %v, want %v (wire %s)", k, m[k], v, b)
		}
	}

	for _, k := range []string{"Before", "After", "Context", "LineNumbers", "CaseInsensitive"} {
		if _, present := m[k]; present {
			t.Errorf("Go field name %q leaked onto the wire: %s", k, b)
		}
	}
}

// TestOptionalsOmitted verifies unset pointer optionals stay off the wire.
func TestOptionalsOmitted(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want string
	}{
		{"Bash", Bash{Command: "ls"}, `{"command":"ls"}`},
		{"Grep", Grep{Pattern: "x"}, `{"pattern":"x"}`},
		{"Glob", Glob{Pattern: "*.go"}, `{"pattern":"*.go"}`},
		{"Read", Read{FilePath: "/etc/hosts"}, `{"file_path":"/etc/hosts"}`},
		{"WebSearch", WebSearch{Query: "q"}, `{"query":"q"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != tt.want {
				t.Fatalf("got %s, want %s", b, tt.want)
			}
		})
	}
}

// TestUnknownFieldLeniency verifies decode tolerates fields the package does
// not model — newer CLI versions must degrade, not fail.
func TestUnknownFieldLeniency(t *testing.T) {
	var bash Bash
	raw := `{"command":"ls","dangerouslyDisableSandbox":true,"future_field":{"nested":[1,2]}}`
	if err := json.Unmarshal([]byte(raw), &bash); err != nil {
		t.Fatalf("unknown fields must not fail decode: %v", err)
	}
	if bash.Command != "ls" {
		t.Fatalf("known field lost: %+v", bash)
	}

	var grep Grep
	raw = `{"pattern":"x","-F":true,"offset_unknown":7}`
	if err := json.Unmarshal([]byte(raw), &grep); err != nil {
		t.Fatalf("unknown fields must not fail decode: %v", err)
	}
	if grep.Pattern != "x" || grep.Before != nil {
		t.Fatalf("known fields wrong: %+v", grep)
	}
}
