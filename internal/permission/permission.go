// Package permission owns the tool-permission round-trip invoked when the CLI
// emits a can_use_tool control request: the CanUseTool callback, the
// Result union, and the Update rules that ride on an
// allow decision. It depends only on the conversation vocabulary.
package permission

import (
	"context"
	"encoding/json"
	"fmt"
)

// Mode is the global tool-permission policy. Values are the exact
// wire literals; the empty string means unset.
type Mode = string

// Permission mode values.
const (
	ModeDefault           Mode = "default"
	ModeAcceptEdits       Mode = "acceptEdits"
	ModePlan              Mode = "plan"
	ModeBypassPermissions Mode = "bypassPermissions"
	ModeDontAsk           Mode = "dontAsk"
	ModeAuto              Mode = "auto"
)

// Behavior is the effect a permission rule grants.
type Behavior = string

// Permission behavior values.
const (
	BehaviorAllow Behavior = "allow"
	BehaviorDeny  Behavior = "deny"
	BehaviorAsk   Behavior = "ask"
)

// CanUseTool is the permission callback. It fires only for tools the CLI
// classifies as "ask"; pre-allowed and bypass-mode tools never reach it. It is
// mutually exclusive with Options.PermissionPromptToolName.
type CanUseTool func(
	ctx context.Context,
	toolName string,
	input json.RawMessage,
	pc ToolPermissionContext,
) (Result, error)

// Result is the sealed result of a permission decision.
type Result interface{ isPermissionResult() }

// ResultAllow allows the tool call, optionally rewriting its input
// and attaching persistent permission updates ("allow + remember").
type ResultAllow struct {
	UpdatedInput       json.RawMessage
	UpdatedPermissions []Update
}

// ResultDeny blocks the tool call and optionally interrupts the turn.
type ResultDeny struct {
	Message   string
	Interrupt bool
}

func (*ResultAllow) isPermissionResult() {}
func (*ResultDeny) isPermissionResult()  {}

// WireResponse renders a Result into the control_response payload the
// CLI expects. For an allow with no rewrite, updatedInput falls back to the
// tool's original input, matching the Python SDK.
func WireResponse(r Result, originalInput json.RawMessage) (map[string]any, error) {
	switch v := r.(type) {
	case *ResultAllow:
		in := v.UpdatedInput
		if in == nil {
			in = originalInput
		}

		out := map[string]any{
			"behavior":     "allow",
			"updatedInput": in,
		}

		if v.UpdatedPermissions != nil {
			ups := make([]map[string]any, 0, len(v.UpdatedPermissions))
			for _, p := range v.UpdatedPermissions {
				ups = append(ups, p.ToDict())
			}

			out["updatedPermissions"] = ups
		}

		return out, nil
	case *ResultDeny:
		out := map[string]any{
			"behavior": "deny",
			"message":  v.Message,
		}
		if v.Interrupt {
			out["interrupt"] = true
		}

		return out, nil
	default:
		return nil, fmt.Errorf("unknown permission result type %T", r)
	}
}
