package claudetest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// TestAutoRespondAnswersControlRequests confirms a control_request write is
// answered with a matching success control_response.
func TestAutoRespondAnswersControlRequests(t *testing.T) {
	tr := NewFakeTransport()

	if err := tr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	req := []byte(`{"type":"control_request","request_id":"req_1_abcd","request":{"subtype":"initialize"}}` + "\n")
	if err := tr.Write(context.Background(), req); err != nil {
		t.Fatalf("Write: %v", err)
	}

	go tr.Close()

	for frame, err := range tr.ReadMessages() {
		if err != nil {
			t.Fatalf("ReadMessages error: %v", err)
		}

		var resp struct {
			Type     string `json:"type"`
			Response struct {
				Subtype   string `json:"subtype"`
				RequestID string `json:"request_id"`
			} `json:"response"`
		}
		if err := json.Unmarshal(frame, &resp); err != nil {
			t.Fatalf("bad frame: %v", err)
		}

		if resp.Type != "control_response" || resp.Response.RequestID != "req_1_abcd" ||
			resp.Response.Subtype != "success" {
			t.Fatalf("auto-response = %s", frame)
		}

		return
	}

	t.Fatal("no auto-response delivered")
}

// TestFailWithDeliversQueuedFramesThenError pins the FailWith contract.
func TestFailWithDeliversQueuedFramesThenError(t *testing.T) {
	tr := NewFakeTransport()
	boom := errors.New("boom")

	tr.EmitAssistantText("s1", "partial")
	tr.FailWith(boom)

	var frames, errs int

	for frame, err := range tr.ReadMessages() {
		if err != nil {
			errs++

			if !errors.Is(err, boom) {
				t.Fatalf("terminal error = %v, want boom", err)
			}

			continue
		}

		if frame != nil {
			frames++
		}
	}

	if frames != 1 || errs != 1 {
		t.Fatalf("got %d frames, %d errors; want 1 and 1", frames, errs)
	}

	// Emit after the stream ended must be a silent no-op, not a panic.
	tr.EmitResult("s1")
}

// TestEmitRejectsInvalidJSON confirms scripting mistakes fail loudly.
func TestEmitRejectsInvalidJSON(t *testing.T) {
	tr := NewFakeTransport()

	defer func() {
		if recover() == nil {
			t.Fatal("Emit with invalid JSON did not panic")
		}
	}()

	tr.Emit(`{"unterminated`)
}

// TestEndInputAndWritesAreObservable covers the inspection surface.
func TestEndInputAndWritesAreObservable(t *testing.T) {
	tr := NewFakeTransport()
	tr.AutoRespond(false)

	if err := tr.Write(context.Background(), []byte(`{"type":"user"}`+"\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := tr.EndInput(); err != nil {
		t.Fatalf("EndInput: %v", err)
	}

	if !tr.InputEnded() {
		t.Fatal("InputEnded should be true after EndInput")
	}

	if got := len(tr.Writes()); got != 1 {
		t.Fatalf("Writes len = %d, want 1", got)
	}

	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := tr.Write(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("Write after Close should fail")
	}
}
