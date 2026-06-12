package claude_test

import (
	"context"
	"errors"
	"io"
	"testing"
)

// TestInterruptDuringActiveStreamDrain pins the concurrency contract claudy's
// session actors rely on (its "R1" design question): calling Interrupt from
// one goroutine while another goroutine drains the live message stream must
// be race-free and must not poison the stream. Meaningful under -race.
func TestInterruptDuringActiveStreamDrain(t *testing.T) {
	c, tr := connectedClient(t)

	stream, err := c.Query(context.Background(), "long task")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	drained := make(chan error, 1)

	go func() {
		for {
			_, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				drained <- nil
				return
			}

			if err != nil {
				drained <- err
				return
			}
		}
	}()

	tr.EmitAssistantText("s1", "chunk-1")

	if err := c.Interrupt(context.Background()); err != nil {
		t.Fatalf("Interrupt during drain: %v", err)
	}

	tr.EmitAssistantText("s1", "chunk-2")
	tr.EmitResult("s1")

	if err := <-drained; err != nil {
		t.Fatalf("drain: %v", err)
	}
}
