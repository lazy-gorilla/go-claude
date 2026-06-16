package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lazy-gorilla/go-claude/internal/schema"
)

// ToolFor builds an SdkMcpTool whose input schema is derived from T by
// reflection and whose handler receives already-unmarshaled typed args. T is
// a struct; json tags name the parameters, non-pointer fields are required,
// and `jsonschema:"description=...,enum=a|b|c"` tags add metadata (see the
// schema rules on the internal generator). Malformed arguments from the model
// are answered with an isError tool result naming the problem — so the model
// can self-correct — rather than failing the control round-trip.
//
// Extra opts apply after the derived schema, so WithInputSchema can override
// it. NewTool remains the raw, schema-by-hand escape hatch.
//
//	type AddArgs struct {
//	    A float64 `json:"a"`
//	    B float64 `json:"b"`
//	}
//
//	add, err := mcpserver.ToolFor("add", "Add two numbers",
//	    func(ctx context.Context, args AddArgs) (*mcpserver.ToolResult, error) {
//	        return textResult(fmt.Sprintf("%g", args.A+args.B)), nil
//	    })
func ToolFor[T any](
	name, description string,
	handler func(ctx context.Context, args T) (*ToolResult, error),
	opts ...ToolOption,
) (*SdkMcpTool, error) {
	derived, err := schema.ForType[T]()
	if err != nil {
		return nil, fmt.Errorf("mcpserver: derive schema for tool %q: %w", name, err)
	}

	wrapped := func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args T
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &args); err != nil {
				return &ToolResult{
					Content: []any{map[string]any{
						"type": "text",
						"text": fmt.Sprintf("invalid arguments for tool %q: %v", name, err),
					}},
					IsError: true,
				}, nil
			}
		}

		return handler(ctx, args)
	}

	allOpts := append([]ToolOption{WithDescription(description), WithInputSchema(derived)}, opts...)

	return NewTool(name, wrapped, allOpts...)
}
