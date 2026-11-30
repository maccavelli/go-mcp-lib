package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// continuationState exercises characters a re-encoding could alter: JSON and
// HTML escapes, base64 punctuation and non-ASCII text.
const continuationState = "opaque+/=<&>\"\\ é✓"

// causes renders an error with its unwrapped chain, so a failure names the
// underlying cause rather than only the bounded public message.
func causes(err error) string {
	parts := []string{}
	for ; err != nil; err = errors.Unwrap(err) {
		parts = append(parts, err.Error())
	}
	return strings.Join(parts, " <- ")
}

// stateOnly is an input-required result that carries state and no requests.
func stateOnly(state string) *mcplib.InputRequiredResult {
	return &mcplib.InputRequiredResult{ResultType: "input_required", RequestState: mcplib.Present(state)}
}

// retryLog records what each handler round received.
type retryLog struct {
	mu     sync.Mutex
	rounds []string
}

func (l *retryLog) add(kind string, state mcplib.Field[string], responses mcplib.Field[mcplib.InputResponses]) {
	l.mu.Lock()
	defer l.mu.Unlock()
	value, present := state.Get()
	l.rounds = append(l.rounds, fmt.Sprintf("%s state=%t:%q responses=%t", kind, present, value, responses.IsPresent()))
}

func (l *retryLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.rounds...)
}

// stateOnlyServer registers a tool, prompt and resource template that answer
// the first round with a state-only result and complete once the state comes
// back.
func stateOnlyServer(t *testing.T, log *retryLog) *Server {
	t.Helper()
	server := newTestServer(t)
	tool := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
		log.add("tool", req.Params.RequestState, req.Params.InputResponses)
		if state, ok := req.Params.RequestState.Get(); ok {
			return nil, map[string]any{"state": state}, nil
		}
		return nil, nil, req.RequireInput(stateOnly(continuationState))
	}
	if err := AddTool(server, &ToolRegistration{Name: "continue"}, tool); err != nil {
		t.Fatal(err)
	}
	prompt := func(_ context.Context, req *PromptRequest) (*mcplib.GetPromptResult, error) {
		log.add("prompt", req.Params.RequestState, req.Params.InputResponses)
		if state, ok := req.Params.RequestState.Get(); ok {
			text := mcplib.TextContent{Type: "text", Text: state}
			content, err := mcplib.ContentBlockFromTextContent(text)
			if err != nil {
				return nil, err
			}
			return &mcplib.GetPromptResult{ResultType: "complete", Messages: []mcplib.PromptMessage{{Role: "user", Content: content}}}, nil
		}
		return nil, req.RequireInput(stateOnly(continuationState))
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "continue"}, prompt); err != nil {
		t.Fatal(err)
	}
	resource := func(_ context.Context, req *ResourceRequest) (*mcplib.ReadResourceResult, error) {
		log.add("resource", req.Params.RequestState, req.Params.InputResponses)
		if state, ok := req.Params.RequestState.Get(); ok {
			item, err := mcplib.ReadResourceResultFieldsContentsItemFromTextResourceContents(mcplib.TextResourceContents{URI: req.Params.URI, Text: state})
			if err != nil {
				return nil, err
			}
			return &mcplib.ReadResourceResult{Contents: []mcplib.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
		}
		return nil, req.RequireInput(stateOnly(continuationState))
	}
	if err := AddResourceTemplate(server, &ResourceTemplateRegistration{Name: "continue", URITemplate: "file:///continue/{name}"}, resource); err != nil {
		t.Fatal(err)
	}
	return server
}

// TestStateOnlyContinuationLive pins the state-only continuation for tools,
// prompts and resources: the client retries at once with no inputResponses,
// the handler sees the exact state, and the call then completes.
func TestStateOnlyContinuationLive(t *testing.T) {
	log := &retryLog{}
	pair := connectLive(t, stateOnlyServer(t, log), nil)
	ctx := liveContext(t)

	result, err := pair.client.CallTool(ctx, "continue", nil)
	if err != nil {
		t.Fatalf("FAIL tool continuation: %v", causes(err))
	}
	var output struct {
		State string `json:"state"`
	}
	raw, ok := result.StructuredContent.Get()
	if !ok || json.Unmarshal(raw, &output) != nil || output.State != continuationState {
		t.Errorf("FAIL tool continuation result: %s", raw)
	}
	prompt, err := pair.client.GetPrompt(ctx, "continue", nil)
	if err != nil {
		t.Fatalf("FAIL prompt continuation: %v", causes(err))
	}
	if got := promptText(t, prompt); got != continuationState {
		t.Errorf("FAIL prompt continuation state: %q", got)
	}
	read, err := pair.client.ReadResource(ctx, "file:///continue/x")
	if err != nil {
		t.Fatalf("FAIL resource continuation: %v", causes(err))
	}
	text, err := read.Contents[0].AsTextResourceContents()
	if err != nil || text.Text != continuationState {
		t.Errorf("FAIL resource continuation state: %+v %v", text, err)
	}
	retry := fmt.Sprintf("state=true:%q responses=false", continuationState)
	wantRounds := []string{"tool state=false:\"\" responses=false", "tool " + retry,
		"prompt state=false:\"\" responses=false", "prompt " + retry,
		"resource state=false:\"\" responses=false", "resource " + retry}
	if got := log.snapshot(); fmt.Sprint(got) != fmt.Sprint(wantRounds) {
		t.Errorf("FAIL handler rounds:\n got %q\nwant %q", got, wantRounds)
	}
}

// TestRetryWithoutStateSendsNone pins the spec MUST NOT: when the server's
// input-required result carries no requestState, the retry carries none, even
// when the caller's first request carried one.
func TestRetryWithoutStateSendsNone(t *testing.T) {
	log := &retryLog{}
	server := newTestServer(t)
	var calls atomic.Int32
	tool := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
		log.add("tool", req.Params.RequestState, req.Params.InputResponses)
		if calls.Add(1) > 1 {
			return nil, map[string]any{"done": true}, nil
		}
		return nil, nil, req.RequireInput(decodeOwned[mcplib.InputRequiredResult](t,
			`{"resultType":"input_required","inputRequests":{"ask":`+elicitationInput+`}}`))
	}
	if err := AddTool(server, &ToolRegistration{Name: "stateless"}, tool); err != nil {
		t.Fatal(err)
	}
	var callbacks []string
	pair := connectLive(t, server, fulfillingClient(t, &callbacks))
	// Arguments stay absent: CallToolWithParams omits them from the wire
	// (TestWithParamsOmitAbsentFields), so no explicit {} is needed here.
	params := &mcplib.CallToolRequestParams{Name: "stateless", RequestState: mcplib.Present("caller-state")}
	if _, err := pair.client.CallToolWithParams(liveContext(t), params); err != nil {
		t.Fatalf("FAIL stateless input round: %v", causes(err))
	}
	want := []string{`tool state=true:"caller-state" responses=false`, `tool state=false:"" responses=true`}
	if got := log.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("FAIL retry state:\n got %q\nwant %q", got, want)
	}
}

// TestStateProgressBounds pins progress accounting: a round whose state
// differs from the previous one is progress up to the ten-call cap, while a
// state-only round that repeats its state counts toward the no-progress bound.
func TestStateProgressBounds(t *testing.T) {
	cases := []struct {
		name   string
		finish int32 // the round that completes; 0 never completes
		state  func(round int32) string
		calls  int32
		kind   error
	}{
		{"changing-completes", 7, func(round int32) string { return fmt.Sprint("step-", round) }, 7, nil},
		{"changing-hits-cap", 0, func(round int32) string { return fmt.Sprint("step-", round) }, 10, ErrResourceLimit},
		{"unchanged-no-progress", 0, func(int32) string { return "same" }, 4, ErrResourceLimit},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			server := newTestServer(t)
			var calls atomic.Int32
			var echoed []string
			var mu sync.Mutex
			tool := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
				round := calls.Add(1)
				state, _ := req.Params.RequestState.Get()
				mu.Lock()
				echoed = append(echoed, state)
				mu.Unlock()
				if round == test.finish {
					return nil, map[string]any{"round": round}, nil
				}
				return nil, nil, req.RequireInput(stateOnly(test.state(round)))
			}
			if err := AddTool(server, &ToolRegistration{Name: "steps"}, tool); err != nil {
				t.Fatal(err)
			}
			pair := connectLive(t, server, nil)
			_, err := pair.client.CallTool(liveContext(t), "steps", nil)
			if test.kind == nil && err != nil {
				t.Errorf("FAIL %s: %v", test.name, causes(err))
			}
			if test.kind != nil && !errors.Is(err, test.kind) {
				t.Errorf("FAIL %s: got %v, want %v", test.name, causes(err), test.kind)
			}
			if got := calls.Load(); got != test.calls {
				t.Errorf("FAIL %s rounds: got %d, want %d", test.name, got, test.calls)
			}
			mu.Lock()
			defer mu.Unlock()
			for index := 1; index < len(echoed); index++ {
				if want := test.state(int32(index)); echoed[index] != want {
					t.Errorf("FAIL %s round %d echoed %q, want %q", test.name, index+1, echoed[index], want)
				}
			}
		})
	}
}

// TestAlternatingStateHitsCap pins that a server alternating between two
// states, which is progress by the changed-state rule every round, still
// stops at the ten-call cap.
func TestAlternatingStateHitsCap(t *testing.T) {
	server := newTestServer(t)
	var calls atomic.Int32
	tool := func(_ context.Context, req *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, map[string]any, error) {
		state := "A"
		if calls.Add(1)%2 == 0 {
			state = "B"
		}
		return nil, nil, req.RequireInput(stateOnly(state))
	}
	if err := AddTool(server, &ToolRegistration{Name: "flip"}, tool); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	if _, err := pair.client.CallTool(liveContext(t), "flip", nil); !errors.Is(err, ErrResourceLimit) {
		t.Errorf("FAIL alternating state: %v", causes(err))
	}
	if got := calls.Load(); got != 10 {
		t.Errorf("FAIL alternating state rounds: got %d, want 10", got)
	}
}

// TestRequireInputNeedsRequestsOrState pins the server MUST: an
// input-required result carries inputRequests, requestState, or both.
func TestRequireInputNeedsRequestsOrState(t *testing.T) {
	cases := []struct {
		name   string
		result *mcplib.InputRequiredResult
		ok     bool
	}{
		{"neither", &mcplib.InputRequiredResult{ResultType: "input_required"}, false},
		{"empty-state", &mcplib.InputRequiredResult{ResultType: "input_required", RequestState: mcplib.Present("")}, false},
		{"null-state", &mcplib.InputRequiredResult{ResultType: "input_required", RequestState: mcplib.Null[string]()}, false},
		{"state-only", stateOnly("s"), true},
		{"requests-only", decodeOwned[mcplib.InputRequiredResult](t, `{"resultType":"input_required","inputRequests":{"roots":`+rootsInput+`}}`), true},
		{"both", inputRequired(t, "s", map[string]string{"roots": rootsInput}), true},
	}
	for _, test := range cases {
		request := &ToolRequest{}
		err := request.RequireInput(test.result)
		if test.ok && err != nil {
			t.Errorf("FAIL %s rejected: %v", test.name, err)
		}
		if !test.ok && (!errors.Is(err, ErrProtocol) || request.inputRequired != nil) {
			t.Errorf("FAIL %s accepted: %v", test.name, err)
		}
	}
}
