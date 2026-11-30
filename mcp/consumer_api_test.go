package mcp_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

func noopTool(t *testing.T, server *mcp.Server, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				return mcp.TextResult(name), nil, nil
			}); err != nil {
			t.Fatal(err)
		}
	}
}

func toolNames(t *testing.T, ctx context.Context, client *mcp.ClientSession) []string {
	t.Helper()
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL list tools: %v", err)
	}
	names := []string{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// diagnostics records Diagnostic events for assertions.
type diagnostics struct {
	mu     sync.Mutex
	events []mcp.Diagnostic
}

func (d *diagnostics) record(_ context.Context, event mcp.Diagnostic) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
}

func (d *diagnostics) snapshot() []mcp.Diagnostic {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.events)
}

// FA03: RemoveTools reaches a modern client through subscriptions/listen.
func TestConsumerRemoveToolsNotifiesModern(t *testing.T) {
	server := consumerServer(t, nil)
	noopTool(t, server, "keep", "drop")
	changed := make(chan struct{}, 8)
	acknowledged := make(chan struct{}, 1)
	client, _ := consumerPair(t, server, &mcp.ClientOptions{
		ToolsChanged: func(context.Context) { changed <- struct{}{} },
		SubscriptionsAcknowledged: func(context.Context, *mcp.RequestContext[p.SubscriptionsAcknowledgedNotificationParams]) {
			acknowledged <- struct{}{}
		},
	})
	ctx := consumerDeadline(t)
	select {
	case <-acknowledged:
	case <-ctx.Done():
		t.Fatal("FAIL subscriptions/listen was not acknowledged")
	}
	server.RemoveTools("drop")
	select {
	case <-changed:
	case <-ctx.Done():
		t.Fatal("FAIL tools list_changed not delivered to the modern client")
	}
	if names := toolNames(t, ctx, client); !slices.Equal(names, []string{"keep"}) {
		t.Errorf("FAIL tools after removal: %v", names)
	}
	if _, err := client.CallTool(ctx, "drop", nil); err == nil {
		t.Error("FAIL removed tool still callable")
	}
	if result, err := client.CallTool(ctx, "keep", nil); err != nil || resultText(t, result) != "keep" {
		t.Errorf("FAIL kept tool: %v %v", result, err)
	}
}

const legacyInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`

// FA03: RemoveTools reaches a legacy (2025-11-25) session as
// notifications/tools/list_changed, and the legacy list reflects it.
func TestConsumerRemoveToolsNotifiesLegacy(t *testing.T) {
	server := consumerServer(t, nil)
	noopTool(t, server, "keep", "drop")
	raw := rawServer(t, server)
	if reply := raw.exchange(t, legacyInitialize); reply["result"] == nil {
		t.Fatalf("FAIL legacy initialize: %s", reply["error"])
	}
	if _, err := raw.writer.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	server.RemoveTools("drop")
	frames := make(chan map[string]json.RawMessage, 1)
	go func() {
		line, err := raw.reader.ReadBytes('\n')
		var frame map[string]json.RawMessage
		if err == nil && json.Unmarshal(line, &frame) == nil {
			frames <- frame
		}
		close(frames)
	}()
	ctx := consumerDeadline(t)
	select {
	case frame := <-frames:
		if string(frame["method"]) != `"notifications/tools/list_changed"` {
			t.Fatalf("FAIL legacy session got %v, want tools list_changed", frame)
		}
	case <-ctx.Done():
		t.Fatal("FAIL tools list_changed not delivered to the legacy session")
	}
	reply := raw.exchange(t, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if json.Unmarshal(reply["result"], &listed) != nil || len(listed.Tools) != 1 || listed.Tools[0].Name != "keep" {
		t.Errorf("FAIL legacy list after removal: %s %s", reply["result"], reply["error"])
	}
}

// FA03: removing an unknown name, no names, or on a nil server is a no-op.
func TestRemoveToolsUnknownNoop(t *testing.T) {
	var absent *mcp.Server
	absent.RemoveTools("anything")
	server := consumerServer(t, nil)
	noopTool(t, server, "keep")
	server.RemoveTools()
	server.RemoveTools("ghost", "")
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	if names := toolNames(t, ctx, client); !slices.Equal(names, []string{"keep"}) {
		t.Errorf("FAIL tools after no-op removal: %v", names)
	}
	// A removed name may be registered again.
	server.RemoveTools("keep")
	noopTool(t, server, "keep")
	if result, err := client.CallTool(ctx, "keep", nil); err != nil || resultText(t, result) != "keep" {
		t.Errorf("FAIL re-registered tool: %v %v", result, err)
	}
}

// FA31 with FA03: removing every tool on a server that declares the tools
// capability lists empty; without the declaration the capability goes with
// the last registration.
func TestRemoveAllToolsListsEmpty(t *testing.T) {
	declared := consumerServer(t, &mcp.ServerOptions{DeclareTools: true})
	noopTool(t, declared, "a", "b")
	client, _ := consumerPair(t, declared, nil)
	ctx := consumerDeadline(t)
	declared.RemoveTools("a", "b")
	if names := toolNames(t, ctx, client); len(names) != 0 {
		t.Errorf("FAIL declared server after removing all: %v", names)
	}
	bare := consumerServer(t, nil)
	noopTool(t, bare, "a")
	bare.RemoveTools("a")
	var failure struct {
		Code int `json:"code"`
	}
	if reply := rawServer(t, bare).call(t, "tools/list"); json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32601 {
		t.Errorf("FAIL undeclared server after removing all: %s %s", reply["error"], reply["result"])
	}
}

// FA24: a call in flight when its tool is removed completes on its original
// handler and output schema; a call admitted after removal is unknown-tool.
func TestRemoveToolsInFlight(t *testing.T) {
	server := consumerServer(t, nil)
	started := make(chan struct{})
	var once sync.Once
	release := make(chan struct{})
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "slow"},
		func(ctx context.Context, _ *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, searchOutput, error) {
			once.Do(func() { close(started) })
			select {
			case <-release:
			case <-ctx.Done():
				return nil, searchOutput{}, ctx.Err()
			}
			return nil, searchOutput{Count: 5}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	type outcome struct {
		result *p.CallToolResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := client.CallTool(ctx, "slow", nil)
		done <- outcome{result, err}
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("FAIL in-flight call never started")
	}
	server.RemoveTools("slow")
	raw := rawServer(t, server)
	reply := raw.exchange(t, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"slow","arguments":{},`+modernMeta+`}}`)
	var failure struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32602 || !strings.Contains(failure.Message, "Unknown tool") {
		t.Errorf("FAIL call after removal: want -32602 Unknown tool, got %s %s", reply["error"], reply["result"])
	}
	// A replacement under the same name declares an incompatible output; the
	// in-flight call keeps the schema it was admitted under.
	type other struct {
		Label string `json:"label"`
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "slow"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, other, error) {
			return nil, other{Label: "new"}, nil
		}); err != nil {
		t.Fatal(err)
	}
	close(release)
	var got outcome
	select {
	case got = <-done:
	case <-ctx.Done():
		t.Fatal("FAIL in-flight call never completed")
	}
	if got.err != nil || isError(got.result) {
		t.Fatalf("FAIL in-flight call did not complete: %v %v", got.result, got.err)
	}
	if raw, ok := got.result.StructuredContent.Get(); !ok || canonicalJSON(t, string(raw)) != `{"count":5}` {
		t.Errorf("FAIL in-flight call did not finish on its original handler: %s", raw)
	}
	result, err := client.CallTool(ctx, "slow", nil)
	if err != nil {
		t.Fatalf("FAIL replacement call: %v", err)
	}
	if raw, _ := result.StructuredContent.Get(); canonicalJSON(t, string(raw)) != `{"label":"new"}` {
		t.Errorf("FAIL replacement handler: %s", raw)
	}
}

// FA07: a panicking tool handler becomes a sanitized isError result plus a
// private diagnostic; the panic value never reaches the client.
func TestConsumerHandlerPanicRecovered(t *testing.T) {
	seen := &diagnostics{}
	server := consumerServer(t, &mcp.ServerOptions{Diagnostics: seen.record})
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "boom"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, searchOutput, error) {
			panic("secret-token-4711")
		}); err != nil {
		t.Fatal(err)
	}
	noopTool(t, server, "after")
	client, serverSession := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	result, err := client.CallTool(ctx, "boom", nil)
	if err != nil {
		t.Fatalf("FAIL panic surfaced as a protocol error: %v", err)
	}
	body := wire(t, result)
	if !isError(result) || strings.Contains(body, "secret-token") || strings.Contains(body, "structuredContent") {
		t.Errorf("FAIL panic result: %s", body)
	}
	if !strings.Contains(resultText(t, result), "panic") {
		t.Errorf("FAIL panic result text not actionable: %s", body)
	}
	events := seen.snapshot()
	if len(events) != 1 || events[0].Event != mcp.DiagnosticToolPanic || events[0].Tool != "boom" ||
		events[0].Cause == nil || !strings.Contains(fmt.Sprint(events[0].Cause), "secret-token-4711") {
		t.Errorf("FAIL panic diagnostic: %+v", events)
	}
	if result, err := client.CallTool(ctx, "after", nil); err != nil || resultText(t, result) != "after" {
		t.Errorf("FAIL session after panic: %v %v", result, err)
	}
	if err := serverSession.Err(); err != nil {
		t.Errorf("FAIL server session ended by a panic: %v", err)
	}
}

// FA07: panics outside tool handlers (prompts, resources, middleware) are a
// sanitized -32603 error and a private diagnostic; the session survives.
func TestHandlerPanicOutsideToolsRecovered(t *testing.T) {
	seen := &diagnostics{}
	server := consumerServer(t, &mcp.ServerOptions{Diagnostics: seen.record})
	if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "bad"},
		func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) { panic("prompt-secret") }); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "bad", URI: "file:///bad"},
		func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) { panic("resource-secret") }); err != nil {
		t.Fatal(err)
	}
	noopTool(t, server, "after", "trap")
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "trap" {
				panic("middleware-secret")
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	raw := rawServer(t, server)
	for name, frame := range map[string]string{
		"prompt":     `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"bad",` + modernMeta + `}}`,
		"resource":   `{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"file:///bad",` + modernMeta + `}}`,
		"middleware": `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"trap","arguments":{},` + modernMeta + `}}`,
	} {
		reply := raw.exchange(t, frame)
		var failure struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32603 || strings.Contains(failure.Message, "secret") {
			t.Errorf("FAIL %s panic reply: %s %s", name, reply["error"], reply["result"])
		}
	}
	reply := raw.exchange(t, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"after","arguments":{},`+modernMeta+`}}`)
	if reply["result"] == nil {
		t.Errorf("FAIL session after panics: %s", reply["error"])
	}
	events := seen.snapshot()
	if len(events) != 3 {
		t.Fatalf("FAIL want three diagnostics, got %+v", events)
	}
	for _, event := range events {
		if event.Event != mcp.DiagnosticHandlerPanic || !strings.Contains(fmt.Sprint(event.Cause), "secret") {
			t.Errorf("FAIL diagnostic: %+v", event)
		}
	}
}

// FA29: result helpers build spec-shaped results.
func TestResultHelpers(t *testing.T) {
	if body := canonicalJSON(t, wire(t, mcp.TextResult("hello"))); body != `{"content":[{"text":"hello","type":"text"}],"resultType":"complete"}` {
		t.Errorf("FAIL TextResult: %s", body)
	}
	if body := canonicalJSON(t, wire(t, mcp.ErrorResult("bad input"))); body != `{"content":[{"text":"bad input","type":"text"}],"isError":true,"resultType":"complete"}` {
		t.Errorf("FAIL ErrorResult: %s", body)
	}
	value := map[string]any{"big": json.Number("9007199254740993"), "name": "x", "list": []int{1, 2}}
	result, err := mcp.JSONResult(value)
	if err != nil {
		t.Fatal(err)
	}
	structured, ok := result.StructuredContent.Get()
	if !ok || canonicalJSON(t, string(structured)) != `{"big":9007199254740993,"list":[1,2],"name":"x"}` {
		t.Errorf("FAIL JSONResult structuredContent: %s", structured)
	}
	if text := resultText(t, result); canonicalJSON(t, text) != canonicalJSON(t, string(structured)) || isError(result) {
		t.Errorf("FAIL JSONResult text block %q does not match structuredContent", text)
	}
	if array, err := mcp.JSONResult([]string{"a"}); err != nil {
		t.Errorf("FAIL JSONResult rejected a non-object value: %v", err)
	} else if raw, _ := array.StructuredContent.Get(); string(raw) != `["a"]` {
		t.Errorf("FAIL JSONResult array: %s", raw)
	}
	if _, err := mcp.JSONResult(func() {}); err == nil {
		t.Error("FAIL JSONResult accepted an unencodable value")
	}
	// Live: the helpers pass the server's final result check and arrive exact.
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "json", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			return result, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "refuse"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.ErrorResult("refused"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	live, err := client.CallTool(ctx, "json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := live.StructuredContent.Get(); canonicalJSON(t, string(raw)) != `{"big":9007199254740993,"list":[1,2],"name":"x"}` {
		t.Errorf("FAIL JSONResult live structuredContent: %s", raw)
	}
	refused, err := client.CallTool(ctx, "refuse", nil)
	if err != nil || !isError(refused) || resultText(t, refused) != "refused" {
		t.Errorf("FAIL ErrorResult live: %v %v", refused, err)
	}
}
