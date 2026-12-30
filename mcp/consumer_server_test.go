package mcp_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// consumerMargin is the time consumerDeadline reserves before the test
// binary's deadline: more than two shutdownLimit bounds, so a client close and
// a server close can both reach their bounds and return before go test's
// timeout fires (0029 R17). A test with this much or less left fails at once.
const consumerMargin = 15 * time.Second

// consumerBudget is consumerDeadline's pure arithmetic over absolute times
// (0029 R17, R25): the live budget is the time to the deadline less
// consumerMargin; with consumerMargin or less left it is an error, never a
// shorter budget; with no deadline (ok false) it is ten minutes.
func consumerBudget(now, deadline time.Time, ok bool) (time.Duration, error) {
	if !ok {
		return 10 * time.Minute, nil
	}
	remaining := deadline.Sub(now)
	if remaining <= consumerMargin {
		return 0, fmt.Errorf("%s left before the test deadline; at least %s required", remaining, consumerMargin)
	}
	return remaining - consumerMargin, nil
}

// consumerDeadline bounds one consumer test's live work; it is a hang guard
// derived from the test binary's deadline, never a speed assertion. A test
// that starts with consumerMargin or less left fails with one FAIL line
// before any live work (0029 R25).
func consumerDeadline(t *testing.T) context.Context {
	t.Helper()
	deadline, ok := t.Deadline()
	limit, err := consumerBudget(time.Now(), deadline, ok)
	if err != nil {
		t.Fatalf("FAIL consumer budget: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	t.Cleanup(cancel)
	return ctx
}

// TestConsumerDeadlineMargin pins consumerBudget over absolute times; no leg
// reads the clock (0029 R17, R25).
func TestConsumerDeadlineMargin(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, left := range []time.Duration{16 * time.Second, 60 * time.Second, 1140 * time.Second} {
		limit, err := consumerBudget(now, now.Add(left), true)
		if err != nil || limit != left-15*time.Second {
			t.Errorf("FAIL budget with %s left: limit %s, error %v; want %s and no error", left, limit, err, left-15*time.Second)
		}
	}
	for _, left := range []time.Duration{15 * time.Second, 10 * time.Second, 0} {
		limit, err := consumerBudget(now, now.Add(left), true)
		if err == nil || limit != 0 || !strings.Contains(err.Error(), left.String()+" left") {
			t.Errorf("FAIL budget with %s left: limit %s, error %v; want an error naming %s left", left, limit, err, left)
		}
	}
	if limit, err := consumerBudget(now, time.Time{}, false); err != nil || limit != 10*time.Minute {
		t.Errorf("FAIL no-deadline budget: limit %s, error %v; want 10m0s and no error", limit, err)
	}
}

func consumerServer(t *testing.T, options *mcp.ServerOptions) *mcp.Server {
	t.Helper()
	if options == nil {
		options = &mcp.ServerOptions{}
	}
	if options.Implementation == nil {
		options.Implementation = &p.Implementation{Name: "consumer", Version: "1"}
	}
	server, err := mcp.NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// consumerPair connects a library client to server over the in-memory
// transport; both ends close when the test ends.
func consumerPair(t *testing.T, server *mcp.Server, options *mcp.ClientOptions) (*mcp.ClientSession, *mcp.ServerSession) {
	t.Helper()
	serverEnd, clientEnd := transport.InMemory()
	return connectEnds(t, server, options, serverEnd, clientEnd)
}

func connectEnds(t *testing.T, server *mcp.Server, options *mcp.ClientOptions, serverEnd, clientEnd transport.Handle) (*mcp.ClientSession, *mcp.ServerSession) {
	t.Helper()
	ctx := consumerDeadline(t)
	type served struct {
		session *mcp.ServerSession
		err     error
	}
	ready := make(chan served, 1)
	go func() {
		session, err := server.Connect(context.Background(), serverEnd)
		ready <- served{session, err}
	}()
	configured := mcp.ClientOptions{}
	if options != nil {
		configured = *options
	}
	if configured.Implementation == nil {
		configured.Implementation = &p.Implementation{Name: "consumer-client", Version: "1"}
	}
	client, err := mcp.NewClient(&configured)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, clientEnd)
	if err != nil {
		t.Fatalf("FAIL client connect: %v", err)
	}
	result := <-ready
	if result.err != nil {
		t.Fatalf("FAIL server connect: %v", result.err)
	}
	t.Cleanup(func() { _ = session.Close(); _ = result.session.Close() })
	return session, result.session
}

func ownedJSON[T any](t *testing.T, body string) *T {
	t.Helper()
	var value T
	if err := codec.Unmarshal([]byte(body), &value, codec.DefaultBounds()); err != nil {
		t.Fatalf("FAIL fixture %T rejected: %v", value, err)
	}
	return &value
}

func wire(t *testing.T, value any) string {
	t.Helper()
	body, err := codec.Marshal(value, codec.DefaultBounds())
	if err != nil {
		t.Fatalf("FAIL encode %T: %v", value, err)
	}
	return string(body)
}

// canonicalJSON re-encodes JSON with sorted members and exact numbers, so two
// spellings of one document compare equal and any lost precision shows.
func canonicalJSON(t *testing.T, body string) string {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("FAIL canonical decode %q: %v", body, err)
	}
	out, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func resultText(t *testing.T, result *p.CallToolResult) string {
	t.Helper()
	var parts []string
	for _, block := range result.Content {
		if text, err := block.AsTextContent(); err == nil {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func isError(result *p.CallToolResult) bool {
	value, _ := result.IsError.Get()
	return value
}

type searchInput struct {
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"`
}

type searchOutput struct {
	Count int `json:"count"`
}

// FA01: a typed tool publishes the schema inferred from In, and the handler
// receives the decoded value.
func TestConsumerTypedToolInferred(t *testing.T) {
	server := consumerServer(t, nil)
	var got atomic.Pointer[searchInput]
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "search"},
		func(_ context.Context, _ *mcp.ToolRequest, in searchInput) (*p.CallToolResult, searchOutput, error) {
			got.Store(&in)
			return nil, searchOutput{Count: 1}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	tools, err := client.ListTools(ctx)
	if err != nil || len(tools.Tools) != 1 {
		t.Fatalf("FAIL list: %v %v", tools, err)
	}
	schema := canonicalJSON(t, wire(t, tools.Tools[0].InputSchema))
	for _, want := range []string{`"type":"object"`, `"query":{"type":"string"}`, `"limit":{"type":"integer"}`, `"required":["query"]`, `"additionalProperties":false`} {
		if !strings.Contains(schema, want) {
			t.Errorf("FAIL inferred input schema lacks %s: %s", want, schema)
		}
	}
	result, err := client.CallTool(ctx, "search", map[string]any{"query": "go", "limit": 3})
	if err != nil || isError(result) {
		t.Fatalf("FAIL typed call: %v %v", result, err)
	}
	if in := got.Load(); in == nil || in.Query != "go" || in.Limit != 3 {
		t.Errorf("FAIL handler input: %+v", in)
	}
}

// FA01 with FA26: the inferred schema closes the object, so an unknown member
// is a tool execution error naming the keyword, and the handler never runs.
func TestConsumerUnknownFieldRejected(t *testing.T) {
	server := consumerServer(t, nil)
	var calls atomic.Int32
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "search"},
		func(_ context.Context, _ *mcp.ToolRequest, in searchInput) (*p.CallToolResult, searchOutput, error) {
			calls.Add(1)
			return nil, searchOutput{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	result, err := client.CallTool(ctx, "search", map[string]any{"query": "go", "surplus": true})
	if err != nil {
		t.Fatalf("FAIL unknown member surfaced as a protocol error: %v", err)
	}
	text := resultText(t, result)
	if !isError(result) || !strings.Contains(text, "additionalProperties") || !strings.Contains(text, "surplus") {
		t.Errorf("FAIL unknown member result: isError=%v %q", isError(result), text)
	}
	if calls.Load() != 0 {
		t.Errorf("FAIL handler ran %d times for rejected arguments", calls.Load())
	}
}

const violationSchema = `{"type":"object","properties":{"count":{"type":"integer","minimum":1,"maximum":10},"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`

// FA26: arguments that fail inputSchema are tool execution errors with a
// bounded, actionable message naming the location and keyword.
func TestToolInputViolationIsError(t *testing.T) {
	server := consumerServer(t, nil)
	var calls atomic.Int32
	var schema any
	if err := json.Unmarshal([]byte(violationSchema), &schema); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "bounded", InputSchema: schema},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			calls.Add(1)
			return nil, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	long := map[string]any{"name": "x"}
	for index := range 200 {
		long[fmt.Sprintf("unknown_%03d_%s", index, strings.Repeat("z", 60))] = index
	}
	cases := []struct {
		name      string
		arguments map[string]any
		want      []string
	}{
		{"wrong-type", map[string]any{"name": "x", "count": "three"}, []string{"/count", "type"}},
		{"out-of-range", map[string]any{"name": "x", "count": 11}, []string{"/count", "maximum"}},
		{"unknown", map[string]any{"name": "x", "extra": 1}, []string{"additionalProperties", "extra"}},
		{"missing", map[string]any{"count": 2}, []string{"required", "name"}},
		{"bounded", long, []string{"additionalProperties"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := client.CallTool(ctx, "bounded", tc.arguments)
			if err != nil {
				t.Fatalf("FAIL input violation surfaced as a protocol error: %v", err)
			}
			text := resultText(t, result)
			if !isError(result) {
				t.Errorf("FAIL isError not set: %q", text)
			}
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("FAIL message lacks %q: %q", want, text)
				}
			}
			if count := len([]rune(text)); count > 512 {
				t.Errorf("FAIL message unbounded: %d runes", count)
			}
		})
	}
	if calls.Load() != 0 {
		t.Errorf("FAIL handler ran %d times for rejected arguments", calls.Load())
	}
}

// FA26: a request that fails the CallToolRequest schema itself stays a
// -32602 protocol error.
func TestMalformedCallToolProtocolError(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return nil, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	raw := rawServer(t, server)
	for name, params := range map[string]string{
		"arguments-not-object": `"name":"echo","arguments":5`,
		"arguments-array":      `"name":"echo","arguments":[1]`,
		"name-missing":         `"arguments":{}`,
		"name-not-string":      `"name":7,"arguments":{}`,
	} {
		reply := raw.exchange(t, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{`+params+`,`+modernMeta+`}}`)
		var failure struct {
			Code int `json:"code"`
		}
		if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32602 {
			t.Errorf("FAIL %s: want -32602, got error=%s result=%s", name, reply["error"], reply["result"])
		}
	}
}

// exchange writes one raw frame and returns the response frame, skipping any
// notifications the server interposes ahead of it.
func (r *rawStdio) exchange(t *testing.T, frame string) map[string]json.RawMessage {
	t.Helper()
	if _, err := r.writer.Write([]byte(frame + "\n")); err != nil {
		t.Fatal(err)
	}
	return r.readResponse(t)
}

// FA04: an input schema whose root is not type object is rejected at
// registration, with the schema pointer, and nothing is registered.
func TestConsumerSchemaRootRejected(t *testing.T) {
	for name, body := range map[string]string{
		"missing":    `{"properties":{"a":{"type":"string"}}}`,
		"string":     `{"type":"string"}`,
		"union-type": `{"type":["object","null"]}`,
		"any-of":     `{"anyOf":[{"type":"object"},{"type":"null"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := consumerServer(t, &mcp.ServerOptions{DeclareTools: true})
			var schema any
			if err := json.Unmarshal([]byte(body), &schema); err != nil {
				t.Fatal(err)
			}
			err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "proxy", InputSchema: schema},
				func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
					return nil, nil, nil
				})
			if !errors.Is(err, mcp.ErrRegistration) || !strings.Contains(err.Error(), "/type") {
				t.Errorf("FAIL want a registration error naming /type, got %v", err)
			}
			client, _ := consumerPair(t, server, nil)
			tools, listErr := client.ListTools(consumerDeadline(t))
			if listErr != nil || len(tools.Tools) != 0 {
				t.Errorf("FAIL rejected tool registered: %v %v", tools, listErr)
			}
		})
	}
}

// FA05: the CallToolResult shape is always validated; structuredContent only
// against a declared OutputSchema.
func TestConsumerProxyResultValidation(t *testing.T) {
	server := consumerServer(t, nil)
	results := map[string]*p.CallToolResult{
		"free":    ownedJSON[p.CallToolResult](t, `{"resultType":"complete","content":[],"structuredContent":{"anything":["goes",1,{"deep":true}]}}`),
		"shapely": {Content: []p.ContentBlock{{}}},
	}
	forward := func(name string) mcp.ToolHandler[jsontext.Value, any] {
		return func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			return results[name], nil, nil
		}
	}
	for _, name := range []string{"free", "shapely"} {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name, InputSchema: map[string]any{"type": "object"}}, forward(name)); err != nil {
			t.Fatal(err)
		}
	}
	var declared any
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"n":{"type":"integer"}},"required":["n"]}`), &declared); err != nil {
		t.Fatal(err)
	}
	var structured atomic.Value
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "declared", InputSchema: map[string]any{"type": "object"}, OutputSchema: declared},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","content":[],"structuredContent":`+structured.Load().(string)+`}`), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	if result, err := client.CallTool(ctx, "free", nil); err != nil || isError(result) {
		t.Errorf("FAIL undeclared structuredContent was validated: %v %v", result, err)
	} else if raw, ok := result.StructuredContent.Get(); !ok || canonicalJSON(t, string(raw)) != `{"anything":["goes",1,{"deep":true}]}` {
		t.Errorf("FAIL undeclared structuredContent altered: %s", raw)
	}
	if result, err := client.CallTool(ctx, "shapely", nil); err == nil {
		t.Errorf("FAIL malformed result shape emitted: %v", result)
	}
	structured.Store(`{"n":"not-a-number"}`)
	if result, err := client.CallTool(ctx, "declared", nil); err == nil {
		t.Errorf("FAIL structuredContent violating the declared schema emitted: %v", result)
	}
	structured.Store(`{"n":4}`)
	if result, err := client.CallTool(ctx, "declared", nil); err != nil || isError(result) {
		t.Errorf("FAIL conforming structuredContent rejected: %v %v", result, err)
	}
	if err := client.Err(); err != nil {
		t.Errorf("FAIL session ended by a rejected result: %v", err)
	}
}

// FA06: a result with structuredContent and empty content passes unchanged;
// the library injects no text.
func TestConsumerStructuredOnlyResult(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "typed"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, searchOutput, error) {
			return &p.CallToolResult{Content: []p.ContentBlock{}}, searchOutput{Count: 7}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "raw"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","content":[],"structuredContent":{"count":7}}`), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	for _, name := range []string{"typed", "raw"} {
		result, err := client.CallTool(ctx, name, nil)
		if err != nil || isError(result) {
			t.Fatalf("FAIL %s: %v %v", name, result, err)
		}
		if len(result.Content) != 0 {
			t.Errorf("FAIL %s: library injected content: %s", name, wire(t, result.Content))
		}
		if raw, ok := result.StructuredContent.Get(); !ok || canonicalJSON(t, string(raw)) != `{"count":7}` {
			t.Errorf("FAIL %s: structuredContent %s", name, raw)
		}
	}
}

// FA08: a nil result with a nil error becomes an empty content array.
func TestConsumerNilResult(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "nothing"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return nil, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	result, err := client.CallTool(consumerDeadline(t), "nothing", nil)
	if err != nil {
		t.Fatalf("FAIL nil result: %v", err)
	}
	if body := wire(t, result); !strings.Contains(body, `"content":[]`) || isError(result) || strings.Contains(body, "structuredContent") {
		t.Errorf("FAIL nil result shape: %s", body)
	}
}

// FA27: an isError result with a concrete Out omits the zero structuredContent
// and skips output validation; an explicitly set one is kept.
func TestIsErrorOmitsZeroStructured(t *testing.T) {
	server := consumerServer(t, nil)
	type strict struct {
		Count int    `json:"count"`
		Label string `json:"label"`
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "fails"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, strict, error) {
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","isError":true,"content":[{"type":"text","text":"boom"}]}`), strict{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "explains"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, strict, error) {
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","isError":true,"content":[{"type":"text","text":"boom"}],"structuredContent":{"detail":"why"}}`), strict{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	result, err := client.CallTool(ctx, "fails", nil)
	if err != nil || !isError(result) {
		t.Fatalf("FAIL isError result: %v %v", result, err)
	}
	if raw, ok := result.StructuredContent.Get(); ok {
		t.Errorf("FAIL zero structuredContent emitted on isError: %s", raw)
	}
	if text := resultText(t, result); text != "boom" {
		t.Errorf("FAIL isError content altered: %q", text)
	}
	result, err = client.CallTool(ctx, "explains", nil)
	if err != nil || !isError(result) {
		t.Fatalf("FAIL explicit isError result: %v %v", result, err)
	}
	if raw, ok := result.StructuredContent.Get(); !ok || canonicalJSON(t, string(raw)) != `{"detail":"why"}` {
		t.Errorf("FAIL explicit structuredContent on isError: %s", raw)
	}
}

// FA28: a concrete Out declares an inferred outputSchema and its results are
// validated, after every middleware transformation.
func TestOutputSchemaInferredFromOut(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "counted"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, searchOutput, error) {
			return nil, searchOutput{Count: 2}, nil
		}); err != nil {
		t.Fatal(err)
	}
	var corrupt atomic.Bool
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			result, err := next(ctx, method, request)
			if call, ok := result.(*p.CallToolResult); ok && corrupt.Load() {
				call.StructuredContent = p.Present(jsontext.Value(`{"count":"two"}`))
			}
			return result, err
		}
	}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	tools, err := client.ListTools(ctx)
	if err != nil || len(tools.Tools) != 1 || tools.Tools[0].OutputSchema == nil {
		t.Fatalf("FAIL concrete Out declared no outputSchema: %v %v", tools, err)
	}
	if schema := canonicalJSON(t, wire(t, tools.Tools[0].OutputSchema)); !strings.Contains(schema, `"count":{"type":"integer"}`) {
		t.Errorf("FAIL inferred outputSchema: %s", schema)
	}
	if result, err := client.CallTool(ctx, "counted", nil); err != nil || isError(result) {
		t.Errorf("FAIL conforming output rejected: %v %v", result, err)
	}
	corrupt.Store(true)
	if result, err := client.CallTool(ctx, "counted", nil); err == nil {
		t.Errorf("FAIL output violating the inferred schema emitted: %v", result)
	}
}

// FA28: Out = any declares no outputSchema.
func TestOutAnyDeclaresNone(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "free"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return nil, map[string]any{"x": 1}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	tools, err := client.ListTools(consumerDeadline(t))
	if err != nil || len(tools.Tools) != 1 {
		t.Fatalf("FAIL list: %v %v", tools, err)
	}
	if tools.Tools[0].OutputSchema != nil {
		t.Errorf("FAIL Out=any declared an outputSchema: %s", wire(t, tools.Tools[0].OutputSchema))
	}
}

// FA02 (settled by Phase 0 S2, pinned here for magictools): a raw
// registration with an explicit schema receives the argument bytes exactly.
func TestConsumerRawToolLossless(t *testing.T) {
	server := consumerServer(t, nil)
	var got atomic.Value
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "proxy", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, _ *mcp.ToolRequest, arguments jsontext.Value) (*p.CallToolResult, any, error) {
			got.Store(string(arguments))
			return nil, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	arguments := map[string]any{"big": json.Number("9007199254740993"), "dec": json.Number("0.123456789012345678901234567890"), "unknown": map[string]any{"deep": json.Number("-12345678901234567890")}}
	if _, err := client.CallTool(consumerDeadline(t), "proxy", arguments); err != nil {
		t.Fatal(err)
	}
	want := `{"big":9007199254740993,"dec":0.123456789012345678901234567890,"unknown":{"deep":-12345678901234567890}}`
	if received, _ := got.Load().(string); canonicalJSON(t, received) != want {
		t.Errorf("FAIL raw arguments altered: %s", received)
	}
}

// FA03: tools/list order is deterministic: sorted by name, whatever the
// registration order, identical across calls.
func TestToolsListDeterministicOrder(t *testing.T) {
	server := consumerServer(t, nil)
	names := []string{"zeta", "alpha", "mu", "beta.two", "beta-one", "Zulu", "delta_9"}
	for _, name := range names {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				return nil, nil, nil
			}); err != nil {
			t.Fatal(err)
		}
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	want := slices.Sorted(slices.Values(names))
	for attempt := range 3 {
		tools, err := client.ListTools(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, tool := range tools.Tools {
			got = append(got, tool.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("FAIL attempt %d order %v, want %v", attempt, got, want)
		}
	}
}
