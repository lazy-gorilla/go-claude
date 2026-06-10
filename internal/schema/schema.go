// Package schema is a zero-dependency reflective JSON Schema generator for
// the MCP subset used by tool definitions and structured output. It derives a
// draft-07-compatible object schema from a Go struct type: json tags name the
// properties, non-pointer fields are required, pointer fields are optional,
// and a `jsonschema:"description=...,enum=a|b|c"` field tag adds metadata.
// Unsupported kinds (chan, func, complex, interface) and self-referential
// types are call-time errors — there is no $ref support.
package schema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// ForType derives the JSON Schema for T. See For.
func ForType[T any]() (json.RawMessage, error) {
	return For(reflect.TypeOf((*T)(nil)).Elem())
}

// For derives the JSON Schema for t, which must be a struct type (the MCP
// tools/list inputSchema and the CLI's --json-schema both require a top-level
// object).
func For(t reflect.Type) (json.RawMessage, error) {
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("schema: top-level type must be a struct, got %s", t.Kind())
	}

	node, err := build(t, nil, map[reflect.Type]bool{})
	if err != nil {
		return nil, err
	}

	return json.Marshal(node)
}

// build renders one type into its schema node. path carries the field chain
// for error messages; seen guards against self-referential types.
func build(t reflect.Type, path []string, seen map[reflect.Type]bool) (map[string]any, error) {
	// json.RawMessage (and any []byte-ish alias of it) means "any JSON".
	if t == reflect.TypeOf(json.RawMessage(nil)) {
		return map[string]any{}, nil
	}

	if t == reflect.TypeOf(time.Time{}) {
		return map[string]any{"type": "string", "format": "date-time"}, nil
	}

	switch t.Kind() {
	case reflect.Pointer:
		return build(t.Elem(), path, seen)
	case reflect.String:
		return map[string]any{"type": "string"}, nil
	case reflect.Bool:
		return map[string]any{"type": "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}, nil
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}, nil
	case reflect.Slice, reflect.Array:
		items, err := build(t.Elem(), append(path, "[]"), seen)
		if err != nil {
			return nil, err
		}

		return map[string]any{"type": "array", "items": items}, nil
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("schema: %s: map keys must be strings, got %s", fieldPath(path), t.Key())
		}

		val, err := build(t.Elem(), append(path, "{}"), seen)
		if err != nil {
			return nil, err
		}

		return map[string]any{"type": "object", "additionalProperties": val}, nil
	case reflect.Struct:
		if seen[t] {
			return nil, fmt.Errorf("schema: %s: self-referential type %s is not supported", fieldPath(path), t)
		}

		seen[t] = true
		defer delete(seen, t)

		return buildStruct(t, path, seen)
	default:
		return nil, fmt.Errorf("schema: %s: unsupported kind %s", fieldPath(path), t.Kind())
	}
}

// buildStruct renders a struct as an object schema, flattening embedded
// structs per encoding/json semantics.
func buildStruct(t reflect.Type, path []string, seen map[reflect.Type]bool) (map[string]any, error) {
	properties := map[string]any{}

	var required []string

	if err := collectFields(t, path, seen, properties, &required); err != nil {
		return nil, err
	}

	node := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}

	if len(required) > 0 {
		node["required"] = required
	}

	return node, nil
}

// collectFields walks t's exported fields into properties/required,
// recursing into anonymous embedded structs.
func collectFields(
	t reflect.Type,
	path []string,
	seen map[reflect.Type]bool,
	properties map[string]any,
	required *[]string,
) error {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}

		name, omitempty, skip := jsonName(f)
		if skip {
			continue
		}

		if f.Anonymous && f.Type.Kind() == reflect.Struct && !hasJSONName(f) {
			// Embedded struct without an explicit json name: flatten.
			if err := collectFields(f.Type, path, seen, properties, required); err != nil {
				return err
			}

			continue
		}

		node, err := build(f.Type, append(path, name), seen)
		if err != nil {
			return err
		}

		applyTagMetadata(node, f.Tag.Get("jsonschema"))

		properties[name] = node

		if f.Type.Kind() != reflect.Pointer && !omitempty {
			*required = append(*required, name)
		}
	}

	return nil
}

// jsonName resolves the property name from the json tag, reporting omitempty
// and tag-skipped ("-") fields.
func jsonName(f reflect.StructField) (name string, omitempty, skip bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}

	parts := strings.Split(tag, ",")

	name = parts[0]
	if name == "" {
		name = f.Name
	}

	for _, p := range parts[1:] {
		if p == "omitempty" {
			omitempty = true
		}
	}

	return name, omitempty, false
}

// hasJSONName reports whether the field's json tag carries an explicit name.
func hasJSONName(f reflect.StructField) bool {
	tag := f.Tag.Get("json")

	return tag != "" && strings.Split(tag, ",")[0] != ""
}

// applyTagMetadata folds `jsonschema:"description=...,enum=a|b|c"` into node.
func applyTagMetadata(node map[string]any, tag string) {
	if tag == "" {
		return
	}

	for _, part := range strings.Split(tag, ",") {
		switch {
		case strings.HasPrefix(part, "description="):
			node["description"] = strings.TrimPrefix(part, "description=")
		case strings.HasPrefix(part, "enum="):
			values := strings.Split(strings.TrimPrefix(part, "enum="), "|")

			enum := make([]any, 0, len(values))
			for _, v := range values {
				enum = append(enum, v)
			}

			node["enum"] = enum
		}
	}
}

// fieldPath renders the field chain for error messages.
func fieldPath(path []string) string {
	if len(path) == 0 {
		return "(root)"
	}

	return strings.Join(path, ".")
}
