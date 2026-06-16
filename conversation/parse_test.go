package conversation

import (
	"errors"
	"testing"

	"github.com/lazy-gorilla/go-claude/sdkerr"
)

func TestParseAssistantBlocks(t *testing.T) {
	raw := []byte(`{
		"type":"assistant",
		"session_id":"s1",
		"uuid":"u1",
		"message":{"model":"claude-opus-4-5","content":[
			{"type":"text","text":"hi"},
			{"type":"thinking","thinking":"hmm","signature":"sig"},
			{"type":"tool_use","id":"t1","name":"Read","input":{"path":"x"}},
			{"type":"future_block","whatever":1}
		]}
	}`)

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	am, ok := msg.(*AssistantMessage)
	if !ok {
		t.Fatalf("want *AssistantMessage, got %T", msg)
	}

	if am.Model != "claude-opus-4-5" || am.SessionID != "s1" {
		t.Fatalf("envelope fields wrong: %+v", am)
	}

	if len(am.Content) != 4 {
		t.Fatalf("want 4 blocks, got %d", len(am.Content))
	}

	if tb, ok := am.Content[0].(*TextBlock); !ok || tb.Text != "hi" {
		t.Fatalf("block 0 not text: %#v", am.Content[0])
	}

	if tu, ok := am.Content[2].(*ToolUseBlock); !ok || tu.Name != "Read" {
		t.Fatalf("block 2 not tool_use: %#v", am.Content[2])
	}

	if rb, ok := am.Content[3].(*RawBlock); !ok || rb.Type != "future_block" {
		t.Fatalf("unknown block must become RawBlock, got %#v", am.Content[3])
	}
}

func TestParseUserStringAndArray(t *testing.T) {
	str := []byte(`{"type":"user","session_id":"s","message":{"content":"hello"}}`)
	msg, err := ParseMessage(str)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	um, ok := msg.(*UserMessage)
	if !ok || um.Text != "hello" || um.Content != nil {
		t.Fatalf("string user content wrong: %#v", msg)
	}

	arr := []byte(`{"type":"user","message":{"content":[{"type":"text","text":"yo"}]}}`)
	msg, err = ParseMessage(arr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	um = msg.(*UserMessage)
	if len(um.Content) != 1 || um.Text != "" {
		t.Fatalf("array user content wrong: %#v", um)
	}
}

func TestParseResultFullFields(t *testing.T) {
	// usage is snake_case; modelUsage values are a DIFFERENT camelCase shape —
	// this fixture pins both wire forms.
	raw := []byte(`{
		"type":"result","subtype":"success","duration_ms":1200,"duration_api_ms":900,
		"is_error":false,"num_turns":3,"session_id":"s1","total_cost_usd":0.0123,
		"result":"done",
		"usage":{"input_tokens":10,"output_tokens":20,"cache_read_input_tokens":5,"cache_creation_input_tokens":2},
		"modelUsage":{"claude-opus-4-8":{"inputTokens":10,"outputTokens":20,"cacheReadInputTokens":5,"cacheCreationInputTokens":2,"webSearchRequests":1,"costUSD":0.0123,"contextWindow":200000}},
		"permission_denials":[],"structured_output":{"ok":true}
	}`)

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rm, ok := msg.(*ResultMessage)
	if !ok {
		t.Fatalf("want *ResultMessage, got %T", msg)
	}

	if rm.Subtype != "success" || rm.DurationMs != 1200 || rm.NumTurns != 3 {
		t.Fatalf("result scalars wrong: %+v", rm)
	}

	if rm.TotalCostUSD == nil || *rm.TotalCostUSD != 0.0123 {
		t.Fatalf("total_cost_usd wrong: %+v", rm.TotalCostUSD)
	}

	if rm.Result == nil || *rm.Result != "done" {
		t.Fatalf("result text wrong: %+v", rm.Result)
	}

	if string(rm.StructuredOutput) != `{"ok":true}` {
		t.Fatalf("structured_output wrong: %s", rm.StructuredOutput)
	}

	if rm.Usage.InputTokens != 10 || rm.Usage.OutputTokens != 20 ||
		rm.Usage.CacheReadInputTokens != 5 || rm.Usage.CacheCreationInputTokens != 2 {
		t.Fatalf("typed usage wrong: %+v", rm.Usage)
	}

	mu, ok := rm.ModelUsage["claude-opus-4-8"]
	if !ok || mu.InputTokens != 10 || mu.CostUSD != 0.0123 ||
		mu.ContextWindow != 200000 || mu.WebSearchRequests != 1 {
		t.Fatalf("typed modelUsage wrong: %+v", rm.ModelUsage)
	}

	if len(rm.RawUsage) == 0 || len(rm.RawModelUsage) == 0 {
		t.Fatal("raw usage bytes must remain available")
	}
}

func TestParseResultLenientUsage(t *testing.T) {
	// An unrecognized usage shape must not fail the parse: typed fields stay
	// zero, raw bytes stay authoritative.
	raw := []byte(`{
		"type":"result","subtype":"success","session_id":"s1",
		"usage":{"input_tokens":"not-a-number"},"modelUsage":{"opus":1}
	}`)

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rm := msg.(*ResultMessage)
	if rm.Usage != (Usage{}) {
		t.Fatalf("typed usage should stay zero on bad shape: %+v", rm.Usage)
	}

	if rm.ModelUsage != nil {
		t.Fatalf("typed modelUsage should stay nil on bad shape: %+v", rm.ModelUsage)
	}

	if string(rm.RawUsage) != `{"input_tokens":"not-a-number"}` || string(rm.RawModelUsage) != `{"opus":1}` {
		t.Fatalf("raw bytes must be preserved: %s / %s", rm.RawUsage, rm.RawModelUsage)
	}
}

func TestParseSystemAndStreamEvent(t *testing.T) {
	sys := []byte(`{"type":"system","subtype":"init","session_id":"s","tools":["Read"]}`)
	msg, err := ParseMessage(sys)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sm, ok := msg.(*SystemMessage)
	if !ok || sm.Subtype != "init" {
		t.Fatalf("system wrong: %#v", msg)
	}

	if len(sm.Data) == 0 {
		t.Fatalf("system Data must preserve raw payload")
	}

	se := []byte(`{"type":"stream_event","uuid":"u","session_id":"s","event":{"delta":1}}`)
	msg, err = ParseMessage(se)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, ok := msg.(*StreamEvent); !ok {
		t.Fatalf("want *StreamEvent, got %T", msg)
	}
}

func TestParseUnknownTypeSkipped(t *testing.T) {
	msg, err := ParseMessage([]byte(`{"type":"some_future_message","x":1}`))
	if err != nil {
		t.Fatalf("unknown type must not error, got %v", err)
	}

	if msg != nil {
		t.Fatalf("unknown type must be skipped (nil), got %#v", msg)
	}
}

func TestParseMalformedIsSDKError(t *testing.T) {
	_, err := ParseMessage([]byte(`not json`))
	if err == nil {
		t.Fatal("want error for malformed input")
	}

	var pe *MessageParseError
	if !errors.As(err, &pe) {
		t.Fatalf("want *MessageParseError, got %T", err)
	}

	if !errors.Is(err, sdkerr.ErrClaudeSDK) {
		t.Fatal("MessageParseError must report through sdkerr.ErrClaudeSDK")
	}
}
