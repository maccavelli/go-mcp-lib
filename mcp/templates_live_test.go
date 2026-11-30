package mcp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// templateServer serves one RFC 6570 template whose handler echoes the
// expanded URI, failing for the "broken" log.
func templateServer(t *testing.T, options *ServerOptions, calls *atomic.Int32) *Server {
	t.Helper()
	if options == nil {
		options = &ServerOptions{}
	}
	options.Implementation = &mcplib.Implementation{Name: "template-server", Version: "1.0.0"}
	server, err := NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	handler := func(_ context.Context, req *ResourceRequest) (*mcplib.ReadResourceResult, error) {
		calls.Add(1)
		if strings.HasSuffix(req.Params.URI, "/broken") {
			return nil, errors.New("log store unavailable")
		}
		item, err := mcplib.ReadResourceResultFieldsContentsItemFromTextResourceContents(mcplib.TextResourceContents{
			URI: req.Params.URI, Text: "log of " + strings.TrimPrefix(req.Params.URI, "file:///logs/"), MIMEType: mcplib.Present("text/plain")})
		if err != nil {
			return nil, err
		}
		return &mcplib.ReadResourceResult{Contents: []mcplib.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
	}
	if err := AddResourceTemplate(server, &ResourceTemplateRegistration{Name: "logs", URITemplate: "file:///logs/{name}",
		Description: "Application logs", MIMEType: "text/plain"}, handler); err != nil {
		t.Fatal(err)
	}
	return server
}

// TestResourceTemplateLive covers template discovery and reads that resolve
// through a template, the paths magictools depends on.
func TestResourceTemplateLive(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, templateServer(t, nil, &calls), nil)
	ctx := liveContext(t)

	listed, err := pair.client.ListResourceTemplates(ctx)
	if err != nil {
		t.Fatalf("FAIL ListResourceTemplates: %v", err)
	}
	if len(listed.ResourceTemplates) != 1 || listed.ResultType != "complete" || listed.CacheScope != "private" || listed.TTLMs != "0" {
		t.Fatalf("FAIL listed templates: %+v", listed)
	}
	template := listed.ResourceTemplates[0]
	if template.Name != "logs" || template.URITemplate != "file:///logs/{name}" || template.Description != "Application logs" || template.MIMEType != "text/plain" {
		t.Errorf("FAIL template declaration on the wire: %+v", template)
	}

	read, err := pair.client.ReadResource(ctx, "file:///logs/app")
	if err != nil {
		t.Fatalf("FAIL read through template: %v", err)
	}
	if len(read.Contents) != 1 {
		t.Fatalf("FAIL template read contents: %+v", read)
	}
	text, err := read.Contents[0].AsTextResourceContents()
	if err != nil || text.URI != "file:///logs/app" || text.Text != "log of app" {
		t.Errorf("FAIL template read: %+v %v", text, err)
	}

	if _, err := pair.client.ReadResource(ctx, "file:///logs/broken"); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL template handler failure: %v", err)
	}
	if _, err := pair.client.ReadResource(ctx, "file:///elsewhere/app"); !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL unmatched URI: %v", err)
	}
	if calls.Load() != 2 {
		t.Errorf("FAIL template handler calls: %d", calls.Load())
	}
	if _, err := pair.client.ReadResourceWithParams(ctx, nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil read parameters: %v", err)
	}
	if _, err := pair.client.ListResourceTemplates(ctx, nil, nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL two pagination parameter sets: %v", err)
	}
}

// TestCompletionLive covers argument completion for prompt and template
// references, the handler's typed view, and refusals.
func TestCompletionLive(t *testing.T) {
	var calls atomic.Int32
	seen := make(chan string, 4)
	completion := func(_ context.Context, req *RequestContext[mcplib.CompleteRequestParams]) (*mcplib.CompleteResult, error) {
		if req.Params.Argument.Value == "fail" {
			return nil, errors.New("index unavailable")
		}
		if prompt, err := req.Params.Ref.AsPromptReference(); err == nil {
			seen <- "prompt:" + prompt.Name + ":" + req.Params.Argument.Name
		} else if template, err := req.Params.Ref.AsResourceTemplateReference(); err == nil {
			seen <- "template:" + template.URI + ":" + req.Params.Argument.Name
		}
		return decodeOwned[mcplib.CompleteResult](t, `{"resultType":"complete","completion":{"values":["`+req.Params.Argument.Value+`-one","`+
			req.Params.Argument.Value+`-two"],"total":2,"hasMore":false}}`), nil
	}
	server := templateServer(t, &ServerOptions{Completion: completion}, &calls)
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)

	promptRef, err := mcplib.CompleteRequestParamsFieldsRefFromPromptReference(mcplib.PromptReference{Type: "ref/prompt", Name: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := pair.client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: promptRef,
		Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "topic", Value: "go"}})
	if err != nil {
		t.Fatalf("FAIL prompt completion: %v", err)
	}
	if !slices.Equal(result.Completion.Values, []string{"go-one", "go-two"}) || result.Completion.Total != mcplib.Present[mcplib.Number]("2") {
		t.Errorf("FAIL prompt completion values: %+v", result.Completion)
	}
	if got := <-seen; got != "prompt:brief:topic" {
		t.Errorf("FAIL completion handler view: %q", got)
	}

	templateRef, err := mcplib.CompleteRequestParamsFieldsRefFromResourceTemplateReference(mcplib.ResourceTemplateReference{Type: "ref/resource", URI: "file:///logs/{name}"})
	if err != nil {
		t.Fatal(err)
	}
	result, err = pair.client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: templateRef,
		Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "name", Value: "ap"}})
	if err != nil {
		t.Fatalf("FAIL template completion: %v", err)
	}
	if !slices.Equal(result.Completion.Values, []string{"ap-one", "ap-two"}) {
		t.Errorf("FAIL template completion values: %+v", result.Completion)
	}
	if got := <-seen; got != "template:file:///logs/{name}:name" {
		t.Errorf("FAIL template completion handler view: %q", got)
	}

	if _, err := pair.client.Complete(ctx, &mcplib.CompleteRequestParams{Ref: promptRef,
		Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "topic", Value: "fail"}}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL completion handler failure: %v", err)
	}
	if _, err := pair.client.Complete(ctx, nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil completion parameters: %v", err)
	}
	if _, err := pair.client.Complete(ctx, &mcplib.CompleteRequestParams{}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL completion without a reference: %v", err)
	}
	if len(seen) != 0 {
		t.Errorf("FAIL refused completion reached the handler")
	}
}

// TestCompletionUnavailable pins that a server without a completion handler
// refuses completion before any application code.
func TestCompletionUnavailable(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, templateServer(t, nil, &calls), nil)
	ref, err := mcplib.CompleteRequestParamsFieldsRefFromResourceTemplateReference(mcplib.ResourceTemplateReference{Type: "ref/resource", URI: "file:///logs/{name}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pair.client.Complete(liveContext(t), &mcplib.CompleteRequestParams{Ref: ref,
		Argument: mcplib.CompleteRequestParamsFieldsArgument{Name: "name", Value: "a"}}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL completion without a handler: %v", err)
	}
}

// TestDiscoverLive pins server/discover through the owned API: the served
// revisions, the declared capabilities and the instructions.
func TestDiscoverLive(t *testing.T) {
	var calls atomic.Int32
	pair := connectLive(t, templateServer(t, &ServerOptions{Instructions: "read logs by name"}, &calls), nil)
	result, err := pair.client.Discover(liveContext(t))
	if err != nil {
		t.Fatalf("FAIL Discover: %v", err)
	}
	if !slices.Contains(result.SupportedVersions, "2026-07-28") || result.ResultType != "complete" {
		t.Errorf("FAIL discovered versions: %+v", result)
	}
	if instructions, _ := result.Instructions.Get(); instructions != "read logs by name" {
		t.Errorf("FAIL discovered instructions: %q", instructions)
	}
	if _, resources := result.Capabilities.Resources.Get(); !resources {
		t.Errorf("FAIL discovered capabilities omit resources: %+v", result.Capabilities)
	}
	if _, tools := result.Capabilities.Tools.Get(); tools {
		t.Errorf("FAIL discovered capabilities declare undeclared tools: %+v", result.Capabilities)
	}
	if result.TTLMs != "0" {
		t.Errorf("FAIL discover result is cacheable: %q", result.TTLMs)
	}
}
