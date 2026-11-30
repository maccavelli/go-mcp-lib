package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/conformance/fixture"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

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

func fixtureURL(t *testing.T) string {
	t.Helper()
	server, err := fixture.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	handler, err := fixture.Handler(server)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	return listener.URL + "/mcp"
}

// TestScenariosAgainstFixture runs each scenario route against the library's
// own server fixture.
func TestScenariosAgainstFixture(t *testing.T) {
	url := fixtureURL(t)
	cases := []struct {
		scenario, context string
		want              int
	}{
		{"tools_call", "", 0},
		{"auth/metadata-default", "", 0},
		{"request-metadata", "", 0},
		{"json-schema-ref-no-deref", "", 0},
		{"http-standard-headers", "", 0},
		{"http-custom-headers", `{"name":"http-custom-headers","toolCalls":[{"name":"test_custom_header","arguments":{"region":"us-west1"}}]}`, 0},
		{"http-custom-headers", `{"toolCalls":[{"name":"absent_tool","arguments":{}}]}`, 1},
		// The adapter answers every elicitation {confirmed: true}; the
		// fixture's request-state tool wants {ok: true} and re-asks until the
		// library's round limit, so this route reports that one failure.
		{"http-invalid-tool-headers", "", 1},
		{"json-schema-2020-12-preservation", "", 1},
	}
	for _, c := range cases {
		var stderr bytes.Buffer
		if got := run(deadline(t), c.scenario, c.context, []string{url}, &stderr); got != c.want {
			t.Errorf("FAIL %s exit %d, want %d: %s", c.scenario, got, c.want, stderr.String())
		}
	}
}

// TestRunUsage pins the argument, context and connection failures.
func TestRunUsage(t *testing.T) {
	var stderr bytes.Buffer
	ctx := deadline(t)
	if got := run(ctx, "tools_call", "", nil, &stderr); got != 2 {
		t.Errorf("FAIL missing URL exit %d", got)
	}
	if got := run(ctx, "", "", []string{"http://127.0.0.1:1/mcp"}, &stderr); got != 2 {
		t.Errorf("FAIL missing scenario exit %d", got)
	}
	if got := run(ctx, "tools_call", "{", []string{"http://127.0.0.1:1/mcp"}, &stderr); got != 2 {
		t.Errorf("FAIL malformed context exit %d", got)
	}
	if got := run(ctx, "tools_call", "", []string{"not a url"}, &stderr); got != 1 {
		t.Errorf("FAIL bad endpoint exit %d", got)
	}
}

// mrtrServer serves the sep-2322-client-request-state tools and records what
// the unrelated call carried while the echo tool's input round was open.
type mrtrServer struct {
	mu        sync.Mutex
	unrelated []string
	echoState string
}

func (m *mrtrServer) url(t *testing.T) string {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "mrtr", Version: "1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	ask := map[string]string{"confirm": `{"method":"elicitation/create","params":{"message":"Confirm?","requestedSchema":{"type":"object","properties":{"confirmed":{"type":"boolean"}}}}}`}
	require := func(r *mcp.ToolRequest, state string) error {
		requests := map[string]p.InputRequest{}
		for key, raw := range ask {
			request, err := fixture.Decode[p.InputRequest](raw)
			if err != nil {
				return err
			}
			requests[key] = *request
		}
		result, err := mcp.InputRequired(requests, state)
		if err != nil {
			return err
		}
		return r.RequireInput(result)
	}
	tools := map[string]func(*mcp.ToolRequest) (*p.CallToolResult, error){
		"test_mrtr_echo_state": func(r *mcp.ToolRequest) (*p.CallToolResult, error) {
			if state, ok := r.Params.RequestState.Get(); ok {
				m.mu.Lock()
				m.echoState = state
				m.mu.Unlock()
				return mcp.TextResult("echo-ok"), nil
			}
			return nil, require(r, "opaque-state")
		},
		"test_mrtr_no_state": func(r *mcp.ToolRequest) (*p.CallToolResult, error) {
			if r.Params.InputResponses.IsPresent() {
				return mcp.TextResult("no-state-ok"), nil
			}
			return nil, require(r, "")
		},
		"test_mrtr_unrelated": func(r *mcp.ToolRequest) (*p.CallToolResult, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			state, _ := r.Params.RequestState.Get()
			m.unrelated = append(m.unrelated, state)
			return mcp.TextResult("unrelated-ok"), nil
		},
		"test_mrtr_no_result_type": func(*mcp.ToolRequest) (*p.CallToolResult, error) {
			return mcp.TextResult("no-result-type-test-ok"), nil
		},
	}
	for name, handler := range tools {
		handler := handler
		err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name, InputSchema: map[string]any{"type": "object"}},
			func(_ context.Context, r *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
				result, err := handler(r)
				return result, nil, err
			})
		if err != nil {
			t.Fatal(err)
		}
	}
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	return listener.URL
}

// TestRequestStateScenario pins the MRTR route: the state is echoed, and the
// unrelated call made during the open round carries none.
func TestRequestStateScenario(t *testing.T) {
	server := &mrtrServer{}
	url := server.url(t)
	var stderr bytes.Buffer
	if got := run(deadline(t), "sep-2322-client-request-state", "", []string{url}, &stderr); got != 0 {
		t.Fatalf("FAIL exit %d: %s", got, stderr.String())
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.echoState != "opaque-state" {
		t.Errorf("FAIL echoed state %q", server.echoState)
	}
	if len(server.unrelated) != 1 || server.unrelated[0] != "" {
		t.Errorf("FAIL unrelated calls %q", server.unrelated)
	}
}

// TestAnswerRejectsUnknownMethod pins the adapter's input dispatch.
func TestAnswerRejectsUnknownMethod(t *testing.T) {
	a := &adapter{}
	for _, raw := range []string{`{"method":"sampling/createMessage","params":{"messages":[],"maxTokens":1}}`, `{"method":"roots/list","params":{}}`} {
		request, err := fixture.Decode[p.InputRequest](raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.answer(deadline(t), request); err != nil {
			t.Errorf("FAIL answer %s: %v", raw, err)
		}
	}
	if _, err := a.answer(deadline(t), nil); err == nil || !strings.Contains(err.Error(), "input request required") {
		t.Errorf("FAIL nil request: %v", err)
	}
}
