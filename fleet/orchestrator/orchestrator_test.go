package orchestrator_test

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/fleet/orchestrator"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

func textResult(t *testing.T, texts ...string) *p.CallToolResult {
	t.Helper()
	result := &p.CallToolResult{ResultType: "complete"}
	for _, text := range texts {
		block, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: text})
		if err != nil {
			t.Fatal(err)
		}
		result.Content = append(result.Content, block)
	}
	return result
}

func signalOf(t *testing.T, result *p.CallToolResult) (orchestrator.Signal, bool) {
	t.Helper()
	meta, ok := result.Meta.Get()
	if !ok {
		return orchestrator.Signal{}, false
	}
	raw, ok := meta.Additional[orchestrator.MetaKey]
	if !ok {
		return orchestrator.Signal{}, false
	}
	var signal orchestrator.Signal
	if err := json.Unmarshal(raw, &signal); err != nil {
		t.Fatalf("FAIL signal is not a Signal object: %s: %v", raw, err)
	}
	return signal, true
}

func contentTexts(t *testing.T, result *p.CallToolResult) []string {
	t.Helper()
	var texts []string
	for _, block := range result.Content {
		text, err := block.AsTextContent()
		if err != nil {
			t.Fatalf("FAIL non-text content: %v", err)
		}
		texts = append(texts, text.Text)
	}
	return texts
}

func TestOwned(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "TRUE": false, "1": false, "false": false, "": false, " true": false} {
		t.Setenv(orchestrator.EnvOwned, value)
		if got := orchestrator.Owned(); got != want {
			t.Errorf("FAIL %s=%q: owned %v, want %v", orchestrator.EnvOwned, value, got, want)
		}
	}
	if orchestrator.EnvOwned != "MCP_ORCHESTRATOR_OWNED" {
		t.Errorf("FAIL environment variable renamed: %s", orchestrator.EnvOwned)
	}
}

// FA17: the signal travels in _meta under the prefixed key, never as content.
func TestFleetOrchestratorSignalMeta(t *testing.T) {
	result := textResult(t, "found 3 results")
	signal := orchestrator.Signal{Success: true, Confidence: 1, IntentContext: "search", Category: "search"}
	if err := orchestrator.Inject(result, signal); err != nil {
		t.Fatal(err)
	}
	if orchestrator.MetaKey != "io.github.maccavelli/orchestratorSignal" {
		t.Errorf("FAIL meta key: %s", orchestrator.MetaKey)
	}
	got, ok := signalOf(t, result)
	if !ok || got != signal {
		t.Errorf("FAIL signal in _meta: %+v present=%v, want %+v", got, ok, signal)
	}
	texts := contentTexts(t, result)
	if len(texts) != 1 || texts[0] != "found 3 results" {
		t.Errorf("FAIL content changed: %q", texts)
	}
	body, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "__orchestrator_signal") || strings.Count(string(body), "intent_context") != 1 {
		t.Errorf("FAIL signal not exactly once in _meta: %s", body)
	}
	raw, _ := result.Meta.Get()
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(raw.Additional[orchestrator.MetaKey], &fields); err != nil || len(fields) != 4 {
		t.Errorf("FAIL signal wire members %v: %v", fields, err)
	}
}

func TestInjectPreservesMeta(t *testing.T) {
	result := textResult(t, "ok")
	result.Meta = p.Present(p.ResultMetaObject{Additional: map[string]jsontext.Value{"example.com/other": jsontext.Value(`{"a":1}`)}})
	if err := orchestrator.Inject(result, orchestrator.Signal{Category: "first"}); err != nil {
		t.Fatal(err)
	}
	if err := orchestrator.Inject(result, orchestrator.Signal{Success: true, Category: "second"}); err != nil {
		t.Fatal(err)
	}
	meta, _ := result.Meta.Get()
	if string(meta.Additional["example.com/other"]) != `{"a":1}` {
		t.Errorf("FAIL other _meta key lost: %v", meta.Additional)
	}
	if got, _ := signalOf(t, result); got.Category != "second" || !got.Success {
		t.Errorf("FAIL signal not replaced: %+v", got)
	}
	if _, err := json.Marshal(result); err != nil {
		t.Errorf("FAIL result with signal no longer encodes: %v", err)
	}
}

func TestInjectNilResult(t *testing.T) {
	if err := orchestrator.Inject(nil, orchestrator.Signal{}); err == nil {
		t.Error("FAIL nil result accepted")
	}
}

func TestClassify(t *testing.T) {
	failed := textResult(t, "first", "No Matches Found for query")
	if success, confidence := orchestrator.Classify(failed); success || confidence != 0.5 {
		t.Errorf("FAIL failure phrase: %v %v", success, confidence)
	}
	for _, phrase := range []string{"target not identified", "could not find the file"} {
		if success, _ := orchestrator.Classify(textResult(t, phrase)); success {
			t.Errorf("FAIL phrase %q classified as success", phrase)
		}
	}
	errored := textResult(t, "boom")
	errored.IsError = p.Present(true)
	if success, confidence := orchestrator.Classify(errored); success || confidence != 1 {
		t.Errorf("FAIL isError: %v %v", success, confidence)
	}
	if success, confidence := orchestrator.Classify(textResult(t, "3 results")); !success || confidence != 1 {
		t.Errorf("FAIL plain success: %v %v", success, confidence)
	}
	if success, confidence := orchestrator.Classify(nil); success || confidence != 0 {
		t.Errorf("FAIL nil result: %v %v", success, confidence)
	}
}

type searchInput struct {
	Query string `json:"query"`
}

func liveSession(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	serverEnd, clientEnd := mcp.InMemoryTransport()
	if _, err := server.Connect(ctx, serverEnd); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "orchestrator-test", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, clientEnd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	limit, ok := t.Deadline()
	if !ok {
		limit = time.Now().Add(time.Minute)
	}
	ctx, cancel := context.WithDeadline(t.Context(), limit.Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

func TestMiddlewareSignalsToolCalls(t *testing.T) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "orchestrated", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "search", Description: "search"},
		func(_ context.Context, _ *mcp.ToolRequest, in searchInput) (*p.CallToolResult, any, error) {
			if in.Query == "none" {
				return textResult(t, "no matches found"), nil, nil
			}
			return textResult(t, "hit for "+in.Query), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := server.UseMiddleware(orchestrator.Middleware()); err != nil {
		t.Fatal(err)
	}
	session := liveSession(t, server)
	ctx := deadline(t)
	result, err := session.CallTool(ctx, "search", map[string]any{"query": "go"})
	if err != nil {
		t.Fatal(err)
	}
	signal, ok := signalOf(t, result)
	if !ok || signal != (orchestrator.Signal{Success: true, Confidence: 1, IntentContext: "search", Category: "search"}) {
		t.Errorf("FAIL live signal %+v present=%v", signal, ok)
	}
	if texts := contentTexts(t, result); len(texts) != 1 || texts[0] != "hit for go" {
		t.Errorf("FAIL content altered by middleware: %q", texts)
	}
	result, err = session.CallTool(ctx, "search", map[string]any{"query": "none"})
	if err != nil {
		t.Fatal(err)
	}
	if signal, _ := signalOf(t, result); signal.Success || signal.Confidence != 0.5 {
		t.Errorf("FAIL failure not classified: %+v", signal)
	}
	tools, err := session.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if meta, ok := tools.Meta.Get(); ok {
		if _, signalled := meta.Additional[orchestrator.MetaKey]; signalled {
			t.Error("FAIL tools/list carries a tool-call signal")
		}
	}
}
