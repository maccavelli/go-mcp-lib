package mcp_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func transportServer(t *testing.T) *mcp.Server {
	t.Helper()
	return transportServerWith(t, nil)
}

func transportServerWith(t *testing.T, versions []string) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "wire-fixture", Version: "1"}, ResourceSubscriptions: true,
		DeclareTools: true, DeclareResources: true, ProtocolVersions: versions})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func wireClient(t *testing.T, ctx context.Context, endpoint string, client *http.Client) *mcp.ClientSession {
	t.Helper()
	instance, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "wire-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(endpoint, &transport.HTTPClientOptions{Client: client})
	if err != nil {
		t.Fatal(err)
	}
	session, err := instance.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestD06TransportQualification(t *testing.T) {
	for _, jsonResponse := range []bool{false, true} {
		t.Run(map[bool]string{false: "SSE", true: "JSON"}[jsonResponse], func(t *testing.T) {
			server := transportServer(t)
			handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{JSONResponse: jsonResponse})
			if err != nil {
				t.Fatal(err)
			}
			listener := httptest.NewServer(handler)
			defer listener.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			session := wireClient(t, ctx, listener.URL, nil)
			if _, err := session.ListTools(ctx); err != nil {
				t.Errorf("FAIL modern HTTP tools: %v", err)
			}
			if err := session.Probe(ctx); err != nil {
				t.Errorf("FAIL modern HTTP probe: %v", err)
			}
			if err := session.Err(); err != nil {
				t.Errorf("FAIL healthy connection reports failure: %v", err)
			}
		})
	}
	server := transportServer(t)
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewTLSServer(handler)
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	session := wireClient(t, ctx, listener.URL, listener.Client())
	if _, err := session.ListResources(ctx); err != nil {
		t.Error(err)
	}
	client, _ := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "untrusted", Version: "1"}})
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Connect(ctx, handle); err == nil || !errors.Is(err, mcp.ErrTransport) {
		t.Errorf("FAIL untrusted TLS accepted: %v", err)
	}
}

// EI07 re-expresses 0002 G12: a server narrowed to the modern revision keeps
// rejecting legacy initialization and legacy session methods before the SDK.
func TestHTTPPredecodeModernOnlyNarrowing(t *testing.T) {
	server := transportServerWith(t, []string{"2026-07-28"})
	var invoked atomic.Int32
	handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{Middleware: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { invoked.Add(1); next.ServeHTTP(w, r) })
	}})
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"duplicate":    `{"jsonrpc":"2.0","id":1,"method":"server/discover","method":"tools/list"}`,
		"legacy":       `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		"missing-meta": `{"jsonrpc":"2.0","id":1,"method":"server/discover"}`,
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "http://example.invalid/mcp", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("MCP-Protocol-Version", "2026-07-28")
			request.Header.Set("Mcp-Method", "server/discover")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != 400 {
				t.Errorf("FAIL rejected request status: %d", response.Code)
			}
		})
	}
	for _, method := range []string{"GET", "DELETE"} {
		request := httptest.NewRequest(method, "http://example.invalid/mcp", nil)
		request.Header.Set("Mcp-Session-Id", "legacy")
		request.Header.Set("Last-Event-ID", "old")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != 405 {
			t.Errorf("FAIL legacy method %s: %d", method, response.Code)
		}
	}
	if invoked.Load() != 0 {
		t.Errorf("FAIL rejected input reached SDK: %d", invoked.Load())
	}
}

func TestTransportFailureIsObservable(t *testing.T) {
	client, _ := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "broken", Version: "1"}})
	reader, writer := io.Pipe()
	handle, err := transport.IO(reader, nopCloseWriter{io.Discard}, nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(writer, "{\"id\":1,\"id\":2}\n"); _ = writer.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := client.Connect(ctx, handle); err == nil || !errors.Is(err, mcp.ErrProtocol) {
		t.Errorf("FAIL canonical first cause lost: %v", err)
	}
}

type nopCloseWriter struct{ io.Writer }

func (nopCloseWriter) Close() error { return nil }
