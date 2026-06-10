package schema

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// mustNormalize round-trips raw JSON through any for structural comparison.
func mustNormalize(t *testing.T, raw []byte) any {
	t.Helper()

	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("normalize: %v (%s)", err, raw)
	}

	return v
}

func assertSchema[T any](t *testing.T, want string) {
	t.Helper()

	got, err := ForType[T]()
	if err != nil {
		t.Fatalf("ForType: %v", err)
	}

	if !reflect.DeepEqual(mustNormalize(t, got), mustNormalize(t, []byte(want))) {
		t.Fatalf("schema mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestScalarsAndRequiredOptionalSplit(t *testing.T) {
	type Args struct {
		Name    string   `json:"name"`
		Count   int      `json:"count"`
		Ratio   float64  `json:"ratio"`
		Flag    bool     `json:"flag"`
		MaybeS  *string  `json:"maybe_s"`
		Skipped string   `json:"-"`
		Omitted []string `json:"omitted,omitempty"`
	}

	assertSchema[Args](t, `{
		"type":"object","additionalProperties":false,
		"properties":{
			"name":{"type":"string"},
			"count":{"type":"integer"},
			"ratio":{"type":"number"},
			"flag":{"type":"boolean"},
			"maybe_s":{"type":"string"},
			"omitted":{"type":"array","items":{"type":"string"}}
		},
		"required":["name","count","ratio","flag"]
	}`)
}

func TestNestedAndEmbedded(t *testing.T) {
	type Base struct {
		ID string `json:"id"`
	}

	type Inner struct {
		Depth int `json:"depth"`
	}

	type Args struct {
		Base
		Inner Inner           `json:"inner"`
		Tags  map[string]int  `json:"tags"`
		Rows  [][]float64     `json:"rows"`
		Blob  json.RawMessage `json:"blob"`
		When  time.Time       `json:"when"`
	}

	assertSchema[Args](t, `{
		"type":"object","additionalProperties":false,
		"properties":{
			"id":{"type":"string"},
			"inner":{"type":"object","additionalProperties":false,
				"properties":{"depth":{"type":"integer"}},"required":["depth"]},
			"tags":{"type":"object","additionalProperties":{"type":"integer"}},
			"rows":{"type":"array","items":{"type":"array","items":{"type":"number"}}},
			"blob":{},
			"when":{"type":"string","format":"date-time"}
		},
		"required":["id","inner","tags","rows","blob","when"]
	}`)
}

func TestTagMetadata(t *testing.T) {
	type Args struct {
		Risk    string   `json:"risk" jsonschema:"enum=low|medium|high,description=overall risk"`
		Reasons []string `json:"reasons" jsonschema:"description=supporting reasons"`
	}

	assertSchema[Args](t, `{
		"type":"object","additionalProperties":false,
		"properties":{
			"risk":{"type":"string","enum":["low","medium","high"],"description":"overall risk"},
			"reasons":{"type":"array","items":{"type":"string"},"description":"supporting reasons"}
		},
		"required":["risk","reasons"]
	}`)
}

func TestErrors(t *testing.T) {
	type WithFunc struct {
		F func() `json:"f"`
	}

	if _, err := ForType[WithFunc](); err == nil {
		t.Fatal("func field must error")
	}

	type Node struct {
		Next *Node `json:"next"`
	}

	if _, err := ForType[Node](); err == nil {
		t.Fatal("self-referential type must error")
	}

	type BadMap struct {
		M map[int]string `json:"m"`
	}

	if _, err := ForType[BadMap](); err == nil {
		t.Fatal("non-string map keys must error")
	}

	if _, err := For(reflect.TypeOf("not a struct")); err == nil {
		t.Fatal("non-struct top level must error")
	}
}
