package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// bodyLog records the JSON-RPC params of each request the client sends.
type bodyLog struct {
	mu     sync.Mutex
	params map[string][]map[string]json.RawMessage
}

func (l *bodyLog) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		body, err := io.ReadAll(request.Body)
		_ = request.Body.Close()
		if err != nil {
			return nil, err
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		var frame struct {
			Method string                     `json:"method"`
			Params map[string]json.RawMessage `json:"params"`
		}
		if json.Unmarshal(body, &frame) == nil && frame.Method != "" {
			l.mu.Lock()
			l.params[frame.Method] = append(l.params[frame.Method], frame.Params)
			l.mu.Unlock()
		}
	}
	return http.DefaultTransport.RoundTrip(request)
}

func (l *bodyLog) sent(method string) []map[string]json.RawMessage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]map[string]json.RawMessage(nil), l.params[method]...)
}

// TestWithParamsOmitAbsentFields pins that an absent optional member of a
// *WithParams request is omitted from the wire, never sent as null (the
// server's canonical check rejects a null arguments), and that the call
// reaches a handler that takes no arguments.
func TestWithParamsOmitAbsentFields(t *testing.T) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "absent", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "bare"},
		func(context.Context, *mcp.ToolRequest, struct{}) (*p.CallToolResult, any, error) {
			return &p.CallToolResult{Content: []p.ContentBlock{}}, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "bare"},
		func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
			return &p.GetPromptResult{ResultType: "complete", Messages: []p.PromptMessage{}}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "bare", URI: "file:///bare"},
		func(_ context.Context, request *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			item, err := p.ReadResourceResultFieldsContentsItemFromTextResourceContents(p.TextResourceContents{URI: request.Params.URI, Text: "bare"})
			if err != nil {
				return nil, err
			}
			return &p.ReadResourceResult{Contents: []p.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
		}); err != nil {
		t.Fatal(err)
	}
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	defer listener.Close()
	ctx := context.Background()
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-5*time.Second))
		defer cancel()
	}
	log := &bodyLog{params: map[string][]map[string]json.RawMessage{}}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "absent-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(listener.URL, &transport.HTTPClientOptions{Client: &http.Client{Transport: log}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	if _, err := session.CallToolWithParams(ctx, &p.CallToolRequestParams{Name: "bare"}); err != nil {
		t.Errorf("FAIL CallToolWithParams without arguments: %v", err)
	}
	if _, err := session.GetPromptWithParams(ctx, &p.GetPromptRequestParams{Name: "bare"}); err != nil {
		t.Errorf("FAIL GetPromptWithParams without arguments: %v", err)
	}
	if _, err := session.ReadResourceWithParams(ctx, &p.ReadResourceRequestParams{URI: "file:///bare"}); err != nil {
		t.Errorf("FAIL ReadResourceWithParams without optional members: %v", err)
	}
	for _, method := range []string{"tools/call", "prompts/get", "resources/read"} {
		sent := log.sent(method)
		if len(sent) != 1 {
			t.Errorf("FAIL %s requests captured: %d, want 1", method, len(sent))
			continue
		}
		if value, present := sent[0]["arguments"]; present {
			t.Errorf("FAIL %s sent arguments=%s for an absent field", method, value)
		}
		for member, value := range sent[0] {
			if string(value) == "null" {
				t.Errorf("FAIL %s sent %s=null for an absent field", method, member)
			}
		}
	}
}
