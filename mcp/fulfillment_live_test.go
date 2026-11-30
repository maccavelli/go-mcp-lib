package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

const (
	elicitationInput = `{"method":"elicitation/create","params":{"message":"Name?","requestedSchema":{"type":"object","properties":{"name":{"type":"string"}}}}}`
	samplingInput    = `{"method":"sampling/createMessage","params":{"maxTokens":16,"messages":[{"role":"user","content":{"type":"text","text":"summarize"}}]}}`
	rootsInput       = `{"method":"roots/list"}`
)

func inputRequired(t *testing.T, state string, requests map[string]string) *mcplib.InputRequiredResult {
	t.Helper()
	keys := make([]string, 0, len(requests))
	for key := range requests {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([]string, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, fmt.Sprintf("%q:%s", key, requests[key]))
	}
	return decodeOwned[mcplib.InputRequiredResult](t, `{"resultType":"input_required","requestState":"`+state+`","inputRequests":{`+strings.Join(entries, ",")+`}}`)
}

// answers renders the fulfilled responses a handler received, in key order.
func answers(t *testing.T, responses mcplib.Field[mcplib.InputResponses]) string {
	t.Helper()
	value, ok := responses.Get()
	if !ok {
		return "none"
	}
	keys := make([]string, 0, len(value.Additional))
	for key := range value.Additional {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{}
	for _, key := range keys {
		response := value.Additional[key]
		switch key {
		case "ask":
			elicited, err := response.AsElicitResult()
			if err != nil {
				t.Errorf("FAIL elicitation response shape: %v", err)
			}
			parts = append(parts, fmt.Sprintf("ask=%s:%v", elicited.Action, elicited.Content["name"]))
		case "sample":
			sampled, err := response.AsCreateMessageResult()
			if err != nil {
				t.Errorf("FAIL sampling response shape: %v", err)
			}
			text, _ := sampled.Content.AsTextContent()
			parts = append(parts, "sample="+sampled.Model+":"+text.Text)
		case "roots":
			roots, err := response.AsListRootsResult()
			if err != nil || len(roots.Roots) != 1 {
				t.Errorf("FAIL roots response shape: %+v %v", roots, err)
				continue
			}
			parts = append(parts, "roots="+roots.Roots[0].URI)
		}
	}
	return strings.Join(parts, " ")
}

// fulfillingClient answers each input kind with a fixed canonical response and
// records which callbacks ran.
func fulfillingClient(t *testing.T, log *[]string) *ClientOptions {
	t.Helper()
	record := func(kind string, body string) InputHandler {
		return func(_ context.Context, request *mcplib.InputRequest) (*mcplib.InputResponse, error) {
			if request == nil {
				t.Errorf("FAIL %s callback received no request", kind)
			}
			*log = append(*log, kind)
			return decodeOwned[mcplib.InputResponse](t, body), nil
		}
	}
	return &ClientOptions{
		Elicitation: record("elicitation", `{"action":"accept","content":{"name":"ada"}}`),
		Sampling:    record("sampling", `{"role":"assistant","model":"fixture-model","content":{"type":"text","text":"sampled"}}`),
		Roots:       record("roots", `{"roots":[{"uri":"file:///workspace"}]}`),
	}
}

// inputServer registers one tool, prompt and template that each demand the
// given input requests on the first round and report the fulfilled answers
// on the next one.
func inputServer(t *testing.T, requests map[string]string, calls *atomic.Int32) *Server {
	t.Helper()
	server := newTestServer(t)
	tool := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
		calls.Add(1)
		if state, ok := req.Params.RequestState.Get(); ok {
			return nil, map[string]any{"state": state, "answers": answers(t, req.Params.InputResponses)}, nil
		}
		return nil, nil, req.RequireInput(inputRequired(t, "tool-round-1", requests))
	}
	if err := AddTool(server, &ToolRegistration{Name: "gather"}, tool); err != nil {
		t.Fatal(err)
	}
	prompt := func(_ context.Context, req *PromptRequest) (*mcplib.GetPromptResult, error) {
		calls.Add(1)
		if state, ok := req.Params.RequestState.Get(); ok {
			return decodeOwned[mcplib.GetPromptResult](t, `{"resultType":"complete","messages":[{"role":"user","content":{"type":"text","text":"`+
				state+` `+answers(t, req.Params.InputResponses)+`"}}]}`), nil
		}
		return nil, req.RequireInput(inputRequired(t, "prompt-round-1", requests))
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "gather"}, prompt); err != nil {
		t.Fatal(err)
	}
	resource := func(_ context.Context, req *ResourceRequest) (*mcplib.ReadResourceResult, error) {
		calls.Add(1)
		if state, ok := req.Params.RequestState.Get(); ok {
			item, err := mcplib.ReadResourceResultFieldsContentsItemFromTextResourceContents(mcplib.TextResourceContents{URI: req.Params.URI,
				Text: state + " " + answers(t, req.Params.InputResponses)})
			if err != nil {
				return nil, err
			}
			return &mcplib.ReadResourceResult{Contents: []mcplib.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
		}
		return nil, req.RequireInput(inputRequired(t, "resource-round-1", requests))
	}
	if err := AddResourceTemplate(server, &ResourceTemplateRegistration{Name: "gather", URITemplate: "file:///gather/{name}"}, resource); err != nil {
		t.Fatal(err)
	}
	return server
}

func toolStructured(t *testing.T, result *mcplib.CallToolResult) string {
	t.Helper()
	raw, ok := result.StructuredContent.Get()
	if !ok {
		t.Fatalf("FAIL tool result has no structured content: %+v", result)
	}
	return string(raw)
}

// TestInputRequiredFulfillmentLive covers every input kind through tools,
// prompts and resources: the client dispatches each request to the matching
// callback and the server's second round sees the answers and its state.
func TestInputRequiredFulfillmentLive(t *testing.T) {
	requests := map[string]string{"ask": elicitationInput, "sample": samplingInput, "roots": rootsInput}
	var calls atomic.Int32
	var log []string
	pair := connectLive(t, inputServer(t, requests, &calls), fulfillingClient(t, &log))
	ctx := liveContext(t)
	want := "ask=accept:ada roots=file:///workspace sample=fixture-model:sampled"

	result, err := pair.client.CallTool(ctx, "gather", nil)
	if err != nil {
		t.Fatalf("FAIL tool fulfillment: %v", err)
	}
	if got := toolStructured(t, result); got != `{"answers":"`+want+`","state":"tool-round-1"}` {
		t.Errorf("FAIL tool second round: %s", got)
	}
	if strings.Join(log, ",") != "elicitation,roots,sampling" {
		t.Errorf("FAIL callbacks ran out of key order or kind: %v", log)
	}

	prompt, err := pair.client.GetPrompt(ctx, "gather", nil)
	if err != nil {
		t.Fatalf("FAIL prompt fulfillment: %v", err)
	}
	if got := promptText(t, prompt); got != "prompt-round-1 "+want {
		t.Errorf("FAIL prompt second round: %q", got)
	}

	read, err := pair.client.ReadResource(ctx, "file:///gather/x")
	if err != nil {
		t.Fatalf("FAIL resource fulfillment: %v", err)
	}
	text, err := read.Contents[0].AsTextResourceContents()
	if err != nil || text.Text != "resource-round-1 "+want {
		t.Errorf("FAIL resource second round: %+v %v", text, err)
	}
	if calls.Load() != 6 {
		t.Errorf("FAIL handler rounds: %d", calls.Load())
	}
}

// TestInputRequiredCallbackFailures pins each client-side refusal: a missing
// callback, a callback error, a nil answer and an answer of the wrong kind
// all end the operation with a typed error and no further round.
func TestInputRequiredCallbackFailures(t *testing.T) {
	answer := func(body string, err error) InputHandler {
		return func(context.Context, *mcplib.InputRequest) (*mcplib.InputResponse, error) {
			if err != nil || body == "" {
				return nil, err
			}
			return decodeOwned[mcplib.InputResponse](t, body), nil
		}
	}
	cases := []struct {
		name    string
		options *ClientOptions
		kind    error
	}{
		{"missing-callback", &ClientOptions{Sampling: answer(`{"role":"assistant","model":"m","content":{"type":"text","text":"x"}}`, nil)}, ErrProtocol},
		{"callback-error", &ClientOptions{Elicitation: answer("", errors.New("user unavailable"))}, ErrToolCall},
		{"nil-answer", &ClientOptions{Elicitation: answer("", nil)}, ErrProtocol},
		{"wrong-kind", &ClientOptions{Elicitation: answer(`{"roots":[{"uri":"file:///workspace"}]}`, nil)}, ErrProtocol},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			pair := connectLive(t, inputServer(t, map[string]string{"ask": elicitationInput}, &calls), test.options)
			_, err := pair.client.CallTool(liveContext(t), "gather", nil)
			if !errors.Is(err, test.kind) {
				t.Errorf("FAIL %s: got %v, want %v", test.name, err, test.kind)
			}
			if calls.Load() != 1 {
				t.Errorf("FAIL %s retried the handler: %d rounds", test.name, calls.Load())
			}
		})
	}
}

// TestInputRequiredCancelledDuringFulfillment pins that a caller cancellation
// observed while fulfilling classifies as cancelled.
func TestInputRequiredCancelledDuringFulfillment(t *testing.T) {
	ctx, cancel := context.WithCancel(liveContext(t))
	options := &ClientOptions{Elicitation: func(ctx context.Context, _ *mcplib.InputRequest) (*mcplib.InputResponse, error) {
		cancel()
		return nil, ctx.Err()
	}}
	var calls atomic.Int32
	pair := connectLive(t, inputServer(t, map[string]string{"ask": elicitationInput, "next": elicitationInput}, &calls), options)
	if _, err := pair.client.CallTool(ctx, "gather", nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("FAIL cancellation during fulfillment: %v", err)
	}
}

// TestInputRequiredRoundBounds pins the pinned-SDK bounds: ten calls in all,
// and three rounds that request nothing and carry no state. A round whose
// state changes is progress; TestStateProgressBounds covers that accounting.
func TestInputRequiredRoundBounds(t *testing.T) {
	cases := []struct {
		name     string
		requests map[string]string
		state    bool
		rounds   int32
	}{
		{"ten-calls", map[string]string{"ask": elicitationInput}, true, 10},
		{"three-empty", map[string]string{}, false, 3},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := newTestServer(t)
			endless := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
				round := calls.Add(1)
				state := ""
				if test.state {
					state = fmt.Sprint("round-", round)
				}
				return nil, nil, req.RequireInput(inputRequired(t, state, test.requests))
			}
			if err := AddTool(server, &ToolRegistration{Name: "endless"}, endless); err != nil {
				t.Fatal(err)
			}
			var log []string
			pair := connectLive(t, server, fulfillingClient(t, &log))
			if _, err := pair.client.CallTool(liveContext(t), "endless", nil); !errors.Is(err, ErrResourceLimit) {
				t.Errorf("FAIL unbounded input rounds: %v", err)
			}
			if calls.Load() != test.rounds {
				t.Errorf("FAIL rounds before the bound: got %d, want %d", calls.Load(), test.rounds)
			}
		})
	}
}

// TestRequireInputValidation pins RequireInput's own refusals.
func TestRequireInputValidation(t *testing.T) {
	var absent *ToolRequest
	if err := absent.RequireInput(&mcplib.InputRequiredResult{ResultType: "input_required"}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil request accepted input: %v", err)
	}
	request := &ToolRequest{}
	if err := request.RequireInput(nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil input-required result accepted: %v", err)
	}
	malformed := &mcplib.InputRequiredResult{ResultType: "input_required",
		InputRequests: mcplib.Present(mcplib.InputRequests{Additional: map[string]mcplib.InputRequest{"empty": {}}})}
	if err := request.RequireInput(malformed); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL non-canonical input-required result accepted: %v", err)
	}
	if request.inputRequired != nil {
		t.Error("FAIL rejected input-required result was retained")
	}
	valid := inputRequired(t, "state", map[string]string{"roots": rootsInput})
	if err := request.RequireInput(valid); err != nil {
		t.Fatalf("FAIL valid input-required result rejected: %v", err)
	}
	valid.RequestState = mcplib.Present("mutated")
	if state, _ := request.inputRequired.RequestState.Get(); state != "state" {
		t.Errorf("FAIL retained result aliases the caller's value: %q", state)
	}
}
