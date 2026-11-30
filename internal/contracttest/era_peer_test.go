package contracttest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// The legacy peer is go-sdk v1.6.1. Its sources are stored as .txt fixtures so
// the repository keeps exactly two Go modules; every test process compiles
// them into a fresh temporary module, so a broken fixture fails the first
// era test that needs it.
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
		directory, err := os.MkdirTemp("", "mcp-legacypeer-")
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

// frameLog records newline-delimited frames per direction.
type frameLog struct {
	mu     sync.Mutex
	frames []loggedFrame
}

type loggedFrame struct {
	outbound bool
	body     []byte
}

type wireFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Meta            map[string]json.RawMessage `json:"_meta"`
	} `json:"params"`
	Result map[string]json.RawMessage `json:"result"`
	Error  *struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	} `json:"error"`
}

func (l *frameLog) add(outbound bool, body []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.frames = append(l.frames, loggedFrame{outbound: outbound, body: bytes.Clone(body)})
}

func (l *frameLog) decoded(outbound bool) []wireFrame {
	l.mu.Lock()
	defer l.mu.Unlock()
	var result []wireFrame
	for _, frame := range l.frames {
		if frame.outbound != outbound {
			continue
		}
		var value wireFrame
		if json.Unmarshal(frame.body, &value) == nil {
			result = append(result, value)
		}
	}
	return result
}

// methods lists the request and notification methods in one direction.
func (l *frameLog) methods(outbound bool) []string {
	var result []string
	for _, frame := range l.decoded(outbound) {
		if frame.Method != "" {
			result = append(result, frame.Method)
		}
	}
	return result
}

func (l *frameLog) count(outbound bool, method string) int {
	n := 0
	for _, name := range l.methods(outbound) {
		if name == method {
			n++
		}
	}
	return n
}

type lineTap struct {
	log      *frameLog
	outbound bool
	pending  []byte
	mu       sync.Mutex
}

func (t *lineTap) observe(body []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = append(t.pending, body...)
	for {
		end := bytes.IndexByte(t.pending, '\n')
		if end < 0 {
			return
		}
		t.log.add(t.outbound, bytes.TrimSuffix(t.pending[:end], []byte{'\r'}))
		t.pending = t.pending[end+1:]
	}
}

type tappedReader struct {
	io.ReadCloser
	tap *lineTap
}

func (r tappedReader) Read(body []byte) (int, error) {
	n, err := r.ReadCloser.Read(body)
	r.tap.observe(body[:n])
	return n, err
}

type tappedWriter struct {
	io.WriteCloser
	tap *lineTap
}

func (w tappedWriter) Write(body []byte) (int, error) {
	w.tap.observe(body)
	return w.WriteCloser.Write(body)
}

// tappedIO builds a library IO transport whose frames are recorded: outbound
// is what the library writes, inbound what it reads.
func tappedIO(t *testing.T, reader io.ReadCloser, writer io.WriteCloser) (transport.Handle, *frameLog) {
	t.Helper()
	log := &frameLog{}
	handle, err := transport.IO(tappedReader{reader, &lineTap{log: log}}, tappedWriter{writer, &lineTap{log: log, outbound: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return handle, log
}

type childProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr *syncBuffer
	done   chan error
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

// startPeer spawns the legacy peer with piped stdio; cleanup closes stdin and
// reaps it within a bounded grace period.
func startPeer(t *testing.T, args ...string) *childProcess {
	t.Helper()
	command := exec.Command(legacyPeerBinary(t), args...)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child := &childProcess{cmd: command, stdin: stdin, stdout: stdout, stderr: &syncBuffer{}, done: make(chan error, 1)}
	command.Stderr = child.stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { child.done <- command.Wait() }()
	t.Cleanup(func() {
		_ = stdin.Close()
		var exit error
		select {
		case exit = <-child.done:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			exit = <-child.done
		}
		if t.Failed() {
			t.Logf("legacy peer %v exit %v stderr:\n%s", args, exit, child.stderr.String())
		}
	})
	return child
}

// wait reaps a peer that is expected to exit on its own.
func (c *childProcess) wait(t *testing.T, limit time.Duration) error {
	t.Helper()
	select {
	case err := <-c.done:
		c.done <- err
		return err
	case <-time.After(limit):
		t.Fatalf("FAIL legacy peer did not exit within %s; stderr:\n%s", limit, c.stderr.String())
		return nil
	}
}

// startPeerHTTP starts the legacy Streamable HTTP server and returns its URL.
func startPeerHTTP(t *testing.T) string {
	t.Helper()
	child := startPeer(t, "-mode", "server-http")
	line, err := bufio.NewReader(child.stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "LISTEN ") {
		t.Fatalf("FAIL legacy HTTP peer start: %q %v; stderr:\n%s", line, err, child.stderr.String())
	}
	return strings.TrimSpace(strings.TrimPrefix(line, "LISTEN "))
}

func implementation(name string) *p.Implementation {
	return &p.Implementation{Name: name, Version: "1"}
}

func newClient(t *testing.T, options *mcp.ClientOptions) *mcp.Client {
	t.Helper()
	if options == nil {
		options = &mcp.ClientOptions{}
	}
	if options.Implementation == nil {
		options.Implementation = implementation("era-client")
	}
	client, err := mcp.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

type echoInput struct {
	Msg string `json:"msg"`
}

type echoOutput struct {
	Echo string `json:"echo"`
}

// newEraServer is a library server with an echo tool.
func newEraServer(t *testing.T, options *mcp.ServerOptions) *mcp.Server {
	t.Helper()
	if options == nil {
		options = &mcp.ServerOptions{}
	}
	if options.Implementation == nil {
		options.Implementation = implementation("era-server")
	}
	server, err := mcp.NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo", Description: "echo msg"},
		func(_ context.Context, request *mcp.ToolRequest, input echoInput) (*p.CallToolResult, echoOutput, error) {
			return nil, echoOutput{Echo: input.Msg}, nil
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

func callEcho(t *testing.T, ctx context.Context, session *mcp.ClientSession, message string) {
	t.Helper()
	result, err := session.CallTool(ctx, "echo", map[string]any{"msg": message})
	if err != nil {
		t.Errorf("FAIL echo call: %v", err)
		return
	}
	body, err := json.Marshal(result)
	if err != nil || !bytes.Contains(body, []byte(message)) {
		t.Errorf("FAIL echo result %s: %v", body, err)
	}
}

func hasTool(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string) bool {
	t.Helper()
	result, err := session.ListTools(ctx)
	if err != nil {
		t.Errorf("FAIL list tools: %v", err)
		return false
	}
	for _, tool := range result.Tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// httpRecord is one request seen by a recording HTTP client or handler.
type httpRecord struct {
	method    string
	rpc       string
	status    int
	version   string
	sessionID string
	header    http.Header
	body      []byte
	err       error
}

type httpLog struct {
	mu      sync.Mutex
	records []httpRecord
}

func (l *httpLog) add(record httpRecord) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, record)
}

func (l *httpLog) snapshot() []httpRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]httpRecord(nil), l.records...)
}

func (l *httpLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = nil
}

func (l *httpLog) rpcs() []string {
	var result []string
	for _, record := range l.snapshot() {
		name := record.rpc
		if name == "" {
			name = record.method
		}
		result = append(result, name)
	}
	return result
}

func rpcMethod(body []byte) string {
	var frame wireFrame
	if json.Unmarshal(body, &frame) != nil {
		return ""
	}
	return frame.Method
}

// recordingTransport is the application's HTTP client transport; it sees the
// library client's requests after the guarded transport has checked them.
type recordingTransport struct {
	next http.RoundTripper
	log  *httpLog
}

func (r recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(request.Body)
		_ = request.Body.Close()
		if err != nil {
			return nil, err
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	record := httpRecord{method: request.Method, rpc: rpcMethod(body), version: request.Header.Get("MCP-Protocol-Version"),
		sessionID: request.Header.Get("Mcp-Session-Id"), header: request.Header.Clone(), body: body}
	response, err := r.next.RoundTrip(request)
	record.err = err
	if response != nil {
		record.status = response.StatusCode
	}
	r.log.add(record)
	return response, err
}

func recordingClient(log *httpLog) *http.Client {
	return &http.Client{Transport: recordingTransport{next: http.DefaultTransport, log: log}}
}

// recordingHandler records status codes the library server answers with.
func recordingHandler(next http.Handler, log *httpLog) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body []byte
		if request.Body != nil {
			body, _ = io.ReadAll(request.Body)
			request.Body = io.NopCloser(bytes.NewReader(body))
		}
		recorder := &statusWriter{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(recorder, request)
		log.add(httpRecord{method: request.Method, rpc: rpcMethod(body), status: recorder.status,
			version: request.Header.Get("MCP-Protocol-Version"), sessionID: request.Header.Get("Mcp-Session-Id"),
			header: request.Header.Clone(), body: body})
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wrote {
		w.status, w.wrote = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(body)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// switchHandler swaps the handler behind one origin (a server restart or an
// upgraded deployment at the same address).
type switchHandler struct {
	mu   sync.Mutex
	next http.Handler
}

func (s *switchHandler) set(next http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = next
}

func (s *switchHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mu.Lock()
	next := s.next
	s.mu.Unlock()
	next.ServeHTTP(writer, request)
}

func libraryHTTPHandler(t *testing.T, server *mcp.Server) http.Handler {
	t.Helper()
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func httpHandle(t *testing.T, endpoint string, client *http.Client) transport.Handle {
	t.Helper()
	handle, err := transport.HTTPClient(endpoint, &transport.HTTPClientOptions{Client: client})
	if err != nil {
		t.Fatal(err)
	}
	return handle
}

func isTyped(err error) bool {
	var typed *mcp.TypedError
	return errors.As(err, &typed)
}
