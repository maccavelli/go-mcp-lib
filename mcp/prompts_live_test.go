package mcp

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// promptServer registers the "brief" prompt (required topic, optional tone)
// and a second prompt, and counts handler invocations.
func promptServer(t *testing.T, options *ServerOptions, calls *atomic.Int32) *Server {
	t.Helper()
	if options == nil {
		options = &ServerOptions{}
	}
	options.Implementation = &mcplib.Implementation{Name: "prompt-server", Version: "1.0.0"}
	server, err := NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	brief := func(_ context.Context, req *PromptRequest) (*mcplib.GetPromptResult, error) {
		calls.Add(1)
		arguments, _ := req.Params.Arguments.Get()
		if arguments.Additional["topic"] == "fail" {
			return nil, errors.New("prompt backend unavailable")
		}
		if req.Session() == nil || req.ProtocolVersion() == "" {
			t.Error("FAIL prompt context lost its connection or revision")
		}
		return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","description":"brief on `+arguments.Additional["topic"]+`",`+
			`"messages":[{"role":"user","content":{"type":"text","text":"topic=`+arguments.Additional["topic"]+` tone=`+arguments.Additional["tone"]+`"}}]}`), nil
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "brief", Title: "Brief", Description: "Summarize a topic",
		Arguments: []*mcplib.PromptArgument{{Name: "topic", Required: true}, {Name: "tone"}}}, brief); err != nil {
		t.Fatal(err)
	}
	plain := func(context.Context, *PromptRequest) (*mcplib.GetPromptResult, error) {
		return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","messages":[]}`), nil
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "plain"}, plain); err != nil {
		t.Fatal(err)
	}
	return server
}

func promptText(t *testing.T, result *mcplib.GetPromptResult) string {
	t.Helper()
	if result == nil || len(result.Messages) != 1 {
		t.Fatalf("FAIL prompt messages: %+v", result)
	}
	text, err := result.Messages[0].Content.AsTextContent()
	if err != nil {
		t.Fatalf("FAIL prompt content is not text: %v", err)
	}
	return text.Text
}

// TestPromptListAndGetLive covers the owned prompt surface over a real
// connection: declaration on the wire, argument delivery, the result shape and
// the per-request metadata the client attaches.
func TestPromptListAndGetLive(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, promptServer(t, nil, &calls), nil)
	ctx := liveContext(t)

	listed, err := pair.client.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("FAIL ListPrompts: %v", err)
	}
	if len(listed.Prompts) != 2 || listed.ResultType != "complete" || listed.CacheScope != "private" || listed.TTLMs != "0" {
		t.Fatalf("FAIL listed prompts: %+v", listed)
	}
	var brief *mcplib.Prompt
	for index := range listed.Prompts {
		if listed.Prompts[index].Name == "brief" {
			brief = &listed.Prompts[index]
		}
	}
	if brief == nil || brief.Title != "Brief" || brief.Description != "Summarize a topic" || len(brief.Arguments) != 2 ||
		brief.Arguments[0].Name != "topic" || !brief.Arguments[0].Required || brief.Arguments[1].Required {
		t.Fatalf("FAIL brief declaration on the wire: %+v", brief)
	}

	result, err := pair.client.GetPrompt(ctx, "brief", map[string]string{"topic": "go", "tone": "dry"})
	if err != nil {
		t.Fatalf("FAIL GetPrompt: %v", err)
	}
	if got := promptText(t, result); got != "topic=go tone=dry" {
		t.Errorf("FAIL prompt arguments not delivered: %q", got)
	}
	if description, _ := result.Description.Get(); description != "brief on go" || result.ResultType != "complete" {
		t.Errorf("FAIL prompt result shape: %+v", result)
	}

	params := &mcplib.GetPromptRequestParams{Name: "brief",
		Arguments: mcplib.Present(mcplib.GetPromptRequestParamsFieldsArguments{Additional: map[string]string{"topic": "params"}})}
	viaParams, err := pair.client.GetPromptWithParams(ctx, params)
	if err != nil {
		t.Fatalf("FAIL GetPromptWithParams: %v", err)
	}
	if got := promptText(t, viaParams); got != "topic=params tone=" {
		t.Errorf("FAIL GetPromptWithParams arguments: %q", got)
	}
	if calls.Load() != 2 {
		t.Errorf("FAIL prompt handler calls: %d", calls.Load())
	}
}

// TestPromptGetRejections pins each refusal's kind and that refused requests
// never reach the application handler.
func TestPromptGetRejections(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, promptServer(t, nil, &calls), nil)
	ctx := liveContext(t)

	if _, err := pair.client.GetPrompt(ctx, "brief", map[string]string{"tone": "dry"}); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL missing required argument: %v", err)
	}
	if _, err := pair.client.GetPrompt(ctx, "absent", nil); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL unregistered prompt: %v", err)
	}
	if calls.Load() != 0 {
		t.Errorf("FAIL refused prompt reached the handler %d times", calls.Load())
	}
	if _, err := pair.client.GetPrompt(ctx, "brief", map[string]string{"topic": "fail"}); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL handler failure not surfaced: %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("FAIL failing handler calls: %d", calls.Load())
	}
	for name, params := range map[string]*mcplib.GetPromptRequestParams{"nil": nil, "unnamed": {}} {
		if _, err := pair.client.GetPromptWithParams(ctx, params); !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL %s prompt parameters: %v", name, err)
		}
	}
	if _, err := pair.client.GetPrompt(ctx, "", nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL empty prompt name: %v", err)
	}
	if _, err := pair.client.ListPrompts(ctx, nil, nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL two pagination parameter sets: %v", err)
	}
}

// TestPromptPagination pins cursor round trips through the owned DTOs.
func TestPromptPagination(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, promptServer(t, &ServerOptions{PageSize: 1}, &calls), nil)
	ctx := liveContext(t)
	first, err := pair.client.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("FAIL first page: %v", err)
	}
	cursor, more := first.NextCursor.Get()
	if len(first.Prompts) != 1 || !more || cursor == "" {
		t.Fatalf("FAIL first page shape: %+v", first)
	}
	second, err := pair.client.ListPrompts(ctx, &mcplib.PaginatedRequestParams{Cursor: mcplib.Present(cursor)})
	if err != nil {
		t.Fatalf("FAIL second page: %v", err)
	}
	if len(second.Prompts) != 1 || second.Prompts[0].Name == first.Prompts[0].Name {
		t.Fatalf("FAIL second page repeats or is empty: %+v then %+v", first.Prompts, second.Prompts)
	}
	if _, last := second.NextCursor.Get(); last {
		t.Errorf("FAIL final page advertises another cursor: %+v", second)
	}
}

// TestPromptOperationsOnUnavailableSession pins the guard every operation
// shares for a handle with no live connection.
func TestPromptOperationsOnUnavailableSession(t *testing.T) {
	ctx := context.Background()
	for _, session := range []*ClientSession{nil, {}} {
		if _, err := session.ListPrompts(ctx); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL ListPrompts on unavailable session: %v", err)
		}
		if _, err := session.ListResourceTemplates(ctx); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL ListResourceTemplates on unavailable session: %v", err)
		}
		if _, err := session.GetPrompt(ctx, "brief", nil); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL GetPrompt on unavailable session: %v", err)
		}
		if _, err := session.Complete(ctx, &mcplib.CompleteRequestParams{}); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL Complete on unavailable session: %v", err)
		}
		if _, err := session.Discover(ctx); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL Discover on unavailable session: %v", err)
		}
		if err := session.NotifyProgress(ctx, &mcplib.ProgressNotificationParams{ProgressToken: "t"}); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL NotifyProgress on unavailable session: %v", err)
		}
		if _, err := session.Capabilities(); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL Capabilities on unavailable session: %v", err)
		}
		if _, err := session.CallToolWithParams(ctx, &mcplib.CallToolRequestParams{Name: "x"}); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL CallToolWithParams on unavailable session: %v", err)
		}
		if _, err := session.ReadResourceWithParams(ctx, &mcplib.ReadResourceRequestParams{URI: "file:///x"}); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL ReadResourceWithParams on unavailable session: %v", err)
		}
		if id := session.ID(); id != "" {
			t.Errorf("FAIL unavailable session has an identifier: %q", id)
		}
	}
}
