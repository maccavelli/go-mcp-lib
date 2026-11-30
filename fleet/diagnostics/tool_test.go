package diagnostics_test

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/fleet/diagnostics"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

func newServer(t *testing.T) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "diagnostics-test", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func connect(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	serverEnd, clientEnd := mcp.InMemoryTransport()
	if _, err := server.Connect(t.Context(), serverEnd); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "diagnostics-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(t.Context(), clientEnd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	end, ok := t.Deadline()
	if !ok {
		end = time.Now().Add(time.Minute)
	}
	ctx, cancel := context.WithDeadline(t.Context(), end.Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

// call returns the single text block of a get_internal_logs result.
func call(t *testing.T, session *mcp.ClientSession, arguments map[string]any) string {
	t.Helper()
	result, err := session.CallTool(deadline(t), diagnostics.ToolName, arguments)
	if err != nil {
		t.Fatal(err)
	}
	if failed, _ := result.IsError.Get(); failed {
		t.Fatalf("FAIL isError result: %+v", result)
	}
	if result.StructuredContent.IsPresent() {
		t.Errorf("FAIL structuredContent present: %s", must(result.StructuredContent.Get()))
	}
	if len(result.Content) != 1 {
		t.Fatalf("FAIL want one content block, got %d", len(result.Content))
	}
	text, err := result.Content[0].AsTextContent()
	if err != nil {
		t.Fatal(err)
	}
	return text.Text
}

func must(value jsontext.Value, _ bool) string { return string(value) }

func TestRegisterTool(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{})
	server := newServer(t)
	if err := diagnostics.RegisterTool(server, buffer, "recall persistence engine", nil); err != nil {
		t.Fatal(err)
	}
	if err := diagnostics.RegisterTool(server, buffer, "recall persistence engine", nil); err == nil {
		t.Error("FAIL duplicate registration accepted")
	}
	session := connect(t, server)
	tools, err := session.ListTools(deadline(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != "get_internal_logs" {
		t.Fatalf("FAIL tools: %+v", tools.Tools)
	}
	tool := tools.Tools[0]
	want := "[DIRECTIVE: RECALL_PERSISTENCE_ENGINE TELEMETRY] Retrieves diagnostic logs natively from the recall persistence engine ecosystem memory buffer. " +
		"[PROSE: Use this tool to retrieve internal system logs specifically for the recall persistence engine server when diagnosing failures or verifying execution telemetry.] " +
		"Keywords: diagnostic, logs, telemetry, recall-persistence-engine, system-buffer, debug-server"
	if tool.Description != want {
		t.Errorf("FAIL description:\n got %q\nwant %q", tool.Description, want)
	}
	schema, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Type       string                    `json:"type"`
		Properties map[string]map[string]any `json:"properties"`
		Required   []string                  `json:"required"`
		Additional any                       `json:"additionalProperties"`
	}
	if err := json.Unmarshal(schema, &document); err != nil {
		t.Fatal(err)
	}
	if document.Type != "object" || document.Properties["session_id"]["type"] != "string" ||
		document.Properties["max_lines"]["type"] != "integer" || len(document.Required) != 0 || document.Additional != nil {
		t.Errorf("FAIL input schema %s", schema)
	}
	if tool.OutputSchema != nil {
		t.Error("FAIL output schema declared for a text-only tool")
	}
	for name, domain := range map[string]string{"empty": "  ", "long": strings.Repeat("d", 151)} {
		if err := diagnostics.RegisterTool(newServer(t), buffer, domain, nil); err == nil {
			t.Errorf("FAIL %s domain accepted", name)
		}
	}
	if err := diagnostics.RegisterTool(newServer(t), nil, "x", nil); err == nil {
		t.Error("FAIL nil buffer accepted")
	}
	if err := diagnostics.RegisterTool(nil, buffer, "x", nil); err == nil {
		t.Error("FAIL nil server accepted")
	}
	for name, options := range map[string]*diagnostics.ToolOptions{
		"negative-default":  {DefaultLines: -1},
		"default-above-cap": {DefaultLines: 50, MaxLines: 10},
		"negative-output":   {MaxOutputBytes: -1},
	} {
		if err := diagnostics.RegisterTool(newServer(t), buffer, "x", options); err == nil {
			t.Errorf("FAIL %s tool options accepted", name)
		}
	}
}

func TestToolOutputs(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{})
	server := newServer(t)
	if err := diagnostics.RegisterTool(server, buffer, "duckduckgo", nil); err != nil {
		t.Fatal(err)
	}
	session := connect(t, server)
	if got := call(t, session, nil); got != "[NO LOGS AVAILABLE]" {
		t.Errorf("FAIL empty buffer: %q", got)
	}
	for line := range 1200 {
		session := "other"
		if line%3 == 0 {
			session = "abc-123"
		}
		if _, err := fmt.Fprintf(buffer, "line=%d session=%s\n", line, session); err != nil {
			t.Fatal(err)
		}
	}
	tail := func(text string) []string { return strings.Split(text, "\n") }
	cases := []struct {
		name      string
		arguments map[string]any
		lines     int
		last      string
	}{
		{"default", nil, 25, "line=1199 session=other"},
		{"zero", map[string]any{"max_lines": 0}, 25, "line=1199 session=other"},
		{"negative", map[string]any{"max_lines": -4}, 25, "line=1199 session=other"},
		{"explicit", map[string]any{"max_lines": 7}, 7, "line=1199 session=other"},
		{"capped", map[string]any{"max_lines": 5000}, 1000, "line=1199 session=other"},
		{"session", map[string]any{"session_id": "abc-123", "max_lines": 3}, 3, "line=1197 session=abc-123"},
	}
	for _, test := range cases {
		lines := tail(call(t, session, test.arguments))
		if len(lines) != test.lines || lines[len(lines)-1] != test.last {
			t.Errorf("FAIL %s: %d lines ending %q", test.name, len(lines), lines[len(lines)-1])
		}
		if test.name == "session" {
			for _, line := range lines {
				if !strings.Contains(line, "abc-123") {
					t.Errorf("FAIL session filter leaked %q", line)
				}
			}
		}
	}
	if got := call(t, session, map[string]any{"session_id": "missing"}); got != "[NO LOGS AVAILABLE FOR SESSION]" {
		t.Errorf("FAIL unmatched session: %q", got)
	}
}

func TestToolOutputByteBound(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{MaxLineBytes: 1024})
	server := newServer(t)
	if err := diagnostics.RegisterTool(server, buffer, "bound", &diagnostics.ToolOptions{MaxOutputBytes: 2048}); err != nil {
		t.Fatal(err)
	}
	for line := range 100 {
		if _, err := fmt.Fprintf(buffer, "%03d %s\n", line, strings.Repeat("y", 500)); err != nil {
			t.Fatal(err)
		}
	}
	session := connect(t, server)
	got := call(t, session, map[string]any{"max_lines": 50})
	if len(got) > 2048 {
		t.Errorf("FAIL output of %d bytes above the 2048 bound", len(got))
	}
	lines := strings.Split(got, "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "099 ") || !strings.HasPrefix(lines[0], "09") {
		t.Errorf("FAIL output is not the newest whole lines: first %q", lines[0][:8])
	}
	// One line longer than the output bound keeps its newest bytes.
	small := newBuffer(t, diagnostics.BufferOptions{})
	other := newServer(t)
	if err := diagnostics.RegisterTool(other, small, "bound", &diagnostics.ToolOptions{MaxOutputBytes: 1024}); err != nil {
		t.Fatal(err)
	}
	if _, err := small.Write([]byte(strings.Repeat("é", 2000) + "END\n")); err != nil {
		t.Fatal(err)
	}
	got = call(t, connect(t, other), nil)
	if len(got) > 1024 || !strings.HasSuffix(got, "END") || strings.ToValidUTF8(got, "?") != got {
		t.Errorf("FAIL oversized single line: %d bytes, suffix %q", len(got), got[len(got)-3:])
	}
}

type searchInput struct {
	diagnostics.BaseInput
	Query string `json:"query"`
}

func TestBaseInputEmbedded(t *testing.T) {
	server := newServer(t)
	seen := make(chan string, 2)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "search"},
		func(_ context.Context, _ *mcp.ToolRequest, in searchInput) (*p.CallToolResult, any, error) {
			seen <- in.Session() + "|" + in.Query
			return nil, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	session := connect(t, server)
	tools, err := session.ListTools(deadline(t))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := json.Marshal(tools.Tools[0].InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(schema, &document); err != nil {
		t.Fatal(err)
	}
	if _, ok := document.Properties["session_id"]; !ok || strings.Contains(strings.Join(document.Required, ","), "session_id") {
		t.Errorf("FAIL session_id must be an optional property: %s", schema)
	}
	for _, arguments := range []map[string]any{{"query": "q", "session_id": "s-1"}, {"query": "r"}} {
		if _, err := session.CallTool(deadline(t), "search", arguments); err != nil {
			t.Fatal(err)
		}
	}
	if first, second := <-seen, <-seen; first != "s-1|q" || second != "|r" {
		t.Errorf("FAIL decoded inputs %q %q", first, second)
	}
}
