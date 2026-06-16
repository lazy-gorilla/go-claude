package config

import (
	"strconv"
	"strings"

	"github.com/lazy-gorilla/go-claude/mcpserver"
)

// joinComma joins values with a comma, matching Python's ",".join.
func joinComma(values []string) string {
	return strings.Join(values, ",")
}

// formatFloat renders a float the way Python's str() does for the values the
// CLI receives: integral values keep no decimal point (str(5.0) == "5.0" in
// Python actually keeps it, but the CLI parses both forms; we mirror Go's
// shortest round-trippable form). strconv with -1 precision gives the shortest
// representation that round-trips.
func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// appendUnique appends v only if it is not already present, mirroring the
// Python builder's "if pattern not in allowed_tools" guard.
func appendUnique(list []string, v string) []string {
	for _, e := range list {
		if e == v {
			return list
		}
	}

	return append(list, v)
}

// mcpServerToWire converts an mcpserver.ServerConfig into the value placed under
// "mcpServers" in the --mcp-config JSON. SDK servers are reduced to
// {type, name, version} (tools and the in-process instance are stripped,
// matching the Python builder's drop of the "instance" field). Stdio/SSE/HTTP
// servers are rendered with their exact wire keys.
func mcpServerToWire(cfg mcpserver.ServerConfig) map[string]any {
	switch c := cfg.(type) {
	case *mcpserver.SDKServerConfig:
		return map[string]any{
			"type":    "sdk",
			"name":    c.Name,
			"version": c.Version,
		}
	case *mcpserver.StdioServerConfig:
		m := map[string]any{"command": c.Command}
		if c.Type != "" {
			m["type"] = c.Type
		}

		if len(c.Args) > 0 {
			m["args"] = c.Args
		}

		if len(c.Env) > 0 {
			m["env"] = c.Env
		}

		return m
	case *mcpserver.SSEServerConfig:
		m := map[string]any{"type": c.Type, "url": c.URL}
		if len(c.Headers) > 0 {
			m["headers"] = c.Headers
		}

		return m
	case *mcpserver.HTTPServerConfig:
		m := map[string]any{"type": c.Type, "url": c.URL}
		if len(c.Headers) > 0 {
			m["headers"] = c.Headers
		}

		return m
	default:
		return map[string]any{}
	}
}
