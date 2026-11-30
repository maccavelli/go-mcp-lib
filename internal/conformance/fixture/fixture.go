// Package fixture is the server under test for the official MCP conformance
// runner: every tool, prompt, resource, template and completion the scored
// 2026-07-28 server scenarios name, registered through the public mcp API and
// served by the library's own Streamable HTTP handler. It uses only public
// packages, so a pass certifies the library rather than a private shortcut.
package fixture

import (
	"context"
	"crypto/rand"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// Test payloads named by the official scenarios: a 1x1 PNG and a minimal WAV.
const (
	testImage = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg=="
	testAudio = "UklGRiYAAABXQVZFZm10IBAAAAABAAEAQB8AAAB9AAACABAAZGF0YQIAAAA="
)

// Input requests the MRTR scenarios expect, verbatim from their descriptions.
const (
	askName    = `{"method":"elicitation/create","params":{"message":"What is your name?","requestedSchema":{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}}}`
	askConfirm = `{"method":"elicitation/create","params":{"message":"Please confirm","requestedSchema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}}}`
	askCapital = `{"method":"sampling/createMessage","params":{"messages":[{"role":"user","content":{"type":"text","text":"What is the capital of France?"}}],"maxTokens":100}}`
	askGreet   = `{"method":"sampling/createMessage","params":{"messages":[{"role":"user","content":{"type":"text","text":"Generate a greeting"}}],"maxTokens":50}}`
	askRoots   = `{"method":"roots/list","params":{}}`
	askStep1   = `{"method":"elicitation/create","params":{"message":"Step 1: What is your name?","requestedSchema":{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}}}`
	askStep2   = `{"method":"elicitation/create","params":{"message":"Step 2: What is your favorite color?","requestedSchema":{"type":"object","properties":{"color":{"type":"string"}},"required":["color"]}}}`
	askValue   = `{"method":"elicitation/create","params":{"message":"Elicitation input","requestedSchema":{"type":"object","properties":{"value":{"type":"string"}},"required":["value"]}}}`
	askSample  = `{"method":"sampling/createMessage","params":{"messages":[{"role":"user","content":{"type":"text","text":"Sample request"}}],"maxTokens":50}}`
	askContext = `{"method":"elicitation/create","params":{"message":"What context should the prompt use?","requestedSchema":{"type":"object","properties":{"context":{"type":"string"}},"required":["context"]}}}`
)

// schema2020 is the official json-schema-2020-12 scenario's inputSchema.
const schema2020 = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object",
"$defs":{"address":{"$anchor":"addressDef","type":"object","properties":{"street":{"type":"string"},"city":{"type":"string"}}}},
"properties":{"name":{"type":"string"},"address":{"$ref":"#/$defs/address"},"contactMethod":{"type":"string","enum":["phone","email"]},"phone":{"type":"string"},"email":{"type":"string"}},
"allOf":[{"anyOf":[{"required":["phone"]},{"required":["email"]}]}],
"if":{"properties":{"contactMethod":{"const":"phone"}},"required":["contactMethod"]},"then":{"required":["phone"]},"else":{"required":["email"]},
"additionalProperties":false}`

// Decode decodes one owned protocol value from JSON through its schema contract.
func Decode[T any](raw string) (*T, error) {
	var value T
	if err := jsonv2.Unmarshal([]byte(raw), &value); err != nil {
		return nil, err
	}
	return &value, nil
}

// generic re-reads an owned value as plain JSON.
func generic(value any) (map[string]any, error) {
	raw, err := jsonv2.Marshal(value)
	if err != nil {
		return nil, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	return decoded, nil
}

// InputMethod returns an input request's method and parameters.
func InputMethod(request *p.InputRequest) (string, map[string]any, error) {
	if request == nil {
		return "", nil, errors.New("fixture: input request required")
	}
	decoded, err := generic(request)
	if err != nil {
		return "", nil, err
	}
	method, _ := decoded["method"].(string)
	params, _ := decoded["params"].(map[string]any)
	return method, params, nil
}

// field reads response.content[name] as text, "unknown" when absent.
func field(response map[string]any, name string) string {
	content, _ := response["content"].(map[string]any)
	if value, ok := content[name].(string); ok {
		return value
	}
	return "unknown"
}

// responses returns the request's inputResponses as plain JSON, keyed by name.
func responses(value p.Field[p.InputResponses]) (map[string]map[string]any, error) {
	present, ok := value.Get()
	if !ok {
		return map[string]map[string]any{}, nil
	}
	decoded, err := generic(present)
	if err != nil {
		return nil, err
	}
	result := make(map[string]map[string]any, len(decoded))
	for key, item := range decoded {
		object, _ := item.(map[string]any)
		result[key] = object
	}
	return result, nil
}

// requireInput answers this round with the named input requests and state.
func requireInput[P any](r *mcp.RequestContext[P], requests map[string]string, state string) error {
	owned := make(map[string]p.InputRequest, len(requests))
	for key, raw := range requests {
		request, err := Decode[p.InputRequest](raw)
		if err != nil {
			return fmt.Errorf("fixture: input request %s: %w", key, err)
		}
		owned[key] = *request
	}
	result, err := mcp.InputRequired(owned, state)
	if err != nil {
		return err
	}
	return r.RequireInput(result)
}

func content(raw string) (*p.CallToolResult, error) {
	return Decode[p.CallToolResult](`{"resultType":"complete","content":` + raw + `}`)
}

type toolFunc func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error)

type fixture struct {
	server *mcp.Server
	sealer *mcp.StateSealer
	tools  []string
}

func (f *fixture) tool(name, description, schema string, handler toolFunc) error {
	if schema == "" {
		schema = `{"type":"object","properties":{}}`
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(schema), &document); err != nil {
		return err
	}
	f.tools = append(f.tools, name)
	return mcp.AddTool(f.server, &mcp.ToolRegistration{Name: name, Description: description, InputSchema: document},
		func(ctx context.Context, r *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			result, err := handler(ctx, r)
			return result, nil, err
		})
}

// names is filled by NewServer; the test reads it to hold tools/list complete.
var names []string

// ToolNames returns the registered tool names in registration order.
func ToolNames() []string { return slices.Clone(names) }

// NewServer builds the conformance server: every scored scenario's tools,
// prompts, resources, template and completion.
func NewServer() (*mcp.Server, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	sealer, err := mcp.NewStateSealer([][]byte{key}, nil)
	if err != nil {
		return nil, err
	}
	server, err := mcp.NewServer(&mcp.ServerOptions{
		Implementation: &p.Implementation{Name: "go-mcp-lib-conformance", Version: "0.0.0"},
		Completion:     complete,
	})
	if err != nil {
		return nil, err
	}
	f := &fixture{server: server, sealer: sealer}
	for _, register := range []func() error{f.contentTools, f.inputTools, f.stateTools, f.diagnosticTools, f.prompts, f.resources} {
		if err := register(); err != nil {
			return nil, err
		}
	}
	names = slices.Clone(f.tools)
	return server, nil
}

// New builds the server and its Streamable HTTP handler together.
func New() (*mcp.Server, http.Handler, error) {
	server, err := NewServer()
	if err != nil {
		return nil, nil, err
	}
	handler, err := Handler(server)
	return server, handler, err
}

// Handler serves the fixture's Streamable HTTP endpoint at /mcp.
func Handler(server *mcp.Server) (http.Handler, error) {
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	return mux, nil
}

func complete(context.Context, *mcp.RequestContext[p.CompleteRequestParams]) (*p.CompleteResult, error) {
	return Decode[p.CompleteResult](`{"resultType":"complete","completion":{"values":[],"total":0,"hasMore":false}}`)
}

func fixed(raw string) toolFunc {
	return func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) { return content(raw) }
}

func (f *fixture) contentTools() error {
	tools := []struct {
		name, description string
		handler           toolFunc
	}{
		{"test_simple_text", "Tests simple text content response", func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			return mcp.TextResult("This is a simple text response for testing."), nil
		}},
		{"test_image_content", "Tests image content response", fixed(`[{"type":"image","data":"` + testImage + `","mimeType":"image/png"}]`)},
		{"test_audio_content", "Tests audio content response", fixed(`[{"type":"audio","data":"` + testAudio + `","mimeType":"audio/wav"}]`)},
		{"test_embedded_resource", "Tests embedded resource content response",
			fixed(`[{"type":"resource","resource":{"uri":"test://embedded-resource","mimeType":"text/plain","text":"This is an embedded resource content."}}]`)},
		{"test_multiple_content_types", "Tests response with multiple content types (text, image, resource)",
			fixed(`[{"type":"text","text":"Multiple content types test:"},{"type":"image","data":"` + testImage + `","mimeType":"image/png"},` +
				`{"type":"resource","resource":{"uri":"test://mixed-content-resource","mimeType":"application/json","text":"{\"test\":\"data\",\"value\":123}"}}]`)},
		{"test_error_handling", "Tests error response handling", func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			return mcp.ErrorResult("This tool intentionally returns an error for testing"), nil
		}},
		{"test_tool_with_progress", "Tests tool that reports progress notifications", progress},
	}
	for _, tool := range tools {
		if err := f.tool(tool.name, tool.description, "", tool.handler); err != nil {
			return err
		}
	}
	echo := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		arguments, _ := r.Params.Arguments.Get()
		raw, err := jsonv2.Marshal(arguments)
		if err != nil {
			return nil, err
		}
		return mcp.TextResult("JSON Schema 2020-12 tool called with: " + string(raw)), nil
	}
	if err := f.tool("json_schema_2020_12_tool", "Tool with JSON Schema 2020-12 features", schema2020, echo); err != nil {
		return err
	}
	header := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		arguments, _ := r.Params.Arguments.Get()
		decoded, err := generic(arguments)
		if err != nil {
			return nil, err
		}
		region, _ := decoded["region"].(string)
		return mcp.TextResult("region=" + region), nil
	}
	return f.tool("test_custom_header", "Mirrors its region argument into the Mcp-Param-Region header (SEP-2243)",
		`{"type":"object","properties":{"region":{"type":"string","x-mcp-header":"Region"}}}`, header)
}

// progress reports 0, 50 and 100 of 100 on the request's own token and
// returns the token, as tools-call-with-progress expects.
func progress(ctx context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	token, ok := r.Params.Meta.ProgressToken.Get()
	if !ok {
		return mcp.TextResult("0"), nil
	}
	raw, err := jsonv2.Marshal(token)
	if err != nil {
		return nil, err
	}
	var value any
	label := strings.Trim(string(raw), `"`)
	if strings.HasPrefix(string(raw), `"`) {
		value = label
	} else if value, err = strconv.ParseInt(label, 10, 64); err != nil {
		return nil, err
	}
	for _, step := range []float64{0, 50, 100} {
		params := &p.ProgressNotificationParams{ProgressToken: value, Progress: step, Total: 100,
			Message: fmt.Sprintf("Completed step %d of 100", int(step))}
		if err := r.Session().NotifyProgressWithParams(ctx, params); err != nil {
			return nil, err
		}
	}
	return mcp.TextResult(label), nil
}

func (f *fixture) inputTools() error {
	elicit := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		answers, err := responses(r.Params.InputResponses)
		if err != nil {
			return nil, err
		}
		if answer, ok := answers["user_name"]; ok && answer != nil {
			return mcp.TextResult("Hello, " + field(answer, "name") + "!"), nil
		}
		return nil, requireInput(r, map[string]string{"user_name": askName}, "")
	}
	sample := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		answers, err := responses(r.Params.InputResponses)
		if err != nil {
			return nil, err
		}
		if answer, ok := answers["sample_request"]; ok && answer != nil {
			text := "no response"
			if body, ok := answer["content"].(map[string]any); ok {
				if value, ok := body["text"].(string); ok {
					text = value
				}
			}
			return mcp.TextResult("Sampling result: " + text), nil
		}
		return nil, requireInput(r, map[string]string{"sample_request": askCapital}, "")
	}
	roots := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		answers, err := responses(r.Params.InputResponses)
		if err != nil {
			return nil, err
		}
		if answer, ok := answers["roots_request"]; ok && answer != nil {
			list, _ := answer["roots"].([]any)
			return mcp.TextResult(fmt.Sprintf("Found %d root(s)", len(list))), nil
		}
		return nil, requireInput(r, map[string]string{"roots_request": askRoots}, "")
	}
	for name, handler := range map[string]toolFunc{"test_input_required_result_elicitation": elicit,
		"test_input_required_result_sampling": sample, "test_input_required_result_list_roots": roots} {
		if err := f.tool(name, "MRTR: returns InputRequiredResult", "", handler); err != nil {
			return err
		}
	}
	return nil
}

// sealed is the state every stateful MRTR tool carries between rounds.
type sealed struct {
	Kind  string `json:"kind"`
	Round int    `json:"round,omitempty"`
	Name  string `json:"name,omitempty"`
}

// open returns the request's sealed state; a present but unauthentic,
// mismatched or expired state ends the request with the library's error.
func open[P any](f *fixture, r *mcp.RequestContext[P]) (*sealed, error) {
	var state sealed
	present, err := mcp.OpenState(f.sealer, r, "", &state)
	if err != nil || !present {
		return nil, err
	}
	return &state, nil
}

func seal[P any](f *fixture, r *mcp.RequestContext[P], state sealed) (string, error) {
	return mcp.SealState(f.sealer, r, "", state)
}

func (f *fixture) stateTools() error {
	tools := map[string]toolFunc{
		"test_input_required_result_request_state":   f.requestState,
		"test_input_required_result_multiple_inputs": f.multipleInputs,
		"test_input_required_result_multi_round":     f.multiRound,
		"test_input_required_result_tampered_state":  f.tampered,
		"test_input_required_result_capabilities":    f.capabilities,
	}
	order := make([]string, 0, len(tools))
	for name := range tools {
		order = append(order, name)
	}
	slices.Sort(order)
	for _, name := range order {
		if err := f.tool(name, "MRTR: stateful InputRequiredResult", "", tools[name]); err != nil {
			return err
		}
	}
	return nil
}

func (f *fixture) requestState(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	state, err := open(f, r)
	if err != nil {
		return nil, err
	}
	answers, err := responses(r.Params.InputResponses)
	if err != nil {
		return nil, err
	}
	if state != nil && state.Kind == "request-state" {
		if body, ok := answers["confirm"]["content"].(map[string]any); ok && body["ok"] == true {
			return mcp.TextResult("state-ok: requestState validated"), nil
		}
	}
	next, err := seal(f, r, sealed{Kind: "request-state"})
	if err != nil {
		return nil, err
	}
	return nil, requireInput(r, map[string]string{"confirm": askConfirm}, next)
}

func (f *fixture) multipleInputs(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	state, err := open(f, r)
	if err != nil {
		return nil, err
	}
	answers, err := responses(r.Params.InputResponses)
	if err != nil {
		return nil, err
	}
	if state != nil && state.Kind == "multiple-inputs" && answers["user_name"] != nil && answers["greeting"] != nil && answers["client_roots"] != nil {
		greeting := "Hello there!"
		if body, ok := answers["greeting"]["content"].(map[string]any); ok {
			if text, ok := body["text"].(string); ok {
				greeting = text
			}
		}
		list, _ := answers["client_roots"]["roots"].([]any)
		return mcp.TextResult(fmt.Sprintf("Name: %s; Greeting: %s; Roots: %d", field(answers["user_name"], "name"), greeting, len(list))), nil
	}
	next, err := seal(f, r, sealed{Kind: "multiple-inputs"})
	if err != nil {
		return nil, err
	}
	return nil, requireInput(r, map[string]string{"user_name": askName, "greeting": askGreet, "client_roots": askRoots}, next)
}

func (f *fixture) multiRound(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	state, err := open(f, r)
	if err != nil {
		return nil, err
	}
	answers, err := responses(r.Params.InputResponses)
	if err != nil {
		return nil, err
	}
	if state != nil && state.Kind == "multi-round" && state.Round == 1 && answers["step1"] != nil {
		next, err := seal(f, r, sealed{Kind: "multi-round", Round: 2, Name: field(answers["step1"], "name")})
		if err != nil {
			return nil, err
		}
		return nil, requireInput(r, map[string]string{"step2": askStep2}, next)
	}
	if state != nil && state.Kind == "multi-round" && state.Round == 2 && answers["step2"] != nil {
		return mcp.TextResult(fmt.Sprintf("Multi-round complete for %s who likes %s", state.Name, field(answers["step2"], "color"))), nil
	}
	next, err := seal(f, r, sealed{Kind: "multi-round", Round: 1})
	if err != nil {
		return nil, err
	}
	return nil, requireInput(r, map[string]string{"step1": askStep1}, next)
}

func (f *fixture) tampered(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	state, err := open(f, r)
	if err != nil {
		return nil, err
	}
	answers, err := responses(r.Params.InputResponses)
	if err != nil {
		return nil, err
	}
	if state != nil && state.Kind == "tamper-test" && answers["confirm"] != nil {
		return mcp.TextResult("integrity-ok: state verified"), nil
	}
	next, err := seal(f, r, sealed{Kind: "tamper-test"})
	if err != nil {
		return nil, err
	}
	return nil, requireInput(r, map[string]string{"confirm": askConfirm}, next)
}

// capabilities asks only for what the request's clientCapabilities declare.
func (f *fixture) capabilities(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
	if _, err := open(f, r); err != nil {
		return nil, err
	}
	answers, err := responses(r.Params.InputResponses)
	if err != nil {
		return nil, err
	}
	if len(answers) != 0 {
		keys := make([]string, 0, len(answers))
		for key := range answers {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		return mcp.TextResult("capabilities-ok: received " + strings.Join(keys, ",")), nil
	}
	declared := r.Params.Meta.IoModelcontextprotocolClientCapabilities
	requests := map[string]string{}
	if declared.Elicitation.IsPresent() {
		requests["elicit_input"] = askValue
	}
	if declared.Sampling.IsPresent() {
		requests["sample_input"] = askSample
	}
	if len(requests) == 0 {
		return mcp.TextResult("No supported capabilities declared"), nil
	}
	next, err := seal(f, r, sealed{Kind: "capabilities-test"})
	if err != nil {
		return nil, err
	}
	return nil, requireInput(r, requests, next)
}

// diagnosticTools are the server-stateless scenario's probes. The public API
// has no way for a handler to answer MissingRequiredClientCapabilityError
// (-32021, HTTP 400), so the capability probe refuses with the closest
// public error, a protocol error; the runner reports the code it saw.
func (f *fixture) diagnosticTools() error {
	missing := func(_ context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		if !r.Params.Meta.IoModelcontextprotocolClientCapabilities.Sampling.IsPresent() {
			return nil, &mcp.TypedError{Kind: mcp.ErrProtocol, Msg: "client capability sampling is required"}
		}
		return mcp.TextResult("Success"), nil
	}
	streamed := func(ctx context.Context, r *mcp.ToolRequest) (*p.CallToolResult, error) {
		if _, err := progress(ctx, r); err != nil {
			return nil, err
		}
		return mcp.TextResult("Streaming complete"), nil
	}
	var mu sync.Mutex
	changes := 0
	next := func() int {
		mu.Lock()
		defer mu.Unlock()
		changes++
		return changes
	}
	// Each trigger registers a fresh entry, which the library announces to
	// subscriptions/listen streams; the tool trigger removes it again.
	toolChange := func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
		name := fmt.Sprintf("dynamic_tool_%d", next())
		err := mcp.AddTool(f.server, &mcp.ToolRegistration{Name: name, InputSchema: map[string]any{"type": "object"}},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				return mcp.TextResult("dynamic"), nil, nil
			})
		if err != nil {
			return nil, err
		}
		f.server.RemoveTools(name)
		return mcp.TextResult("Mutation triggered"), nil
	}
	promptChange := func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
		name := fmt.Sprintf("dynamic_prompt_%d", next())
		if err := mcp.AddPrompt(f.server, &mcp.PromptRegistration{Name: name, Description: "A prompt added by test_trigger_prompt_change"}, message(`[{"role":"user","content":{"type":"text","text":"dynamic"}}]`)); err != nil {
			return nil, err
		}
		return mcp.TextResult("Mutation triggered"), nil
	}
	tools := []struct {
		name    string
		handler toolFunc
	}{
		{"test_missing_capability", missing},
		{"test_streaming_elicitation", streamed},
		{"test_logging_tool", func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			return mcp.TextResult("Logging evaluated"), nil
		}},
		{"test_trigger_tool_change", toolChange},
		{"test_trigger_prompt_change", promptChange},
	}
	for _, tool := range tools {
		if err := f.tool(tool.name, "Diagnostic probe for the server-stateless scenario", "", tool.handler); err != nil {
			return err
		}
	}
	return nil
}

func message(raw string) func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
	return func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
		return Decode[p.GetPromptResult](`{"resultType":"complete","messages":` + raw + `}`)
	}
}

func arguments(r *mcp.PromptRequest) (map[string]any, error) {
	value, ok := r.Params.Arguments.Get()
	if !ok {
		return map[string]any{}, nil
	}
	return generic(value)
}

func quoted(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (f *fixture) prompts() error {
	withArguments := func(_ context.Context, r *mcp.PromptRequest) (*p.GetPromptResult, error) {
		values, err := arguments(r)
		if err != nil {
			return nil, err
		}
		text := fmt.Sprintf("Prompt with arguments: arg1='%v', arg2='%v'", values["arg1"], values["arg2"])
		return Decode[p.GetPromptResult](`{"resultType":"complete","messages":[{"role":"user","content":{"type":"text","text":` + quoted(text) + `}}]}`)
	}
	embedded := func(_ context.Context, r *mcp.PromptRequest) (*p.GetPromptResult, error) {
		values, err := arguments(r)
		if err != nil {
			return nil, err
		}
		return Decode[p.GetPromptResult](`{"resultType":"complete","messages":[{"role":"user","content":{"type":"resource","resource":{"uri":` +
			quoted(values["resourceUri"]) + `,"mimeType":"text/plain","text":"Embedded resource content for testing."}}},` +
			`{"role":"user","content":{"type":"text","text":"Please process the embedded resource above."}}]}`)
	}
	contextual := func(_ context.Context, r *mcp.PromptRequest) (*p.GetPromptResult, error) {
		answers, err := responses(r.Params.InputResponses)
		if err != nil {
			return nil, err
		}
		if answer := answers["user_context"]; answer != nil {
			return Decode[p.GetPromptResult](`{"resultType":"complete","messages":[{"role":"user","content":{"type":"text","text":` +
				quoted("Prompt with context: "+field(answer, "context")) + `}}]}`)
		}
		return nil, requireInput(r, map[string]string{"user_context": askContext}, "")
	}
	argument := func(name, description string) *p.PromptArgument {
		return &p.PromptArgument{Name: name, Description: description, Required: true}
	}
	prompts := []struct {
		registration *mcp.PromptRegistration
		handler      mcp.PromptHandler
	}{
		{&mcp.PromptRegistration{Name: "test_simple_prompt", Title: "Simple Test Prompt", Description: "A simple prompt without arguments"},
			message(`[{"role":"user","content":{"type":"text","text":"This is a simple prompt for testing."}}]`)},
		{&mcp.PromptRegistration{Name: "test_prompt_with_arguments", Title: "Prompt With Arguments", Description: "A prompt with required arguments",
			Arguments: []*p.PromptArgument{argument("arg1", "First test argument"), argument("arg2", "Second test argument")}}, withArguments},
		{&mcp.PromptRegistration{Name: "test_prompt_with_embedded_resource", Title: "Prompt With Embedded Resource",
			Description: "A prompt that includes an embedded resource",
			Arguments:   []*p.PromptArgument{argument("resourceUri", "URI of the resource to embed")}}, embedded},
		{&mcp.PromptRegistration{Name: "test_prompt_with_image", Title: "Prompt With Image", Description: "A prompt that includes image content"},
			message(`[{"role":"user","content":{"type":"image","data":"` + testImage + `","mimeType":"image/png"}},` +
				`{"role":"user","content":{"type":"text","text":"Please analyze the image above."}}]`)},
		{&mcp.PromptRegistration{Name: "test_input_required_result_prompt", Description: "MRTR: prompt that requires elicitation input"}, contextual},
	}
	for _, prompt := range prompts {
		if err := mcp.AddPrompt(f.server, prompt.registration, prompt.handler); err != nil {
			return err
		}
	}
	return nil
}

func read(uri, mimeType, body string) (*p.ReadResourceResult, error) {
	return Decode[p.ReadResourceResult](`{"resultType":"complete","ttlMs":0,"cacheScope":"private","contents":[{"uri":` +
		quoted(uri) + `,"mimeType":` + quoted(mimeType) + `,` + body + `}]}`)
}

func (f *fixture) resources() error {
	static := []struct {
		registration *mcp.ResourceRegistration
		body         string
	}{
		{&mcp.ResourceRegistration{Name: "static-text", Title: "Static Text Resource", URI: "test://static-text",
			Description: "A static text resource for testing", MIMEType: "text/plain"},
			`"text":"This is the content of the static text resource."`},
		{&mcp.ResourceRegistration{Name: "static-binary", Title: "Static Binary Resource", URI: "test://static-binary",
			Description: "A static binary resource (image) for testing", MIMEType: "image/png"}, `"blob":"` + testImage + `"`},
		{&mcp.ResourceRegistration{Name: "watched-resource", Title: "Watched Resource", URI: "test://watched-resource",
			Description: "A resource for subscription tests", MIMEType: "text/plain"}, `"text":"Watched resource content"`},
	}
	for _, resource := range static {
		registration, body := resource.registration, resource.body
		handler := func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return read(registration.URI, registration.MIMEType, body)
		}
		if err := mcp.AddResource(f.server, registration, handler); err != nil {
			return err
		}
	}
	template := func(_ context.Context, r *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
		id := strings.TrimSuffix(strings.TrimPrefix(r.Params.URI, "test://template/"), "/data")
		text, err := json.Marshal(map[string]any{"id": id, "templateTest": true, "data": "Data for ID: " + id})
		if err != nil {
			return nil, err
		}
		return read(r.Params.URI, "application/json", `"text":`+quoted(string(text)))
	}
	return mcp.AddResourceTemplate(f.server, &mcp.ResourceTemplateRegistration{Name: "template", URITemplate: "test://template/{id}/data",
		Description: "A resource template with parameter substitution", MIMEType: "application/json"}, template)
}
