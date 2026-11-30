package consumers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// The recall fixture mirrors mcp-server-recall: a read-only server (the safe
// tools search, list and get) and an admin server (every tool) on /mcp and
// /mcp/internal in one process. Tools are typed with closed schemas; search
// carries an explicit schema whose namespace enum follows configuration,
// like recall's mcpschema.Derive. Results are structured-only. A reload
// removes the data tools and registers them again from the new configuration
// while clients stay connected. Recall's config watcher is stood in for by an
// admin tool, reload_tools, so the same reload runs on every transport.

type recallSearchInput struct {
	Namespace string `json:"namespace,omitempty"`
	Query     string `json:"query"`
	Limit     int    `json:"limit,omitempty"`
}

type recallHit struct {
	Key   string `json:"key"`
	Score int    `json:"score"`
}

type recallSearchOutput struct {
	Generation int         `json:"generation"`
	Namespace  string      `json:"namespace"`
	Hits       []recallHit `json:"hits"`
}

type recallListInput struct {
	Namespace string `json:"namespace"`
}

type recallListOutput struct {
	Generation int      `json:"generation"`
	Keys       []string `json:"keys"`
}

type recallGetInput struct {
	Namespace string `json:"namespace"`
	Key       string `json:"key"`
}

type recallGetOutput struct {
	Generation int    `json:"generation"`
	Key        string `json:"key"`
	Value      string `json:"value"`
}

type recallRememberInput struct {
	Text string `json:"text"`
}

type recallKeyOutput struct {
	Key string `json:"key"`
}

type recallEmpty struct{}

type recallExportOutput struct {
	Generation int `json:"generation"`
	Exported   int `json:"exported"`
}

type recallExportOutputV2 struct {
	Generation int    `json:"generation"`
	Exported   int    `json:"exported"`
	Format     string `json:"format"`
}

type recallIngestInput struct {
	Path string `json:"path"`
}

type recallReloadInput struct {
	AwaitExport bool `json:"await_export,omitempty"`
}

type recallReloadOutput struct {
	Generation int `json:"generation"`
}

var recallSafeTools = []string{"get", "list", "search"}

type recallFixture struct {
	public, admin *mcp.Server

	mu         sync.Mutex
	generation int
	entered    chan struct{}
	release    chan struct{}
	released   sync.Once
}

// recallNamespaces is the configuration of one generation.
func recallNamespaces(generation int) []string {
	namespaces := []string{"memories", "projects", "standards"}
	if generation > 1 {
		namespaces = append(namespaces, "ecosystem")
	}
	return namespaces
}

func recallSearchSchema(generation int) map[string]any {
	namespaces := make([]any, 0, 4)
	for _, name := range recallNamespaces(generation) {
		namespaces = append(namespaces, name)
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"query"},
		"properties": map[string]any{
			"namespace": map[string]any{"type": "string", "enum": namespaces},
			"query":     map[string]any{"type": "string"},
			"limit":     map[string]any{"type": "integer", "minimum": 1},
		},
	}
}

// structuredOnly is recall's result shape: structuredContent, no content.
func structuredOnly() *p.CallToolResult {
	return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{}}
}

func newRecallFixture() (*recallFixture, error) {
	fixture := &recallFixture{generation: 1, entered: make(chan struct{}, 1), release: make(chan struct{})}
	var err error
	if fixture.public, err = mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "recall-readonly", Version: "1"}, DeclareTools: true}); err != nil {
		return nil, err
	}
	if fixture.admin, err = mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "recall-internal", Version: "1"}, DeclareTools: true}); err != nil {
		return nil, err
	}
	if err := recallDataTools(fixture.public, 1, false, nil); err != nil {
		return nil, err
	}
	if err := recallDataTools(fixture.admin, 1, true, fixture); err != nil {
		return nil, err
	}
	err = mcp.AddTool(fixture.admin, &mcp.ToolRegistration{Name: "reload_tools", Description: "stands in for recall's config watcher"},
		func(ctx context.Context, _ *mcp.ToolRequest, input recallReloadInput) (*p.CallToolResult, recallReloadOutput, error) {
			if input.AwaitExport {
				select {
				case <-fixture.entered:
				case <-ctx.Done():
					return nil, recallReloadOutput{}, ctx.Err()
				}
			}
			generation, err := fixture.reload()
			fixture.released.Do(func() { close(fixture.release) })
			return nil, recallReloadOutput{Generation: generation}, err
		})
	return fixture, err
}

// reload is recall's ReloadTools: remove every data tool, register them again.
func (f *recallFixture) reload() (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := append(slices.Clone(recallSafeTools), "remember", "export_records", "ingest_files")
	f.admin.RemoveTools(names...)
	f.generation++
	return f.generation, recallDataTools(f.admin, f.generation, true, f)
}

func recallDataTools(server *mcp.Server, generation int, admin bool, fixture *recallFixture) error {
	err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "search", Description: "fuzzy semantic scanner", InputSchema: recallSearchSchema(generation)},
		func(_ context.Context, _ *mcp.ToolRequest, input recallSearchInput) (*p.CallToolResult, recallSearchOutput, error) {
			if input.Namespace == "" {
				input.Namespace = "standards"
			}
			return structuredOnly(), recallSearchOutput{Generation: generation, Namespace: input.Namespace,
				Hits: []recallHit{{Key: input.Namespace + "/" + input.Query, Score: 9}}}, nil
		})
	if err != nil {
		return err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "list", Description: "partition URI dump"},
		func(_ context.Context, _ *mcp.ToolRequest, input recallListInput) (*p.CallToolResult, recallListOutput, error) {
			return structuredOnly(), recallListOutput{Generation: generation, Keys: []string{input.Namespace + "/a", input.Namespace + "/b"}}, nil
		})
	if err != nil {
		return err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "get", Description: "precision payload retriever"},
		func(_ context.Context, _ *mcp.ToolRequest, input recallGetInput) (*p.CallToolResult, recallGetOutput, error) {
			return structuredOnly(), recallGetOutput{Generation: generation, Key: input.Key, Value: "value of " + input.Key}, nil
		})
	if err != nil || !admin {
		return err
	}
	// The generation-2 configuration disables remember: the reload removes it
	// and does not register it again.
	if generation < 2 {
		err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "remember", Description: "dialogue ingestion"},
			func(_ context.Context, _ *mcp.ToolRequest, input recallRememberInput) (*p.CallToolResult, recallKeyOutput, error) {
				return structuredOnly(), recallKeyOutput{Key: fmt.Sprintf("memories/%d", len(input.Text))}, nil
			})
		if err != nil {
			return err
		}
	}
	if generation < 2 {
		// export_records holds until the reload has run, so the reload happens
		// while this call is in flight (FA24).
		return mcp.AddTool(server, &mcp.ToolRegistration{Name: "export_records", Description: "JSONL backup"},
			func(ctx context.Context, _ *mcp.ToolRequest, _ recallEmpty) (*p.CallToolResult, recallExportOutput, error) {
				fixture.entered <- struct{}{}
				select {
				case <-fixture.release:
				case <-ctx.Done():
					return nil, recallExportOutput{}, ctx.Err()
				}
				return structuredOnly(), recallExportOutput{Generation: generation, Exported: 42}, nil
			})
	}
	// The generation-2 export declares a required format member, so the
	// in-flight generation-1 output conforms only to its own admitted schema.
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "export_records", Description: "JSONL backup"},
		func(context.Context, *mcp.ToolRequest, recallEmpty) (*p.CallToolResult, recallExportOutputV2, error) {
			return structuredOnly(), recallExportOutputV2{Generation: generation, Exported: 42, Format: "jsonl"}, nil
		})
	if err != nil {
		return err
	}
	return mcp.AddTool(server, &mcp.ToolRegistration{Name: "ingest_files", Description: "documentation library importer"},
		func(_ context.Context, _ *mcp.ToolRequest, input recallIngestInput) (*p.CallToolResult, recallKeyOutput, error) {
			return structuredOnly(), recallKeyOutput{Key: "memories/" + input.Path}, nil
		})
}

type listChanges struct {
	tools        chan struct{}
	acknowledged chan struct{}
}

func listChangeOptions() (*mcp.ClientOptions, listChanges) {
	seen := listChanges{tools: make(chan struct{}, 16), acknowledged: make(chan struct{}, 4)}
	return &mcp.ClientOptions{
		ToolsChanged: func(context.Context) { seen.tools <- struct{}{} },
		SubscriptionsAcknowledged: func(context.Context, *mcp.RequestContext[p.SubscriptionsAcknowledgedNotificationParams]) {
			seen.acknowledged <- struct{}{}
		},
	}, seen
}

func await(t *testing.T, ctx context.Context, channel chan struct{}, what string) {
	t.Helper()
	select {
	case <-channel:
	case <-ctx.Done():
		t.Fatalf("FAIL %s: %v", what, ctx.Err())
	}
}

func searchOutput(t *testing.T, result *p.CallToolResult) recallSearchOutput {
	t.Helper()
	var output recallSearchOutput
	if isError(result) {
		t.Errorf("FAIL search failed: %s", wire(t, result))
		return output
	}
	if len(result.Content) != 0 {
		t.Errorf("FAIL recall result is not structured-only: %s", wire(t, result))
	}
	if err := json.Unmarshal(structured(t, result), &output); err != nil {
		t.Errorf("FAIL search output: %v", err)
	}
	return output
}

func names(listed map[string]p.Tool) []string {
	result := make([]string, 0, len(listed))
	for name := range listed {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

func TestConsumerRecall(t *testing.T) {
	for _, kind := range transports {
		t.Run(kind, func(t *testing.T) {
			ctx := deadline(t)
			options, seen := listChangeOptions()
			session := open(t, kind, "recall", options)

			t.Run("closed-schema", func(t *testing.T) {
				for _, check := range []struct {
					tool      string
					arguments map[string]any
					keyword   string
				}{
					{"search", map[string]any{"query": "x", "bogus": true}, "additionalProperties"},
					{"search", map[string]any{"namespace": "standards"}, "required"},
					{"search", map[string]any{"namespace": "ecosystem", "query": "x"}, "enum"},
					{"get", map[string]any{"namespace": "standards", "key": "a", "bogus": 1}, "additionalProperties"},
					{"list", map[string]any{}, "required"},
				} {
					result := call(t, ctx, session, check.tool, check.arguments)
					if !isError(result) || !strings.Contains(texts(result), check.keyword) || result.StructuredContent.IsPresent() {
						t.Errorf("FAIL %s %v: want isError naming %s, got %s", check.tool, check.arguments, check.keyword, wire(t, result))
					}
				}
			})

			t.Run("structured-only", func(t *testing.T) {
				listed := tools(t, ctx, session)
				for _, name := range []string{"search", "get", "list", "export_records"} {
					if tool, ok := listed[name]; !ok || tool.OutputSchema == nil {
						t.Errorf("FAIL %s missing or without outputSchema: %+v", name, tool)
					}
				}
				output := searchOutput(t, call(t, ctx, session, "search", map[string]any{"namespace": "projects", "query": "auth", "limit": 2}))
				if output.Generation != 1 || output.Namespace != "projects" || len(output.Hits) != 1 || output.Hits[0].Key != "projects/auth" {
					t.Errorf("FAIL search output %+v", output)
				}
				got := call(t, ctx, session, "get", map[string]any{"namespace": "standards", "key": "go"})
				if isError(got) || len(got.Content) != 0 || !sameJSON(t, structured(t, got), []byte(`{"generation":1,"key":"go","value":"value of go"}`)) {
					t.Errorf("FAIL get result %s", wire(t, got))
				}
			})

			t.Run("reload", func(t *testing.T) {
				await(t, ctx, seen.acknowledged, "subscriptions/listen not acknowledged")
				type outcome struct {
					result *p.CallToolResult
					err    error
				}
				exported := make(chan outcome, 1)
				go func() {
					result, err := session.CallTool(ctx, "export_records", map[string]any{})
					exported <- outcome{result, err}
				}()
				reloaded := call(t, ctx, session, "reload_tools", map[string]any{"await_export": true})
				if isError(reloaded) || !sameJSON(t, structured(t, reloaded), []byte(`{"generation":2}`)) {
					t.Fatalf("FAIL reload: %s", wire(t, reloaded))
				}
				var inFlight outcome
				select {
				case inFlight = <-exported:
				case <-ctx.Done():
					t.Fatal("FAIL in-flight export_records never completed")
				}
				if inFlight.err != nil || isError(inFlight.result) || !sameJSON(t, structured(t, inFlight.result), []byte(`{"generation":1,"exported":42}`)) {
					t.Errorf("FAIL in-flight call did not complete on its original handler: %v %v", inFlight.err, inFlight.result)
				}
				await(t, ctx, seen.tools, "tools list_changed not delivered")
				listed := tools(t, ctx, session)
				if want := []string{"export_records", "get", "ingest_files", "list", "reload_tools", "search"}; !slices.Equal(names(listed), want) {
					t.Errorf("FAIL tools after reload %v, want %v", names(listed), want)
				}
				// A tool the reload removed and did not register again is the
				// protocol's unknown tool (FA24), not a tool execution error.
				if result, err := session.CallTool(ctx, "remember", map[string]any{"text": "after"}); !errors.Is(err, mcp.ErrToolCall) {
					t.Errorf("FAIL removed tool: want a request error, got %v %v", err, result)
				}
				if schema := wire(t, listed["search"].InputSchema); !strings.Contains(string(schema), `"ecosystem"`) {
					t.Errorf("FAIL reloaded search schema lacks the new namespace: %s", schema)
				}
				output := searchOutput(t, call(t, ctx, session, "search", map[string]any{"namespace": "ecosystem", "query": "fleet"}))
				if output.Generation != 2 || output.Namespace != "ecosystem" {
					t.Errorf("FAIL search after reload %+v", output)
				}
				export := call(t, ctx, session, "export_records", map[string]any{})
				if isError(export) || !sameJSON(t, structured(t, export), []byte(`{"generation":2,"exported":42,"format":"jsonl"}`)) {
					t.Errorf("FAIL export after reload: %s", wire(t, export))
				}
			})
		})
	}
}

// FA11: the read-only and admin servers serve two endpoints in one process; a
// reload of the admin server leaves the read-only endpoint as it was.
func TestConsumerRecallTwoEndpoints(t *testing.T) {
	ctx := deadline(t)
	fixture, err := newRecallFixture()
	if err != nil {
		t.Fatal(err)
	}
	listener := recallHTTP(t, fixture)
	publicOptions, publicSeen := listChangeOptions()
	public := dial(t, newClient(t, publicOptions), listener+"/mcp")
	adminOptions, adminSeen := listChangeOptions()
	admin := dial(t, newClient(t, adminOptions), listener+"/mcp/internal")
	if got := names(tools(t, ctx, public)); !slices.Equal(got, recallSafeTools) {
		t.Errorf("FAIL read-only tools %v, want %v", got, recallSafeTools)
	}
	if got := names(tools(t, ctx, admin)); !slices.Equal(got, []string{"export_records", "get", "list", "reload_tools", "remember", "search"}) {
		t.Errorf("FAIL admin tools %v", got)
	}
	await(t, ctx, publicSeen.acknowledged, "read-only listen not acknowledged")
	await(t, ctx, adminSeen.acknowledged, "admin listen not acknowledged")
	if result := call(t, ctx, admin, "reload_tools", map[string]any{}); isError(result) {
		t.Fatalf("FAIL admin reload: %s", wire(t, result))
	}
	await(t, ctx, adminSeen.tools, "admin tools list_changed not delivered")
	if got := names(tools(t, ctx, admin)); !slices.Equal(got, []string{"export_records", "get", "ingest_files", "list", "reload_tools", "search"}) {
		t.Errorf("FAIL admin reload not visible on the admin endpoint: %v", got)
	}
	if got := names(tools(t, ctx, public)); !slices.Equal(got, recallSafeTools) {
		t.Errorf("FAIL admin reload changed the read-only tools: %v", got)
	}
	if output := searchOutput(t, call(t, ctx, public, "search", map[string]any{"query": "x"})); output.Generation != 1 {
		t.Errorf("FAIL admin reload reached the read-only server: %+v", output)
	}
	if result := call(t, ctx, public, "search", map[string]any{"namespace": "ecosystem", "query": "x"}); !isError(result) {
		t.Errorf("FAIL read-only schema took the admin configuration: %s", wire(t, result))
	}
	select {
	case <-publicSeen.tools:
		t.Error("FAIL read-only client received the admin list_changed")
	default:
	}
}

func recallHTTP(t *testing.T, fixture *recallFixture) string {
	t.Helper()
	public, err := fixture.public.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := fixture.admin.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", public)
	mux.Handle("/mcp/internal", admin)
	listener := httptest.NewServer(mux)
	t.Cleanup(listener.Close)
	return listener.URL
}

// EI06: a go-sdk v1.6.1 RecallClient calls the read-only endpoint, which
// serves it a legacy session next to modern clients.
func TestConsumerRecallLegacyClient(t *testing.T) {
	ctx := deadline(t)
	fixture, err := newRecallFixture()
	if err != nil {
		t.Fatal(err)
	}
	endpoint := recallHTTP(t, fixture) + "/mcp"
	modern := dial(t, newClient(t, nil), endpoint)
	command := exec.CommandContext(ctx, legacyPeerBinary(t), "-mode", "recall-client-http", "-url", endpoint)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("FAIL legacy client: %v\n%s", err, output)
	}
	reported := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		if line, found := strings.CutPrefix(scanner.Text(), "REPORT "); found {
			key, value, _ := strings.Cut(line, "=")
			reported[key] = value
		}
	}
	for key, want := range map[string]string{"negotiated": "2025-11-25", "session": "true", "tools": strings.Join(recallSafeTools, ","),
		"search.isError": "false", "search.content": "0", "unknown.isError": "true"} {
		if reported[key] != want {
			t.Errorf("FAIL legacy %s = %q, want %q\n%s", key, reported[key], want, output)
		}
	}
	if !sameJSON(t, []byte(reported["search.structured"]), []byte(`{"generation":1,"namespace":"standards","hits":[{"key":"standards/legacy","score":9}]}`)) {
		t.Errorf("FAIL legacy structured search %q", reported["search.structured"])
	}
	if !strings.Contains(reported["unknown.text"], "additionalProperties") {
		t.Errorf("FAIL legacy unknown-member message %q", reported["unknown.text"])
	}
	if output := searchOutput(t, call(t, ctx, modern, "search", map[string]any{"query": "modern"})); output.Generation != 1 {
		t.Errorf("FAIL modern client beside the legacy session: %+v", output)
	}
}
