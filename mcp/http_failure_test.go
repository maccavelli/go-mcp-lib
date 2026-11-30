package mcp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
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
