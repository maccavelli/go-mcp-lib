package mcp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// A transport-level HTTP failure of a modern stateless call (a 5xx answer,
// a refused connection) is classified ErrTransport, never as a tool error, so
// callers can tell the two apart. A 5xx leaves the session usable.
func TestHTTPServerErrorClassifiedTransport(t *testing.T) {
	var status atomic.Int32
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &message)
		switch message.Method {
		case "server/discover":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}}`, message.ID)
		case "tools/call":
			if code := int(status.Load()); code != 0 {
				http.Error(writer, http.StatusText(code), code)
				return
			}
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","content":[{"type":"text","text":"ok"}]}}`, message.ID)
		default:
			writer.WriteHeader(http.StatusAccepted)
		}
	}))
	defer listener.Close()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "classify", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := consumerDeadline(t)
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	for _, code := range []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		status.Store(int32(code))
		_, err := session.CallTool(ctx, "remote", nil)
		if !errors.Is(err, mcp.ErrTransport) || errors.Is(err, mcp.ErrToolCall) || !errors.Is(err, transport.ErrInterrupted) {
			t.Errorf("FAIL HTTP %d: want ErrTransport (interrupted), got %v", code, err)
		}
		status.Store(0)
		if result, err := session.CallTool(ctx, "remote", nil); err != nil || resultText(t, result) != "ok" {
			t.Errorf("FAIL session after HTTP %d: %v %v", code, result, err)
		}
	}
	listener.Close()
	if _, err := session.CallTool(ctx, "remote", nil); !errors.Is(err, mcp.ErrTransport) || errors.Is(err, mcp.ErrToolCall) {
		t.Errorf("FAIL refused connection: want ErrTransport, got %v", err)
	}
}

// A 5xx whose body is a JSON-RPC error response for the same request is the
// peer's answer to that call, as go-sdk's checkResponse delivered it: a
// per-call protocol error, and the session stays usable. Any other 5xx body
// (another id, a result, malformed JSON, plain text) is ErrTransport with an
// unknown outcome.
func TestHTTPServerErrorJSONRPCBody(t *testing.T) {
	var reply atomic.Value
	reply.Store("")
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &message)
		writer.Header().Set("Content-Type", "application/json")
		switch message.Method {
		case "server/discover":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}}`, message.ID)
		case "tools/call":
			if format := reply.Load().(string); format != "" {
				writer.WriteHeader(http.StatusServiceUnavailable)
				if strings.Contains(format, "%s") {
					format = fmt.Sprintf(format, message.ID)
				}
				_, _ = io.WriteString(writer, format)
				return
			}
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","content":[{"type":"text","text":"ok"}]}}`, message.ID)
		default:
			writer.WriteHeader(http.StatusAccepted)
		}
	}))
	defer listener.Close()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "classify", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := consumerDeadline(t)
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	survives := func(name string) {
		t.Helper()
		reply.Store("")
		if result, err := session.CallTool(ctx, "remote", nil); err != nil || resultText(t, result) != "ok" {
			t.Errorf("FAIL session after %s: %v %v", name, result, err)
		}
	}
	reply.Store(`{"jsonrpc":"2.0","id":%s,"error":{"code":-32001,"message":"overloaded, retry later"}}`)
	_, err = session.CallTool(ctx, "remote", nil)
	var peer *jsonrpc.Error
	if !errors.As(err, &peer) || peer.Code != -32001 || peer.Message != "overloaded, retry later" {
		t.Errorf("FAIL 503 with a JSON-RPC error body: want the peer's -32001, got %v", err)
	}
	if errors.Is(err, mcp.ErrTransport) || errors.Is(err, transport.ErrInterrupted) {
		t.Errorf("FAIL 503 with a JSON-RPC error body classified as a transport failure: %v", err)
	}
	survives("a 503 JSON-RPC error body")
	for name, body := range map[string]string{
		"other-id":  `{"jsonrpc":"2.0","id":"elsewhere","error":{"code":-32001,"message":"overloaded"}}`,
		"result":    `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","content":[]}}`,
		"malformed": `{"jsonrpc":"2.0","id":%s,"error":`,
		"no-error":  `{"jsonrpc":"2.0","id":%s}`,
		"plain":     `Service Unavailable`,
	} {
		reply.Store(body)
		_, err := session.CallTool(ctx, "remote", nil)
		// The transport's own -32005 marker may be in the chain; the peer's
		// code must not be.
		if !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, transport.ErrInterrupted) || errors.As(err, &peer) && peer.Code == -32001 {
			t.Errorf("FAIL 503 %s: want ErrTransport (interrupted), got %v", name, err)
		}
		survives("a 503 " + name)
	}
}
