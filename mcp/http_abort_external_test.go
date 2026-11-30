package mcp_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

type subscriptionOpaqueWriter struct{ http.ResponseWriter }

func (w subscriptionOpaqueWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func subscriptionEvent(reader *bufio.Reader) (map[string]json.RawMessage, error) {
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(line, "data: ") {
			var message map[string]json.RawMessage
			if err := codec.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data: "))), &message, codec.DefaultBounds()); err != nil {
				return nil, err
			}
			return message, nil
		}
	}
}

func TestHTTPAbortBoundarySubscription(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("http2=%t", http2), func(t *testing.T) {
			type readySubscription struct {
				session *mcp.ServerSession
				id      p.RequestID
			}
			ready := make(chan readySubscription, 2)
			server, err := mcp.NewServer(&mcp.ServerOptions{
				Implementation: &p.Implementation{Name: "boundary-fixture", Version: "1"},
				SubscriptionReady: func(_ context.Context, session *mcp.ServerSession, id p.RequestID) {
					ready <- readySubscription{session: session, id: id}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "data", URI: "test://data"},
				func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
					return nil, errors.New("resource read was not requested")
				}); err != nil {
				t.Fatal(err)
			}
			handler, err := server.HTTPHandler(nil)
			if err != nil {
				t.Fatal(err)
			}
			bound, err := transport.HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handler.ServeHTTP(subscriptionOpaqueWriter{w}, r)
			}))
			if err != nil {
				t.Fatal(err)
			}
			listener := httptest.NewUnstartedServer(bound)
			listener.EnableHTTP2 = http2
			listener.StartTLS()
			defer listener.Close()
			client := listener.Client()
			client.Timeout = 3 * time.Second
			if http2 {
				client.Transport.(*http.Transport).MaxConnsPerHost = 1
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			readers := make([]*bufio.Reader, 2)
			states := make([]readySubscription, 2)
			for index := range 2 {
				body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"subscriptions/listen","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}},"notifications":{"resourcesListChanged":true}}}`, index+1)
				request, err := http.NewRequestWithContext(ctx, "POST", listener.URL, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Accept", "application/json, text/event-stream")
				request.Header.Set("MCP-Protocol-Version", p.ProtocolRevision)
				request.Header.Set("Mcp-Method", "subscriptions/listen")
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := response.Body.Close(); err != nil {
						t.Errorf("FAIL HA01.response-close: %v", err)
					}
				}()
				if response.StatusCode != 200 || (response.ProtoMajor == 2) != http2 {
					t.Fatalf("FAIL HA01.real-http-mode: %s %s", response.Status, response.Proto)
				}
				readers[index] = bufio.NewReader(response.Body)
				message, err := subscriptionEvent(readers[index])
				if err != nil || string(message["method"]) != `"notifications/subscriptions/acknowledged"` {
					t.Fatalf("FAIL HA01.real-ack: %s %v", message, err)
				}
				var acknowledgment p.SubscriptionsAcknowledgedNotificationParams
				if err := codec.Unmarshal(message["params"], &acknowledgment, codec.DefaultBounds()); err != nil {
					t.Fatalf("FAIL HA01.ack-schema: %v", err)
				}
				select {
				case states[index] = <-ready:
				case <-ctx.Done():
					t.Fatal("FAIL HA01.readiness-missing")
				}
			}
			for index, state := range states {
				if err := state.session.EndSubscription(ctx, &p.CancelledNotificationParams{RequestID: state.id}); err != nil {
					t.Fatalf("FAIL HA01.real-end: %v", err)
				}
				cancelled, err := subscriptionEvent(readers[index])
				if err != nil || string(cancelled["method"]) != `"notifications/cancelled"` {
					t.Fatalf("FAIL HA01.real-cancellation: %s %v", cancelled, err)
				}
				var params p.CancelledNotificationParams
				if err := codec.Unmarshal(cancelled["params"], &params, codec.DefaultBounds()); err != nil {
					t.Fatalf("FAIL HA01.cancellation-schema: %v", err)
				}
				encoded, err := codec.Marshal(params.RequestID, codec.DefaultBounds())
				if err != nil || string(encoded) != fmt.Sprint(index+1) {
					t.Errorf("FAIL HA01.cancellation-identity: %s %v", encoded, err)
				}
				completed, err := subscriptionEvent(readers[index])
				if err != nil || string(completed["id"]) != fmt.Sprint(index+1) || !strings.Contains(string(completed["result"]), `"complete"`) {
					t.Fatalf("FAIL HA01.sdk-completion: %s %v", completed, err)
				}
				var result p.SubscriptionsListenResult
				if err := codec.Unmarshal(completed["result"], &result, codec.DefaultBounds()); err != nil || result.ResultType != "complete" {
					t.Errorf("FAIL HA01.completion-schema: %v", err)
				}
				if rest, err := io.ReadAll(readers[index]); err != nil || strings.TrimSpace(string(rest)) != "" {
					t.Errorf("FAIL HA01.response-terminal: %q %v", rest, err)
				}
			}
		})
	}
}

func TestHTTPAbortBoundaryMissingCapability(t *testing.T) {
	server := transportServer(t)
	var invoked atomic.Int32
	handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{Middleware: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			invoked.Add(1)
			next.ServeHTTP(w, r)
		})
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, bound := range []bool{false, true} {
		candidate := handler
		if bound {
			candidate, err = transport.HTTPAbortBoundary(candidate)
			if err != nil {
				t.Fatal(err)
			}
		}
		request := httptest.NewRequest("POST", "/", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}},"notifications":{"resourcesListChanged":true}}}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("MCP-Protocol-Version", p.ProtocolRevision)
		request.Header.Set("Mcp-Method", "subscriptions/listen")
		response := httptest.NewRecorder()
		candidate.ServeHTTP(subscriptionOpaqueWriter{response}, request)
		if response.Code != 500 || !strings.Contains(response.Body.String(), "abort configuration rejected") || invoked.Load() != 0 {
			t.Errorf("FAIL HA02.ack-before-configuration-rejection: %d %s invoked=%d", response.Code, response.Body, invoked.Load())
		}
	}
}

type blockedHTTPWriter struct {
	*httptest.ResponseRecorder
	started, released chan struct{}
	start, release    sync.Once
	deadlines         atomic.Int32
}

func (w *blockedHTTPWriter) Write([]byte) (int, error) {
	w.start.Do(func() { close(w.started) })
	<-w.released
	return 0, io.ErrClosedPipe
}

func (w *blockedHTTPWriter) SetWriteDeadline(time.Time) error {
	w.deadlines.Add(1)
	w.release.Do(func() { close(w.released) })
	return nil
}

func TestHTTPAbortBoundaryOrdinaryWrite(t *testing.T) {
	server := transportServer(t)
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := transport.HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(subscriptionOpaqueWriter{w}, r)
	}))
	if err != nil {
		t.Fatal(err)
	}
	writer := &blockedHTTPWriter{ResponseRecorder: httptest.NewRecorder(), started: make(chan struct{}), released: make(chan struct{})}
	defer writer.release.Do(func() { close(writer.released) })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request := httptest.NewRequestWithContext(ctx, "POST", "/", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", p.ProtocolRevision)
	request.Header.Set("Mcp-Method", "tools/list")
	joined := make(chan struct{})
	go func() { boundary.ServeHTTP(writer, request); close(joined) }()
	select {
	case <-writer.started:
	case <-time.After(2 * time.Second):
		t.Error("FAIL HA04.ordinary-sdk-write-not-entered")
	}
	cancel()
	select {
	case <-joined:
	case <-time.After(200 * time.Millisecond):
		t.Error("FAIL HA04.ordinary-sdk-write-not-interrupted")
		// Release the deliberately broken scratch control and join it. This
		// cleanup occurs after the assertion and cannot turn it into success.
		writer.release.Do(func() { close(writer.released) })
		select {
		case <-joined:
		case <-time.After(2 * time.Second):
			t.Error("FAIL HA04.ordinary-sdk-cleanup-not-joined")
		}
	}
	if writer.deadlines.Load() != 1 {
		t.Errorf("FAIL HA04.ordinary-sdk-abort-count: %d", writer.deadlines.Load())
	}
}
