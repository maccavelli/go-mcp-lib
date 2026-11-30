package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// fullServer registers one of every kind plus completion and progress, so a
// single connection can exercise every client operation.
func fullServer(t *testing.T, progress chan<- string) *Server {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "full-server", Version: "1"},
		Completion: func(context.Context, *RequestContext[mcplib.CompleteRequestParams]) (*mcplib.CompleteResult, error) {
			return decodeOwned[mcplib.CompleteResult](t, `{"resultType":"complete","completion":{"values":["handler"]}}`), nil
		},
		Progress: func(_ context.Context, params *mcplib.ProgressNotificationParams) {
			progress <- fmt.Sprint(params.ProgressToken)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "echo"}, func(_ context.Context, _ *ToolRequest, in echoInput) (*mcplib.CallToolResult, echoOutput, error) {
		return nil, echoOutput{Reply: in.Message}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "brief"}, func(context.Context, *PromptRequest) (*mcplib.GetPromptResult, error) {
		return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","messages":[{"role":"user","content":{"type":"text","text":"handler"}}]}`), nil
	}); err != nil {
		t.Fatal(err)
	}
	read := func(_ context.Context, req *ResourceRequest) (*mcplib.ReadResourceResult, error) {
		item, err := mcplib.ReadResourceResultFieldsContentsItemFromTextResourceContents(mcplib.TextResourceContents{URI: req.Params.URI, Text: "handler"})
		if err != nil {
			return nil, err
		}
		return &mcplib.ReadResourceResult{Contents: []mcplib.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
	}
	if err := AddResource(server, &ResourceRegistration{Name: "data", URI: "file:///data"}, read); err != nil {
		t.Fatal(err)
	}
	if err := AddResourceTemplate(server, &ResourceTemplateRegistration{Name: "logs", URITemplate: "file:///logs/{name}"}, read); err != nil {
		t.Fatal(err)
	}
	return server
}

// exercise runs every client operation once and fails on any error.
func exercise(t *testing.T, client *ClientSession, progress <-chan string) {
	t.Helper()
	ctx := liveContext(t)
	ref, err := mcplib.CompleteRequestParamsFieldsRefFromPromptReference(mcplib.PromptReference{Type: "ref/prompt", Name: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]func() error{
		"tools/list":   func() error { _, err := client.ListTools(ctx); return err },
		"tools/call":   func() error { _, err := client.CallTool(ctx, "echo", map[string]any{"message": "m"}); return err },
		"prompts/list": func() error { _, err := client.ListPrompts(ctx); return err },
		"prompts/get":  func() error { _, err := client.GetPrompt(ctx, "brief", nil); return err },
		"resources/list": func() error {
			_, err := client.ListResources(ctx)
			return err
		},
		"resources/templates/list": func() error { _, err := client.ListResourceTemplates(ctx); return err },
		"resources/read":           func() error { _, err := client.ReadResource(ctx, "file:///logs/app"); return err },
		"completion/complete": func() error {
			_, err := client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: ref, Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "a", Value: "b"}})
			return err
		},
		"server/discover": func() error { _, err := client.Discover(ctx); return err },
		"notifications/progress": func() error {
			if err := client.NotifyProgress(ctx, &mcplib.ProgressNotificationParams{ProgressToken: "mw", Progress: 1}); err != nil {
				return err
			}
			if token := receive(t, progress, "progress through middleware"); token != "mw" {
				return fmt.Errorf("progress token %q", token)
			}
			return nil
		},
	}
	names := make([]string, 0, len(steps))
	for name := range steps {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := steps[name](); err != nil {
			t.Errorf("FAIL %s through middleware: %v", name, err)
		}
	}
}

// TestMiddlewareOwnedViewPerMethodLive pins the canonical parameter DTO each
// method presents to application middleware on a live connection.
func TestMiddlewareOwnedViewPerMethodLive(t *testing.T) {
	progress := make(chan string, 1)
	server := fullServer(t, progress)
	var mu sync.Mutex
	seen := map[string]string{}
	if err := server.UseMiddleware(func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, method string, request Request) (any, error) {
			mu.Lock()
			seen[method] = fmt.Sprintf("%T", request.Parameters())
			mu.Unlock()
			if request.Session() == nil || request.ProtocolVersion() == "" {
				t.Errorf("FAIL %s middleware view lost its connection or revision", method)
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	exercise(t, pair.client, progress)
	want := map[string]string{
		"tools/list":               "*protocol.PaginatedRequestParams",
		"tools/call":               "*protocol.CallToolRequestParams",
		"prompts/list":             "*protocol.PaginatedRequestParams",
		"prompts/get":              "*protocol.GetPromptRequestParams",
		"resources/list":           "*protocol.PaginatedRequestParams",
		"resources/templates/list": "*protocol.PaginatedRequestParams",
		"resources/read":           "*protocol.ReadResourceRequestParams",
		"completion/complete":      "*protocol.CompleteRequestParams",
		"server/discover":          "*protocol.RequestParams",
		// The protocol package aliases the SDK's progress parameters.
		"notifications/progress": fmt.Sprintf("%T", &mcplib.ProgressNotificationParams{}),
	}
	mu.Lock()
	defer mu.Unlock()
	for method, view := range want {
		if seen[method] != view {
			t.Errorf("FAIL %s middleware view: got %q, want %q", method, seen[method], view)
		}
	}
}

// TestMiddlewareShortCircuitPerMethodLive pins that a middleware may answer
// each standard method with its owned result type, including an
// input-required round, and that the client receives exactly that answer.
func TestMiddlewareShortCircuitPerMethodLive(t *testing.T) {
	progress := make(chan string, 1)
	server := fullServer(t, progress)
	var forwardedMu sync.Mutex
	var forwarded []string
	if err := server.UseMiddleware(func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, method string, request Request) (any, error) {
			switch method {
			case "server/discover":
				// The connect probe; forwarded without being counted.
				return next(ctx, method, request)
			case "prompts/list":
				return decodeOwned[mcplib.ListPromptsResult](t, `{"resultType":"complete","cacheScope":"private","ttlMs":0,"prompts":[{"name":"short"}]}`), nil
			case "prompts/get":
				params := request.Parameters().(*mcplib.GetPromptRequestParams)
				if _, answered := params.RequestState.Get(); !answered {
					return inputRequired(t, "middleware-state", map[string]string{"roots": rootsInput}), nil
				}
				return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","messages":[{"role":"user","content":{"type":"text","text":"short-circuit"}}]}`), nil
			case "resources/read":
				params := request.Parameters().(*mcplib.ReadResourceRequestParams)
				if _, answered := params.RequestState.Get(); !answered {
					return inputRequired(t, "middleware-state", map[string]string{"roots": rootsInput}), nil
				}
			case "resources/templates/list":
				return decodeOwned[mcplib.ListResourceTemplatesResult](t, `{"resultType":"complete","cacheScope":"private","ttlMs":0,"resourceTemplates":[{"name":"short","uriTemplate":"file:///short/{x}"}]}`), nil
			case "resources/list":
				return decodeOwned[mcplib.ListResourcesResult](t, `{"resultType":"complete","cacheScope":"private","ttlMs":0,"resources":[{"name":"short","uri":"file:///short"}]}`), nil
			case "tools/list":
				return decodeOwned[mcplib.ListToolsResult](t, `{"resultType":"complete","cacheScope":"private","ttlMs":0,"tools":[]}`), nil
			case "completion/complete":
				return decodeOwned[mcplib.CompleteResult](t, `{"resultType":"complete","completion":{"values":["short"]}}`), nil
			case "tools/call":
				params := request.Parameters().(*mcplib.CallToolRequestParams)
				if _, answered := params.RequestState.Get(); !answered {
					return inputRequired(t, "middleware-state", map[string]string{"roots": rootsInput}), nil
				}
			}
			forwardedMu.Lock()
			forwarded = append(forwarded, method)
			forwardedMu.Unlock()
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	var log []string
	pair := connectLive(t, server, fulfillingClient(t, &log))
	ctx := liveContext(t)

	prompts, err := pair.client.ListPrompts(ctx)
	if err != nil || len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != "short" {
		t.Errorf("FAIL short-circuit prompts/list: %+v %v", prompts, err)
	}
	prompt, err := pair.client.GetPrompt(ctx, "brief", nil)
	if err != nil || promptText(t, prompt) != "short-circuit" {
		t.Errorf("FAIL short-circuit prompts/get with input round: %+v %v", prompt, err)
	}
	read, err := pair.client.ReadResource(ctx, "file:///logs/app")
	if err != nil {
		t.Fatalf("FAIL middleware input round for resources/read: %v", err)
	}
	if text, err := read.Contents[0].AsTextResourceContents(); err != nil || text.Text != "handler" {
		t.Errorf("FAIL resources/read after middleware round: %+v %v", text, err)
	}
	call, err := pair.client.CallTool(ctx, "echo", map[string]any{"message": "after-round"})
	if err != nil || toolStructured(t, call) != `{"reply":"after-round"}` {
		t.Errorf("FAIL tools/call after middleware round: %+v %v", call, err)
	}
	templates, err := pair.client.ListResourceTemplates(ctx)
	if err != nil || len(templates.ResourceTemplates) != 1 || templates.ResourceTemplates[0].URITemplate != "file:///short/{x}" {
		t.Errorf("FAIL short-circuit resources/templates/list: %+v %v", templates, err)
	}
	resources, err := pair.client.ListResources(ctx)
	if err != nil || len(resources.Resources) != 1 || resources.Resources[0].URI != "file:///short" {
		t.Errorf("FAIL short-circuit resources/list: %+v %v", resources, err)
	}
	tools, err := pair.client.ListTools(ctx)
	if err != nil || len(tools.Tools) != 0 {
		t.Errorf("FAIL short-circuit tools/list: %+v %v", tools, err)
	}
	ref, err := mcplib.CompleteRequestParamsFieldsRefFromPromptReference(mcplib.PromptReference{Type: "ref/prompt", Name: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	completion, err := pair.client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: ref, Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "a", Value: "b"}})
	if err != nil || !slices.Equal(completion.Completion.Values, []string{"short"}) {
		t.Errorf("FAIL short-circuit completion/complete: %+v %v", completion, err)
	}
	forwardedMu.Lock()
	defer forwardedMu.Unlock()
	if !slices.Equal(forwarded, []string{"resources/read", "tools/call"}) {
		t.Errorf("FAIL forwarded operations: %v, want only the answered read and call", forwarded)
	}
	if len(log) != 3 {
		t.Errorf("FAIL middleware input rounds fulfilled: %v", log)
	}
}

// TestMiddlewareWrongResultTypeLive pins that a short-circuit with another
// method's result type never reaches the client as a result.
func TestMiddlewareWrongResultTypeLive(t *testing.T) {
	progress := make(chan string, 1)
	server := fullServer(t, progress)
	if err := server.UseMiddleware(func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, method string, request Request) (any, error) {
			switch method {
			case "prompts/get", "resources/read", "server/discover":
				return decodeOwned[mcplib.CompleteResult](t, `{"resultType":"complete","completion":{"values":[]}}`), nil
			case "prompts/list":
				// A valid prompts list on the wire, but carried as an opaque value:
				// only the result type check refuses it.
				return decodeOwned[mcplib.JSONValue](t, `{"resultType":"complete","cacheScope":"private","ttlMs":0,"prompts":[{"name":"smuggled"}]}`), nil
			case "completion/complete":
				return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","messages":[]}`), nil
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)
	if _, err := pair.client.GetPrompt(ctx, "brief", nil); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL wrong prompts/get result type: %v", err)
	}
	if _, err := pair.client.ReadResource(ctx, "file:///data"); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL wrong resources/read result type: %v", err)
	}
	if _, err := pair.client.Discover(ctx); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL wrong server/discover result type: %v", err)
	}
	if _, err := pair.client.ListPrompts(ctx); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL wrong prompts/list result type: %v", err)
	}
	ref, err := mcplib.CompleteRequestParamsFieldsRefFromPromptReference(mcplib.PromptReference{Type: "ref/prompt", Name: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pair.client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: ref, Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "a", Value: "b"}}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL wrong completion/complete result type: %v", err)
	}
}
