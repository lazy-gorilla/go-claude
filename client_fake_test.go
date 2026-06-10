package claude_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	claude "github.com/chai-rs/go-claude"
	"github.com/chai-rs/go-claude/claudetest"
)

// TestStreamSeqStopsAtResult confirms the range-over iterator yields exactly
// the turn's messages and consumes the terminal EOF.
func TestStreamSeqStopsAtResult(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	tr.EmitAssistantText("s1", "a")
	tr.EmitAssistantText("s1", "b")
	tr.EmitResult("s1")

	var kinds []string

	for msg, err := range stream.Seq() {
		if err != nil {
			t.Fatalf("Seq error: %v", err)
		}

		switch msg.(type) {
		case *claude.AssistantMessage:
			kinds = append(kinds, "assistant")
		case *claude.ResultMessage:
			kinds = append(kinds, "result")
		default:
			kinds = append(kinds, "other")
		}
	}

	want := "assistant,assistant,result"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("Seq yielded %q, want %q", got, want)
	}
}

// TestQueryTextPrefersResultText confirms QueryText returns the result's text
// over accumulated assistant text when both are present.
func TestQueryTextPrefersResultText(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	tr.EmitAssistantText("s1", "thinking out loud")
	tr.Emit(`{"type":"result","subtype":"success","session_id":"s1",` +
		`"is_error":false,"num_turns":1,"duration_ms":1,"result":"4"}`)

	got, err := claude.QueryText(context.Background(), "2+2?", claude.WithTransport(tr))
	if err != nil {
		t.Fatalf("QueryText: %v", err)
	}

	if got != "4" {
		t.Fatalf("QueryText = %q, want %q", got, "4")
	}
}

// TestQueryTextReportsTurnFailure confirms an is_error result surfaces as an
// error mentioning the failure subtype, not as empty text.
func TestQueryTextReportsTurnFailure(t *testing.T) {
	tr := claudetest.NewFakeTransport()

	tr.Emit(`{"type":"result","subtype":"error_during_execution","session_id":"s1",` +
		`"is_error":true,"num_turns":1,"duration_ms":1}`)

	_, err := claude.QueryText(context.Background(), "hi", claude.WithTransport(tr))
	if err == nil || !strings.Contains(err.Error(), "error_during_execution") {
		t.Fatalf("QueryText error = %v, want turn failure mentioning subtype", err)
	}
}

// TestGetMCPStatusDecodes confirms the mcp_status response decodes into the
// typed McpStatusResponse over the control protocol.
func TestGetMCPStatusDecodes(t *testing.T) {
	c, _ := connectedClient(t)

	status, err := c.GetMCPStatus(context.Background())
	if err != nil {
		t.Fatalf("GetMCPStatus: %v", err)
	}

	if status == nil {
		t.Fatal("GetMCPStatus returned nil response")
	}
}

// TestCloseUnblocksPendingRecv confirms Close ends a stream whose consumer is
// parked in Recv, rather than leaving it hanging.
func TestCloseUnblocksPendingRecv(t *testing.T) {
	c, _ := connectedClient(t)

	stream, err := c.Query(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	recvDone := make(chan error, 1)

	go func() {
		_, err := stream.Recv()
		recvDone <- err
	}()

	// Give Recv a moment to park, then tear down.
	time.Sleep(20 * time.Millisecond)

	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-recvDone:
		if err != io.EOF && err != nil && !errors.Is(err, claude.ErrClaudeSDK) {
			t.Fatalf("Recv after Close = %v, want io.EOF or SDK error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Recv still blocked after Close")
	}
}
