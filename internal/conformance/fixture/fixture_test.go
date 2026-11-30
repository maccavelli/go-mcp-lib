package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// deadline derives the hang guard from the test binary's own deadline.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx := context.Background()
	if end, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, end.Add(-5*time.Second))
		t.Cleanup(cancel)
	}
	return ctx
}

// serve starts the fixture on a loopback listener and returns its endpoint.
func serve(t *testing.T) string {
	t.Helper()
	server, err := NewServer()
	if err != nil {
		t.Fatalf("FAIL fixture server: %v", err)
	}
	handler, err := Handler(server)
	if err != nil {
		t.Fatalf("FAIL fixture handler: %v", err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	return listener.URL + "/mcp"
}

// answers fulfils every input request the fixture makes, as the runner does.
func answers(_ context.Context, request *p.InputRequest) (*p.InputResponse, error) {
	method, _, err := InputMethod(request)
	if err != nil {
		return nil, err
	}
	switch method {
	case "elicitation/create":
		return Decode[p.InputResponse](`{"action":"accept","content":{"name":"Alice","ok":true,"color":"blue","context":"ctx","value":"v"}}`)
	case "sampling/createMessage":
		return Decode[p.InputResponse](`{"role":"assistant","content":{"type":"text","text":"Paris"},"model":"fixture"}`)
	default:
		return Decode[p.InputResponse](`{"roots":[{"uri":"file:///test/root","name":"root"}]}`)
	}
}

type progressLog struct {
	mu     sync.Mutex
	values []float64
}

func (l *progressLog) add(_ context.Context, params *p.ProgressNotificationParams) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.values = append(l.values, params.Progress)
}

func connect(t *testing.T, url string, progress *progressLog) *mcp.ClientSession {
	t.Helper()
	options := &mcp.ClientOptions{Implementation: &p.Implementation{Name: "fixture-test", Version: "1.0.0"},
		Elicitation: answers, Sampling: answers, Roots: answers}
	if progress != nil {
		options.Progress = progress.add
	}
	client, err := mcp.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(deadline(t), handle)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func text(t *testing.T, content []p.ContentBlock) string {
	t.Helper()
	var parts []string
	for _, block := range content {
		raw, err := jsonv2.Marshal(block)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, string(raw))
	}
	return strings.Join(parts, "|")
}

// TestFixtureToolsLive pins every scored tool's wire content through the
// library client over Streamable HTTP.
func TestFixtureToolsLive(t *testing.T) {
	progress := &progressLog{}
	session := connect(t, serve(t), progress)
	ctx := deadline(t)
	tools, err := session.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL tools/list: %v", err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, name := range ToolNames() {
		if !names[name] {
			t.Errorf("FAIL tools/list misses %s", name)
		}
	}
	cases := map[string]string{
		"test_simple_text":                           "This is a simple text response for testing.",
		"test_image_content":                         `"mimeType":"image/png"`,
		"test_audio_content":                         `"mimeType":"audio/wav"`,
		"test_embedded_resource":                     "test://embedded-resource",
		"test_multiple_content_types":                "test://mixed-content-resource",
		"test_input_required_result_elicitation":     "Hello, Alice!",
		"test_input_required_result_sampling":        "Sampling result: Paris",
		"test_input_required_result_list_roots":      "Found 1 root(s)",
		"test_input_required_result_request_state":   "state-ok: requestState validated",
		"test_input_required_result_multiple_inputs": "Name: Alice; Greeting: Paris; Roots: 1",
		"test_input_required_result_multi_round":     "Multi-round complete for Alice who likes blue",
		"test_input_required_result_tampered_state":  "integrity-ok: state verified",
		"test_input_required_result_capabilities":    "capabilities-ok: received elicit_input,sample_input",
		"test_custom_header":                         "region=",
	}
	schema, err := session.CallTool(ctx, "json_schema_2020_12_tool", map[string]any{"email": "a@example.com"})
	if err != nil || !strings.Contains(text(t, schema.Content), `JSON Schema 2020-12 tool called with: {\"email\":\"a@example.com\"}`) {
		t.Errorf("FAIL json_schema_2020_12_tool: %+v %v", schema, err)
	}
	for name, want := range cases {
		result, err := session.CallTool(ctx, name, map[string]any{})
		if err != nil {
			t.Errorf("FAIL %s: %v", name, err)
			continue
		}
		if got := text(t, result.Content); !strings.Contains(got, want) {
			t.Errorf("FAIL %s content %s, want %q", name, got, want)
		}
	}
	failed, err := session.CallTool(ctx, "test_error_handling", nil)
	if err != nil || !failed.IsError.IsPresent() {
		t.Errorf("FAIL test_error_handling: %+v %v", failed, err)
	}
	token, err := Decode[p.CallToolRequestParams](`{"name":"test_tool_with_progress","_meta":{"progressToken":"tok","io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallToolWithParams(ctx, token)
	if err != nil || !strings.Contains(text(t, result.Content), "tok") {
		t.Errorf("FAIL progress tool: %+v %v", result, err)
	}
	// The client delivers notifications to the callback asynchronously, so the
	// last one may land after CallTool returns; wait for it within the guard.
	var got []float64
	for ctx.Err() == nil {
		progress.mu.Lock()
		got = append([]float64(nil), progress.values...)
		progress.mu.Unlock()
		if len(got) >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(got) != 3 || got[2] != 100 {
		t.Errorf("FAIL progress notifications %v, want 0 50 100", got)
	}
}

// TestFixturePromptsResourcesLive pins prompts, resources, templates and
// completion.
func TestFixturePromptsResourcesLive(t *testing.T) {
	session := connect(t, serve(t), nil)
	ctx := deadline(t)
	prompts := map[string]map[string]string{
		"test_simple_prompt":                 nil,
		"test_prompt_with_arguments":         {"arg1": "a", "arg2": "b"},
		"test_prompt_with_embedded_resource": {"resourceUri": "test://example"},
		"test_prompt_with_image":             nil,
		"test_input_required_result_prompt":  nil,
	}
	want := map[string]string{
		"test_simple_prompt":                 "This is a simple prompt for testing.",
		"test_prompt_with_arguments":         "arg1='a', arg2='b'",
		"test_prompt_with_embedded_resource": "test://example",
		"test_prompt_with_image":             "image/png",
		"test_input_required_result_prompt":  "Prompt with context: ctx",
	}
	for name, arguments := range prompts {
		result, err := session.GetPrompt(ctx, name, arguments)
		if err != nil {
			t.Errorf("FAIL prompt %s: %v", name, err)
			continue
		}
		raw, _ := jsonv2.Marshal(result.Messages)
		if !strings.Contains(string(raw), want[name]) {
			t.Errorf("FAIL prompt %s: %s", name, raw)
		}
	}
	reads := map[string]string{
		"test://static-text":       "This is the content of the static text resource.",
		"test://static-binary":     `"blob"`,
		"test://template/123/data": `\"id\":\"123\"`,
		"test://watched-resource":  "Watched resource content",
	}
	for uri, want := range reads {
		result, err := session.ReadResource(ctx, uri)
		if err != nil {
			t.Errorf("FAIL read %s: %v", uri, err)
			continue
		}
		raw, _ := jsonv2.Marshal(result.Contents)
		if !strings.Contains(string(raw), want) {
			t.Errorf("FAIL read %s: %s", uri, raw)
		}
	}
	if _, err := session.ReadResource(ctx, "test://nonexistent-resource-for-sep-2164"); err == nil {
		t.Error("FAIL unknown resource read succeeded")
	}
	request, err := Decode[p.CompleteRequestParams](`{"ref":{"type":"ref/prompt","name":"test_prompt_with_arguments"},"argument":{"name":"arg1","value":"a"},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}`)
	if err != nil {
		t.Fatal(err)
	}
	completion, err := session.Complete(ctx, request)
	if err != nil || len(completion.Completion.Values) != 0 {
		t.Errorf("FAIL completion: %+v %v", completion, err)
	}
	templates, err := session.ListResourceTemplates(ctx)
	if err != nil || len(templates.ResourceTemplates) != 1 {
		t.Errorf("FAIL templates: %+v %v", templates, err)
	}
}

// post sends one raw modern request, as the official runner does, so the
// paths the library client never takes (tampered state, absent capabilities)
// are exercised.
func post(t *testing.T, url, method string, params map[string]any) map[string]any {
	t.Helper()
	// The runner's default client declares every input capability.
	meta := map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": map[string]any{"sampling": map[string]any{}, "elicitation": map[string]any{}, "roots": map[string]any{}}}
	if extra, ok := params["_meta"].(map[string]any); ok {
		for key, value := range extra {
			meta[key] = value
		}
	}
	params["_meta"] = meta
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(deadline(t), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", method)
	if name, ok := params["name"].(string); ok {
		request.Header.Set("Mcp-Name", name)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if index := strings.LastIndex(text, "data: "); index >= 0 {
		text = strings.TrimSpace(text[index+len("data: "):])
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("FAIL %s response %d %q: %v", method, response.StatusCode, raw, err)
	}
	return decoded
}

// TestFixtureRawRequestStateLive pins the sealed state's rejection of a
// tampered retry, the capability-restricted input requests and the input
// re-request for unrelated responses.
func TestFixtureRawRequestStateLive(t *testing.T) {
	url := serve(t)
	first := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_tampered_state", "arguments": map[string]any{}})
	result, _ := first["result"].(map[string]any)
	state, _ := result["requestState"].(string)
	if result["resultType"] != "input_required" || state == "" {
		t.Fatalf("FAIL tampered round 1: %v", first)
	}
	tampered := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_tampered_state", "arguments": map[string]any{},
		"requestState": state + "-TAMPERED", "inputResponses": map[string]any{"confirm": map[string]any{"action": "accept", "content": map[string]any{"ok": true}}}})
	if _, ok := tampered["error"]; !ok {
		t.Errorf("FAIL tampered state accepted: %v", tampered)
	}
	limited := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_capabilities", "arguments": map[string]any{},
		"_meta": map[string]any{"io.modelcontextprotocol/clientCapabilities": map[string]any{"sampling": map[string]any{}}}})
	raw, _ := json.Marshal(limited)
	if !strings.Contains(string(raw), "sample_input") || strings.Contains(string(raw), "elicit_input") {
		t.Errorf("FAIL capability-restricted requests: %s", raw)
	}
	none := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_capabilities", "arguments": map[string]any{},
		"_meta": map[string]any{"io.modelcontextprotocol/clientCapabilities": map[string]any{}}})
	raw, _ = json.Marshal(none)
	if !strings.Contains(string(raw), "No supported capabilities declared") {
		t.Errorf("FAIL no-capability result: %s", raw)
	}
	wrong := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_elicitation", "arguments": map[string]any{},
		"inputResponses": map[string]any{"wrong_key": map[string]any{"action": "accept", "content": map[string]any{"data": "x"}}}})
	raw, _ = json.Marshal(wrong)
	if !strings.Contains(string(raw), `"input_required"`) {
		t.Errorf("FAIL wrong key not re-requested: %s", raw)
	}
	restart := post(t, url, "tools/call", map[string]any{"name": "test_input_required_result_multi_round", "arguments": map[string]any{},
		"requestState": state})
	if _, ok := restart["error"]; !ok {
		t.Errorf("FAIL foreign state accepted by multi-round: %v", restart)
	}
}

// TestFixtureDiagnosticToolsLive pins the server-stateless scenario's
// diagnostic tools: the capability probe, the streamed and logging calls and
// the list-change triggers.
func TestFixtureDiagnosticToolsLive(t *testing.T) {
	url := serve(t)
	results := map[string]string{
		"test_missing_capability":    "Success",
		"test_streaming_elicitation": "Streaming complete",
		"test_logging_tool":          "Logging evaluated",
		"test_trigger_tool_change":   "Mutation triggered",
		"test_trigger_prompt_change": "Mutation triggered",
	}
	for name, want := range results {
		for round := range 2 {
			response := post(t, url, "tools/call", map[string]any{"name": name, "arguments": map[string]any{}})
			raw, _ := json.Marshal(response)
			if !strings.Contains(string(raw), want) || strings.Contains(string(raw), "notifications/message") {
				t.Errorf("FAIL %s round %d: %s", name, round, raw)
			}
		}
	}
	// prompts-list runs after the triggers and requires every prompt to carry
	// a description, the triggered ones included.
	listed := post(t, url, "prompts/list", map[string]any{})
	result, _ := listed["result"].(map[string]any)
	prompts, _ := result["prompts"].([]any)
	if len(prompts) < 7 {
		t.Errorf("FAIL triggered prompts not listed: %v", listed)
	}
	for _, prompt := range prompts {
		if entry, _ := prompt.(map[string]any); entry["description"] == nil || entry["description"] == "" {
			t.Errorf("FAIL prompt without description: %v", prompt)
		}
	}
	undeclared := post(t, url, "tools/call", map[string]any{"name": "test_missing_capability", "arguments": map[string]any{},
		"_meta": map[string]any{"io.modelcontextprotocol/clientCapabilities": map[string]any{}}})
	if _, ok := undeclared["error"]; !ok {
		t.Errorf("FAIL undeclared sampling capability executed: %v", undeclared)
	}
	// sep-2575-server-rejects-undeclared-capability: -32021 naming sampling.
	refusal, _ := undeclared["error"].(map[string]any)
	data, _ := refusal["data"].(map[string]any)
	required, _ := data["requiredCapabilities"].(map[string]any)
	if code, _ := refusal["code"].(float64); code != -32021 {
		t.Errorf("FAIL undeclared sampling answered code %v, want -32021", refusal["code"])
	}
	if _, ok := required["sampling"].(map[string]any); !ok {
		t.Errorf("FAIL requiredCapabilities does not name sampling: %v", refusal["data"])
	}
}

// TestInputMethodRejectsMalformed pins the helper's failure paths.
func TestInputMethodRejectsMalformed(t *testing.T) {
	if _, err := Decode[p.InputResponse](`{"neither":true}`); err == nil {
		t.Error("FAIL malformed input response decoded")
	}
	if _, _, err := InputMethod(nil); err == nil {
		t.Error("FAIL nil input request accepted")
	}
	if got := field(map[string]any{"content": map[string]any{"name": 3}}, "name"); got != "unknown" {
		t.Errorf("FAIL non-string field %q", got)
	}
}
