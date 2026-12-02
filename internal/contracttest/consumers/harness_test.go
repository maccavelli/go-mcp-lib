package consumers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// The stdio fixtures are this test binary re-executed: childEnv names the
// fixture the child serves on its standard streams, and legacyEnv carries the
// built legacy peer to a magictools child. The child runs from init, before
// the test framework, and never returns.
const (
	childEnv  = "GO_MCP_LIB_CONSUMER_CHILD"
	legacyEnv = "GO_MCP_LIB_CONSUMER_LEGACY"
	// startupEnv carries the parent's startup budget to a child that connects
	// stdio children of its own (magictools).
	startupEnv = "GO_MCP_LIB_CONSUMER_STARTUP"
)

// startupBudget is a stdio child's discover budget (ConnectOptions.
// DiscoverTimeout, EI15), derived from the deadline of ctx: a quarter of what
// remains, at most two minutes and never below the library's five-second
// default. A child under -race on a slow runner can outlast that default
// before it reads stdin, as magictools does while it connects its downstreams.
func startupBudget(ctx context.Context) time.Duration {
	budget := 2 * time.Minute
	if until, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(until)/4)
	}
	return max(budget, 5*time.Second)
}

// The three transports every fixture runs on.
var transports = []string{"memory", "stdio", "http"}

func init() {
	if role := os.Getenv(childEnv); role != "" {
		os.Exit(runChild(role))
	}
}

// fixture builds a consumer's server; stop releases what it holds. legacy is
// the built legacy peer, which only the magictools proxy spawns.
func fixture(ctx context.Context, role, legacy string, startup time.Duration) (*mcp.Server, func(), error) {
	switch role {
	case "duckduckgo":
		server, err := newDuckServer()
		return server, func() {}, err
	case "recall":
		recall, err := newRecallFixture()
		if err != nil {
			return nil, nil, err
		}
		return recall.admin, func() {}, nil
	case "native":
		server, err := newNativeDownstream()
		return server, func() {}, err
	case "slow":
		// Like magictools, it works for seconds before it reads stdin.
		time.Sleep(slowStartup)
		server, err := newDuckServer()
		return server, func() {}, err
	case "magictools":
		proxy, err := newMagicProxy(ctx, legacy, startup)
		if err != nil {
			return nil, nil, err
		}
		return proxy.server, proxy.close, nil
	}
	return nil, nil, fmt.Errorf("unknown fixture %q", role)
}

func runChild(role string) int {
	startup, _ := time.ParseDuration(os.Getenv(startupEnv)) // unset: the library default
	server, stop, err := fixture(context.Background(), role, os.Getenv(legacyEnv), startup)
	if err != nil {
		fmt.Fprintf(os.Stderr, "CHILD %s build: %v\n", role, err)
		return 2
	}
	defer stop()
	if err := server.Run(context.Background(), transport.Stdio()); err != nil {
		fmt.Fprintf(os.Stderr, "CHILD %s run ended: %v\n", role, err)
	}
	return 0
}

// deadline is the hang guard for one test, derived from its own deadline.
func deadline(t *testing.T) context.Context {
	t.Helper()
	limit := 10 * time.Minute
	if until, ok := t.Deadline(); ok {
		limit = time.Until(until) - 5*time.Second
		if limit <= 0 {
			limit = time.Until(until)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	t.Cleanup(cancel)
	return ctx
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(body []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(body)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// childCommand re-executes the test binary as the named fixture.
func childCommand(role string, extra ...string) (*exec.Cmd, *syncBuffer, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(executable)
	cmd.Env = append(append(os.Environ(), childEnv+"="+role), extra...)
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	return cmd, stderr, nil
}

func newClient(t *testing.T, options *mcp.ClientOptions) *mcp.Client {
	t.Helper()
	configured := mcp.ClientOptions{}
	if options != nil {
		configured = *options
	}
	if configured.Implementation == nil {
		configured.Implementation = &p.Implementation{Name: "consumer-acceptance", Version: "1"}
	}
	client, err := mcp.NewClient(&configured)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// open serves the named fixture on one transport and returns a connected
// library client session. memory and http build the fixture in this process;
// stdio spawns it as a child over transport.Command.
func open(t *testing.T, kind, role string, options *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	ctx := deadline(t)
	client := newClient(t, options)
	startup := startupBudget(ctx)
	if kind == "stdio" {
		extra := []string{startupEnv + "=" + startup.String()}
		if role == "magictools" {
			extra = append(extra, legacyEnv+"="+legacyPeerBinary(t))
		}
		cmd, stderr, err := childCommand(role, extra...)
		if err != nil {
			t.Fatal(err)
		}
		handle, err := transport.Command(cmd, nil)
		if err != nil {
			t.Fatalf("FAIL transport.Command: %v", err)
		}
		session, err := client.ConnectWithOptions(ctx, handle, &mcp.ConnectOptions{DiscoverTimeout: startup})
		if err != nil {
			t.Fatalf("FAIL connect to %s child: %v; stderr:\n%s", role, err, stderr)
		}
		t.Cleanup(func() {
			_ = session.Close()
			if t.Failed() {
				t.Logf("%s child stderr:\n%s", role, stderr)
			}
		})
		return session
	}
	legacy := ""
	if role == "magictools" {
		legacy = legacyPeerBinary(t)
	}
	server, stop, err := fixture(ctx, role, legacy, startup)
	if err != nil {
		t.Fatalf("FAIL build %s: %v", role, err)
	}
	t.Cleanup(stop)
	return attach(t, kind, server, client)
}

// attach connects client to an in-process server over memory or http.
func attach(t *testing.T, kind string, server *mcp.Server, client *mcp.Client) *mcp.ClientSession {
	t.Helper()
	ctx := deadline(t)
	switch kind {
	case "memory":
		serverEnd, clientEnd := mcp.InMemoryTransport()
		type served struct {
			session *mcp.ServerSession
			err     error
		}
		ready := make(chan served, 1)
		go func() {
			session, err := server.Connect(ctx, serverEnd)
			ready <- served{session, err}
		}()
		session, err := client.Connect(ctx, clientEnd)
		if err != nil {
			t.Fatalf("FAIL in-memory connect: %v", err)
		}
		accepted := <-ready
		if accepted.err != nil {
			t.Fatalf("FAIL in-memory server connect: %v", accepted.err)
		}
		t.Cleanup(func() {
			_ = session.Close()
			_ = accepted.session.Close()
		})
		return session
	case "http":
		handler, err := server.HTTPHandler(nil)
		if err != nil {
			t.Fatal(err)
		}
		listener := httptest.NewServer(handler)
		t.Cleanup(listener.Close)
		return dial(t, client, listener.URL)
	}
	t.Fatalf("unknown transport %q", kind)
	return nil
}

// dial connects client to a Streamable HTTP endpoint.
func dial(t *testing.T, client *mcp.Client, endpoint string) *mcp.ClientSession {
	t.Helper()
	handle, err := transport.HTTPClient(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(deadline(t), handle)
	if err != nil {
		t.Fatalf("FAIL HTTP connect %s: %v", endpoint, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// The legacy peer is go-sdk v1.6.1, stored as .txt sources and compiled once
// per test process into a temporary module, as internal/contracttest does.
var legacyPeer struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if legacyPeer.dir != "" {
		_ = os.RemoveAll(legacyPeer.dir)
	}
	os.Exit(code)
}

func legacyPeerBinary(t *testing.T) string {
	t.Helper()
	legacyPeer.once.Do(func() {
		directory, err := os.MkdirTemp("", "mcp-consumer-legacypeer-")
		if err != nil {
			legacyPeer.err = err
			return
		}
		legacyPeer.dir = directory
		for source, destination := range map[string]string{"go.mod.txt": "go.mod", "go.sum.txt": "go.sum", "main.go.txt": "main.go"} {
			body, err := os.ReadFile(filepath.Join("legacypeer", source))
			if err != nil {
				legacyPeer.err = err
				return
			}
			if err := os.WriteFile(filepath.Join(directory, destination), body, 0o600); err != nil {
				legacyPeer.err = err
				return
			}
		}
		name := "legacypeer"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		output := filepath.Join(directory, name)
		command := exec.Command("go", "build", "-o", output, ".")
		command.Dir = directory
		command.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off")
		if combined, err := command.CombinedOutput(); err != nil {
			legacyPeer.err = fmt.Errorf("build legacy peer: %w: %s", err, combined)
			return
		}
		legacyPeer.path = output
	})
	if legacyPeer.err != nil {
		t.Fatalf("FAIL legacy peer fixture: %v", legacyPeer.err)
	}
	return legacyPeer.path
}

// canonical re-encodes JSON with sorted members and every number literal kept
// exactly as written, so two documents compare by value without float64.
func canonical(body []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

// wire encodes a value as the library would put it on the wire.
func wire(t *testing.T, value any) []byte {
	t.Helper()
	body, err := codec.Marshal(value, codec.DefaultBounds())
	if err != nil {
		t.Fatalf("FAIL encode %T: %v", value, err)
	}
	return body
}

func sameJSON(t *testing.T, got, want []byte) bool {
	t.Helper()
	left, err := canonical(got)
	if err != nil {
		t.Errorf("FAIL decode %s: %v", got, err)
		return false
	}
	right, err := canonical(want)
	if err != nil {
		t.Fatalf("FAIL decode fixture %s: %v", want, err)
	}
	return left == right
}

// owned decodes a JSON literal into a protocol type.
func owned[T any](body string) (*T, error) {
	var value T
	if err := codec.Unmarshal([]byte(body), &value, codec.DefaultBounds()); err != nil {
		return nil, fmt.Errorf("decode %T: %w", value, err)
	}
	return &value, nil
}

func isError(result *p.CallToolResult) bool {
	failed, _ := result.IsError.Get()
	return failed
}

// texts joins a result's text blocks.
func texts(result *p.CallToolResult) string {
	var parts []string
	for _, block := range result.Content {
		if text, err := block.AsTextContent(); err == nil && text.Type == "text" {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// contentTypes lists the type of each content block, read from the wire.
func contentTypes(t *testing.T, result *p.CallToolResult) []string {
	t.Helper()
	var types []string
	for _, block := range result.Content {
		var shape struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(wire(t, block), &shape); err != nil {
			t.Errorf("FAIL content block: %v", err)
		}
		types = append(types, shape.Type)
	}
	return types
}

func structured(t *testing.T, result *p.CallToolResult) []byte {
	t.Helper()
	raw, ok := result.StructuredContent.Get()
	if !ok {
		t.Errorf("FAIL structuredContent absent: %s", wire(t, result))
		return nil
	}
	return raw
}

// call invokes a tool and fails the test on a transport or protocol error.
func call(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any) *p.CallToolResult {
	t.Helper()
	result, err := session.CallTool(ctx, name, arguments)
	if err != nil {
		t.Fatalf("FAIL call %s %v: %v", name, arguments, err)
	}
	return result
}

// tools lists a session's tools by name.
func tools(t *testing.T, ctx context.Context, session *mcp.ClientSession) map[string]p.Tool {
	t.Helper()
	result, err := session.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL list tools: %v", err)
	}
	listed := map[string]p.Tool{}
	for _, tool := range result.Tools {
		listed[tool.Name] = tool
	}
	return listed
}

// diagnostics records Diagnostic events.
type diagnostics struct {
	mu     sync.Mutex
	events []mcp.Diagnostic
}

func (d *diagnostics) record(_ context.Context, event mcp.Diagnostic) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
}

// flagged lists the tools a foreign-schema diagnostic named.
func (d *diagnostics) flagged() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var names []string
	for _, event := range d.events {
		if event.Event == mcp.DiagnosticForeignSchema {
			names = append(names, event.Tool)
		}
	}
	return names
}
