package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

type defaultsInput struct {
	Must string         `json:"must"`
	Name string         `json:"name"`
	Opts map[string]any `json:"opts"`
	List []any          `json:"list"`
}

// TestSchemaDefaultsLive pins property defaults on both sides of a tool:
// optional input properties (and nested objects) are filled before the handler
// runs, required ones never are, and output defaults reach the wire.
func TestSchemaDefaultsLive(t *testing.T) {
	server := newTestServer(t)
	input := map[string]any{
		"type":     "object",
		"required": []any{"must"},
		"properties": map[string]any{
			"must": map[string]any{"type": "string", "default": "never-applied"},
			"name": map[string]any{"type": "string", "default": "anonymous"},
			"opts": map[string]any{"type": "object", "properties": map[string]any{
				"depth": map[string]any{"type": "integer", "default": float64(2)},
			}},
			"list": map[string]any{"type": "array", "default": []any{"a", "b"}},
		},
	}
	output := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"status": map[string]any{"type": "string", "default": "ok"},
			"echo":   map[string]any{"type": "object"},
		},
	}
	received := make(chan defaultsInput, 2)
	handler := func(_ context.Context, _ *ToolRequest, in defaultsInput) (*mcplib.CallToolResult, map[string]any, error) {
		received <- in
		return nil, map[string]any{"echo": map[string]any{"must": in.Must}}, nil
	}
	if err := AddTool(server, &ToolRegistration{Name: "defaults", InputSchema: input, OutputSchema: output}, handler); err != nil {
		t.Fatalf("FAIL AddTool with defaults: %v", err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)

	result, err := pair.client.CallTool(ctx, "defaults", map[string]any{"must": "given"})
	if err != nil {
		t.Fatalf("FAIL call with defaults: %v", err)
	}
	in := receive(t, received, "defaulted input")
	if in.Must != "given" || in.Name != "anonymous" || fmt.Sprint(in.Opts["depth"]) != "2" || len(in.List) != 2 || in.List[0] != "a" {
		t.Errorf("FAIL input defaults: %+v", in)
	}
	if got := toolStructured(t, result); got != `{"echo":{"must":"given"},"status":"ok"}` {
		t.Errorf("FAIL output defaults: %s", got)
	}

	// FA26 (0016): an inputSchema failure is a tool execution error, an
	// isError result, rather than the protocol error this test first pinned.
	// Its bounded message names the failing location and keyword, as
	// TestToolInputViolationIsError requires.
	rejected := func(result *mcplib.CallToolResult, err error, want ...string) bool {
		if err != nil || result == nil {
			return false
		}
		if failed, _ := result.IsError.Get(); !failed {
			return false
		}
		var text strings.Builder
		for _, block := range result.Content {
			if content, err := block.AsTextContent(); err == nil {
				text.WriteString(content.Text)
			}
		}
		if count := len([]rune(text.String())); count == 0 || count > 512 {
			t.Errorf("FAIL violation message empty or unbounded: %d runes", count)
			return false
		}
		for _, part := range want {
			if !strings.Contains(text.String(), part) {
				t.Errorf("FAIL violation message lacks %q: %q", part, text.String())
				return false
			}
		}
		return true
	}
	if result, err := pair.client.CallTool(ctx, "defaults", map[string]any{"name": "x"}); !rejected(result, err, "(root)", "required", "must") {
		t.Errorf("FAIL required property filled from its default: %v %v", result, err)
	}
	if result, err := pair.client.CallTool(ctx, "defaults", map[string]any{"must": "m", "opts": "not-an-object"}); !rejected(result, err, "/opts", "type") {
		t.Errorf("FAIL invalid nested value accepted: %v %v", result, err)
	}
	select {
	case extra := <-received:
		t.Errorf("FAIL rejected input reached the handler: %+v", extra)
	default:
	}
}

// TestSchemaDeclarationRejections pins registration-time refusals of schema
// defaults, header annotations and inference the library cannot represent.
func TestSchemaDeclarationRejections(t *testing.T) {
	object := func(properties map[string]any, extra ...any) map[string]any {
		schema := map[string]any{"type": "object", "properties": properties}
		for index := 0; index+1 < len(extra); index += 2 {
			schema[extra[index].(string)] = extra[index+1]
		}
		return schema
	}
	cases := map[string]any{
		"property-default":      object(map[string]any{"n": map[string]any{"type": "integer", "default": "text"}}),
		"required-default":      object(map[string]any{"n": map[string]any{"type": "integer", "default": "text"}}, "required", []any{"n"}),
		"defs-default":          object(map[string]any{}, "$defs", map[string]any{"count": map[string]any{"type": "integer", "default": "text"}}),
		"items-default":         object(map[string]any{"l": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "default": "text"}}}),
		"allOf-default":         object(map[string]any{}, "allOf", []any{map[string]any{"type": "object", "default": "text"}}),
		"header-on-object":      object(map[string]any{"h": map[string]any{"type": "object", "x-mcp-header": "X-Value"}}),
		"header-not-a-token":    object(map[string]any{"h": map[string]any{"type": "string", "x-mcp-header": "bad header"}}),
		"header-empty":          object(map[string]any{"h": map[string]any{"type": "string", "x-mcp-header": ""}}),
		"header-duplicate":      object(map[string]any{"a": map[string]any{"type": "string", "x-mcp-header": "X-Same"}, "b": map[string]any{"type": "integer", "x-mcp-header": "x-same"}}),
		"header-nested-invalid": object(map[string]any{"outer": map[string]any{"type": "object", "properties": map[string]any{"h": map[string]any{"type": "array", "x-mcp-header": "X-Nested"}}}}),
		"input-not-object":      map[string]any{"type": "string"},
	}
	handler := func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
		return nil, nil, nil
	}
	for name, schema := range cases {
		if err := AddTool(newTestServer(t), &ToolRegistration{Name: "rejected", InputSchema: schema}, handler); !errors.Is(err, ErrRegistration) {
			t.Errorf("FAIL %s input schema accepted: %v", name, err)
		}
	}
	valid := object(map[string]any{"a": map[string]any{"type": "string", "x-mcp-header": "X-Trace-Id"}, "b": map[string]any{"type": "boolean", "x-mcp-header": "X-Dry-Run"}})
	if err := AddTool(newTestServer(t), &ToolRegistration{Name: "headers", InputSchema: valid}, handler); err != nil {
		t.Errorf("FAIL valid header annotations rejected: %v", err)
	}
	if err := AddTool(newTestServer(t), &ToolRegistration{Name: "bad-output", OutputSchema: object(map[string]any{"n": map[string]any{"type": "integer", "default": "text"}})}, handler); !errors.Is(err, ErrRegistration) {
		t.Errorf("FAIL invalid output default accepted: %v", err)
	}

	codecInput := func(context.Context, *ToolRequest, mcplib.TextContent) (*mcplib.CallToolResult, map[string]any, error) {
		return nil, nil, nil
	}
	if err := AddTool(newTestServer(t), &ToolRegistration{Name: "codec"}, codecInput); !errors.Is(err, ErrRegistration) {
		t.Errorf("FAIL inference through a custom JSON v2 codec accepted: %v", err)
	}
	type stringOption struct {
		Count int `json:"count,string"`
	}
	optionInput := func(context.Context, *ToolRequest, stringOption) (*mcplib.CallToolResult, map[string]any, error) {
		return nil, nil, nil
	}
	if err := AddTool(newTestServer(t), &ToolRegistration{Name: "option"}, optionInput); !errors.Is(err, ErrRegistration) {
		t.Errorf("FAIL inference through a field encoding option accepted: %v", err)
	}
	codecOutput := func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, []mcplib.TextContent, error) {
		return nil, nil, nil
	}
	if err := AddTool(newTestServer(t), &ToolRegistration{Name: "codec-output"}, codecOutput); !errors.Is(err, ErrRegistration) {
		t.Errorf("FAIL output inference through a custom JSON v2 codec accepted: %v", err)
	}
}

// TestPointerOutputZeroValueLive pins that a nil pointer output is emitted as
// the declared type's zero value, so a declared object schema still holds.
func TestPointerOutputZeroValueLive(t *testing.T) {
	server := newTestServer(t)
	handler := func(_ context.Context, _ *ToolRequest, in echoInput) (*mcplib.CallToolResult, *echoOutput, error) {
		if in.Message == "set" {
			return nil, &echoOutput{Reply: "value"}, nil
		}
		return nil, nil, nil
	}
	if err := AddTool(server, &ToolRegistration{Name: "pointer"}, handler); err != nil {
		t.Fatalf("FAIL pointer output registration: %v", err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)
	result, err := pair.client.CallTool(ctx, "pointer", map[string]any{"message": "nil"})
	if err != nil {
		t.Fatalf("FAIL nil pointer output: %v", err)
	}
	if got := toolStructured(t, result); got != `{"reply":""}` {
		t.Errorf("FAIL nil pointer output emitted as %s", got)
	}
	result, err = pair.client.CallTool(ctx, "pointer", map[string]any{"message": "set"})
	if err != nil {
		t.Fatalf("FAIL set pointer output: %v", err)
	}
	if got := toolStructured(t, result); got != `{"reply":"value"}` {
		t.Errorf("FAIL set pointer output emitted as %s", got)
	}
}
