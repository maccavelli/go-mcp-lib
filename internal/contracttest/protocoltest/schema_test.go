package protocoltest_test

import (
	stdjson "encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var schemaOnce struct {
	sync.Once
	root map[string]any
	err  error
}

func schemaRoot(t testing.TB) map[string]any {
	t.Helper()
	schemaOnce.Do(func() {
		body, err := os.ReadFile("../../../protocol/schema.json")
		if err != nil {
			schemaOnce.err = err
			return
		}
		schemaOnce.err = stdjson.Unmarshal(body, &schemaOnce.root)
	})
	if schemaOnce.err != nil {
		t.Fatalf("load protocol schema: %v", schemaOnce.err)
	}
	return schemaOnce.root
}

// resolvePointer walks a "#/a/b/0" pointer through the vendored schema.
func resolvePointer(t testing.TB, pointer string) any {
	t.Helper()
	var node any = schemaRoot(t)
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch current := node.(type) {
		case map[string]any:
			next, ok := current[part]
			if !ok {
				t.Fatalf("pointer %s: missing %q", pointer, part)
			}
			node = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(current) {
				t.Fatalf("pointer %s: bad index %q", pointer, part)
			}
			node = current[index]
		default:
			t.Fatalf("pointer %s: cannot descend into %T at %q", pointer, node, part)
		}
	}
	return node
}

// deref follows $ref chains and returns the schema node they name.
func deref(t testing.TB, node any) map[string]any {
	t.Helper()
	object, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("schema node is %T, not an object", node)
	}
	for range 16 {
		ref, isRef := object["$ref"].(string)
		if !isRef {
			return object
		}
		object = deref(t, resolvePointer(t, ref))
	}
	t.Fatalf("$ref chain too deep")
	return nil
}

var formats = map[string]string{
	"uri":          "https://example.com/x",
	"byte":         "eHh4",
	"uri-template": "https://example.com/{x}",
	"date-time":    "2026-01-01T00:00:00Z",
}

// synthesize builds the smallest instance of node that satisfies the schema.
func synthesize(t testing.TB, node any, depth int) any {
	t.Helper()
	if depth > 24 {
		t.Fatalf("synthesis recursion exceeded depth")
	}
	object := deref(t, node)
	if value, ok := object["const"]; ok {
		return value
	}
	if values, ok := object["enum"].([]any); ok {
		return values[0]
	}
	if parts, ok := object["allOf"].([]any); ok {
		merged := map[string]any{}
		for _, part := range parts {
			if fields, ok := synthesize(t, part, depth+1).(map[string]any); ok {
				for key, value := range fields {
					merged[key] = value
				}
			}
		}
		return merged
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if branches, ok := object[key].([]any); ok {
			return synthesize(t, branches[0], depth+1)
		}
	}
	kind, _ := object["type"].(string)
	if kinds, ok := object["type"].([]any); ok {
		kind, _ = kinds[0].(string)
	}
	if kind == "" && object["properties"] != nil {
		kind = "object"
	}
	switch kind {
	case "object":
		result := map[string]any{}
		properties, _ := object["properties"].(map[string]any)
		required, _ := object["required"].([]any)
		for _, name := range required {
			key := name.(string)
			result[key] = synthesize(t, properties[key], depth+1)
		}
		return result
	case "array":
		count, _ := object["minItems"].(float64)
		result := make([]any, int(count))
		for index := range result {
			result[index] = synthesize(t, object["items"], depth+1)
		}
		return result
	case "string":
		description, _ := object["description"].(string)
		if format, _ := object["format"].(string); strings.Contains(description, "`file://`") {
			return "file:///x"
		} else if formats[format] != "" {
			return formats[format]
		}
		length, _ := object["minLength"].(float64)
		return strings.Repeat("x", max(1, int(length)))
	case "integer", "number":
		minimum, _ := object["minimum"].(float64)
		return minimum
	case "boolean":
		return false
	case "null":
		return nil
	}
	return map[string]any{}
}

func synthesizeJSON(t testing.TB, pointer string) []byte {
	t.Helper()
	body, err := stdjson.Marshal(synthesize(t, resolvePointer(t, pointer), 0))
	if err != nil {
		t.Fatalf("encode synthesized instance for %s: %v", pointer, err)
	}
	return body
}

func canonical(t testing.TB, body []byte) string {
	t.Helper()
	var value any
	if err := stdjson.Unmarshal(body, &value); err != nil {
		t.Fatalf("not JSON: %v: %s", err, body)
	}
	out, err := stdjson.Marshal(value)
	if err != nil {
		t.Fatalf("canonicalize: %v", err)
	}
	return string(out)
}

func acceptsNull(t testing.TB, node any, depth int) bool {
	t.Helper()
	if depth > 8 {
		return false
	}
	object := deref(t, node)
	switch kind := object["type"].(type) {
	case string:
		if kind == "null" {
			return true
		}
	case []any:
		for _, item := range kind {
			if item == "null" {
				return true
			}
		}
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if branches, ok := object[key].([]any); ok {
			for _, branch := range branches {
				if acceptsNull(t, branch, depth+1) {
					return true
				}
			}
		}
	}
	return false
}

func describe(name, pointer string) string { return fmt.Sprintf("%s(%s)", name, pointer) }
