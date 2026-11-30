package mcp_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const exactStructured = `{"big":9007199254740993,"dec":0.123456789012345678901234567890,"neg":-12345678901234567890}`

// exactServer serves one raw tool whose structuredContent needs exact numbers
// and records any request _meta key naming the library's private marker.
func exactServer(t *testing.T, leaked *sync.Map) *mcp.Server {
	t.Helper()
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "exact", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, request *mcp.ToolRequest, _ jsontext.Value) (*p.CallToolResult, any, error) {
			for key := range request.Params.Meta.Additional {
				leaked.Store(key, true)
			}
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","content":[],"structuredContent":`+exactStructured+`}`), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

func httpPair(t *testing.T, server *mcp.Server, serverOptions *mcp.HTTPServerOptions, clientOptions *transport.HTTPClientOptions, options *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	handler, err := server.HTTPHandler(serverOptions)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	handle, err := transport.HTTPClient(listener.URL, clientOptions)
	if err != nil {
		t.Fatal(err)
	}
	configured := mcp.ClientOptions{}
	if options != nil {
		configured = *options
	}
	configured.Implementation = &p.Implementation{Name: "http-consumer", Version: "1"}
	client, err := mcp.NewClient(&configured)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(consumerDeadline(t), handle)
	if err != nil {
		t.Fatalf("FAIL HTTP connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// FA25: the client restores structuredContent from the raw result bytes, so
// integers above 2^53 and long decimals arrive exactly, on every transport.
func TestClientStructuredContentExact(t *testing.T) {
	sessions := map[string]func(*mcp.Server) *mcp.ClientSession{
		"memory": func(server *mcp.Server) *mcp.ClientSession {
			client, _ := consumerPair(t, server, nil)
			return client
		},
		"http-json": func(server *mcp.Server) *mcp.ClientSession {
			return httpPair(t, server, &mcp.HTTPServerOptions{JSONResponse: true}, nil, nil)
		},
		"http-sse": func(server *mcp.Server) *mcp.ClientSession {
			return httpPair(t, server, &mcp.HTTPServerOptions{}, nil, nil)
		},
	}
	for name, connect := range sessions {
		t.Run(name, func(t *testing.T) {
			leaked := &sync.Map{}
			client := connect(exactServer(t, leaked))
			ctx := consumerDeadline(t)
			for range 3 {
				result, err := client.CallTool(ctx, "exact", nil)
				if err != nil {
					t.Fatal(err)
				}
				raw, ok := result.StructuredContent.Get()
				if !ok || canonicalJSON(t, string(raw)) != canonicalJSON(t, exactStructured) {
					t.Errorf("FAIL structuredContent not exact: %s", raw)
				}
			}
			leaked.Range(func(key, _ any) bool {
				t.Errorf("FAIL private marker reached the server: %v", key)
				return true
			})
		})
	}
}

const foreignTools = `[` +
	`{"name":"plain","inputSchema":{"type":"object"}},` +
	`{"name":"keywords","inputSchema":{"type":"object","x-vendor":{"deep":[1,2]},"properties":{"n":{"type":"integer","maximum":9007199254740993}}}},` +
	`{"name":"noType","inputSchema":{"properties":{"a":{"type":"string"}}}},` +
	`{"name":"union","inputSchema":{"anyOf":[{"type":"object"},{"type":"null"}]}},` +
	`{"name":"boolOut","inputSchema":{"type":"object"},"outputSchema":true}]`

// foreignServer answers server/discover and tools/list with a fixed body.
func foreignServer(t *testing.T, tools string) string {
	t.Helper()
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &message)
		writer.Header().Set("Content-Type", "application/json")
		switch message.Method {
		case "server/discover":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}}`, message.ID)
		case "tools/list":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","ttlMs":0,"cacheScope":"private","tools":%s}}`, message.ID, tools)
		default:
			writer.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(listener.Close)
	return listener.URL
}

func foreignSession(t *testing.T, endpoint string, seen *diagnostics) *mcp.ClientSession {
	t.Helper()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "proxy", Version: "1"}, Diagnostics: seen.record})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(consumerDeadline(t), handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// GC01: foreign tool schemas are delivered exactly as sent, each
// nonconforming tool flagged by one diagnostic; the envelope stays strict.
func TestClientForeignSchemaDeliveredFlagged(t *testing.T) {
	seen := &diagnostics{}
	session := foreignSession(t, foreignServer(t, foreignTools), seen)
	ctx := consumerDeadline(t)
	result, err := session.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL foreign tools/list rejected: %v", err)
	}
	var sent []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(foreignTools), &sent); err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != len(sent) {
		t.Fatalf("FAIL delivered %d of %d tools", len(result.Tools), len(sent))
	}
	for index, tool := range result.Tools {
		var name string
		_ = json.Unmarshal(sent[index]["name"], &name)
		if tool.Name != name {
			t.Errorf("FAIL tool %d is %q, want %q", index, tool.Name, name)
		}
		if got, want := canonicalJSON(t, wire(t, tool.InputSchema)), canonicalJSON(t, string(sent[index]["inputSchema"])); got != want {
			t.Errorf("FAIL %s inputSchema altered:\n got %s\nwant %s", name, got, want)
		}
		if out, ok := sent[index]["outputSchema"]; ok {
			if got := canonicalJSON(t, wire(t, tool.OutputSchema)); got != canonicalJSON(t, string(out)) {
				t.Errorf("FAIL %s outputSchema altered: %s", name, got)
			}
		}
	}
	var flagged []string
	for _, event := range seen.snapshot() {
		if event.Event != mcp.DiagnosticForeignSchema || event.Detail == "" {
			t.Errorf("FAIL unexpected diagnostic: %+v", event)
			continue
		}
		flagged = append(flagged, event.Tool)
	}
	slices.Sort(flagged)
	if !slices.Equal(flagged, []string{"boolOut", "noType", "union"}) {
		t.Errorf("FAIL flagged tools %v, want boolOut, noType, union", flagged)
	}
	for name, tools := range map[string]string{
		"tools-not-array": `"many"`,
		"tool-no-name":    `[{"inputSchema":{"type":"object"}}]`,
		"tool-not-object": `[5]`,
	} {
		broken := foreignSession(t, foreignServer(t, tools), &diagnostics{})
		if listed, err := broken.ListTools(ctx); err == nil {
			t.Errorf("FAIL %s: malformed envelope accepted: %v", name, listed)
		}
	}
}

// FA30 with GC01: a tool excluded for an invalid x-mcp-header is reported
// through the same diagnostics.
func TestHTTPClientExcludedToolDiagnosed(t *testing.T) {
	tools := `[{"name":"good","inputSchema":{"type":"object","properties":{"region":{"type":"string","x-mcp-header":"Region"}}}},` +
		`{"name":"bad","inputSchema":{"type":"object","properties":{"nested":{"type":"object","x-mcp-header":"Nested"}}}}]`
	seen := &diagnostics{}
	session := foreignSession(t, foreignServer(t, tools), seen)
	result, err := session.ListTools(consumerDeadline(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 1 || result.Tools[0].Name != "good" {
		t.Errorf("FAIL exclusion: %v", result.Tools)
	}
	events := seen.snapshot()
	if len(events) != 1 || events[0].Event != mcp.DiagnosticToolExcluded || events[0].Tool != "bad" || events[0].Detail == "" {
		t.Errorf("FAIL exclusion diagnostic: %+v", events)
	}
}

const everyContent = `[` +
	`{"type":"text","text":"t","annotations":{"audience":["user"],"priority":0.5},"_meta":{"k":"v"}},` +
	`{"type":"image","data":"aGVsbG8=","mimeType":"image/png"},` +
	`{"type":"audio","data":"aGVsbG8=","mimeType":"audio/wav"},` +
	`{"type":"resource_link","uri":"mcp://magictools/raw/1","name":"raw","mimeType":"application/json","size":12,"_meta":{"sha256":"abc"}},` +
	`{"type":"resource","resource":{"uri":"file:///a.txt","mimeType":"text/plain","text":"hello"}},` +
	`{"type":"resource","resource":{"uri":"file:///b.bin","mimeType":"application/octet-stream","blob":"AAEC"}}]`

// GC04: every content type arrives unchanged.
func TestClientContentTypesRoundTrip(t *testing.T) {
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "content"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return ownedJSON[p.CallToolResult](t, `{"resultType":"complete","content":`+everyContent+`}`), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	for name, client := range map[string]*mcp.ClientSession{
		"memory": func() *mcp.ClientSession { c, _ := consumerPair(t, server, nil); return c }(),
		"http":   httpPair(t, server, nil, nil, nil),
	} {
		result, err := client.CallTool(consumerDeadline(t), "content", nil)
		if err != nil {
			t.Fatalf("FAIL %s: %v", name, err)
		}
		var sent []json.RawMessage
		if err := json.Unmarshal([]byte(everyContent), &sent); err != nil {
			t.Fatal(err)
		}
		if len(result.Content) != len(sent) {
			t.Fatalf("FAIL %s: %d of %d blocks", name, len(result.Content), len(sent))
		}
		for index, block := range result.Content {
			if got, want := canonicalJSON(t, wire(t, block)), canonicalJSON(t, string(sent[index])); got != want {
				t.Errorf("FAIL %s block %d altered:\n got %s\nwant %s", name, index, got, want)
			}
		}
	}
}

// GC04: paginated resources and templates are followed by the caller, each
// item once and in order.
func TestClientResourcePagination(t *testing.T) {
	server := consumerServer(t, &mcp.ServerOptions{PageSize: 1})
	read := func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
		return &p.ReadResourceResult{}, nil
	}
	for _, name := range []string{"r1", "r2", "r3"} {
		if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: name, URI: "file:///" + name}, read); err != nil {
			t.Fatal(err)
		}
		if err := mcp.AddResourceTemplate(server, &mcp.ResourceTemplateRegistration{Name: "t" + name[1:], URITemplate: "file:///t" + name[1:] + "/{id}"}, read); err != nil {
			t.Fatal(err)
		}
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	var resources, templates []string
	var cursor *p.PaginatedRequestParams
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("FAIL resource pagination did not end")
		}
		page, err := client.ListResources(ctx, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, resource := range page.Resources {
			resources = append(resources, resource.Name)
		}
		next, ok := page.NextCursor.Get()
		if !ok {
			break
		}
		cursor = &p.PaginatedRequestParams{Cursor: p.Present(next)}
	}
	cursor = nil
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("FAIL template pagination did not end")
		}
		page, err := client.ListResourceTemplates(ctx, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, template := range page.ResourceTemplates {
			templates = append(templates, template.Name)
		}
		next, ok := page.NextCursor.Get()
		if !ok {
			break
		}
		cursor = &p.PaginatedRequestParams{Cursor: p.Present(next)}
	}
	if !slices.Equal(resources, []string{"r1", "r2", "r3"}) || !slices.Equal(templates, []string{"t1", "t2", "t3"}) {
		t.Errorf("FAIL pagination: resources %v templates %v", resources, templates)
	}
}
