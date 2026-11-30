package transporthandle

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	modernListTools = `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	modernToolsList = `{"jsonrpc":"2.0","id":2,"result":{"resultType":"complete","tools":[]}}`
)

// sessionGuard is a hang guard only: it ends shortly before the test binary's
// own deadline, or after ten minutes when no deadline is set.
func sessionGuard(t *testing.T) time.Duration {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline) - 10*time.Second; remaining > 0 {
			return remaining
		}
		return time.Until(deadline)
	}
	return 10 * time.Minute
}

func modernPost(t *testing.T) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://example.invalid/mcp", strings.NewReader(modernListTools))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "tools/list")
	return request
}

// FA36: on a modern connection the client ignores Mcp-Session-Id. The header
// never reaches the SDK (so it is never stored) and is not a legacy signal.
func TestClientModernIgnoresSessionHeader(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status, want int
		body         string
	}{
		{"ok", http.StatusOK, http.StatusOK, modernToolsList},
		{"rejected", http.StatusBadRequest, http.StatusBadRequest, `{"jsonrpc":"2.0","id":2,"error":{"code":-32602,"message":"Invalid params"}}`},
		// A 5xx JSON-RPC answer to this request is delivered as the peer's
		// ordinary JSON response, as before.
		{"server-error", http.StatusInternalServerError, http.StatusOK, `{"jsonrpc":"2.0","id":2,"error":{"code":-32603,"message":"Internal error"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": []string{"application/json"}, "Mcp-Session-Id": []string{"stray"}},
					Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			checked := &checkedRoundTripper{next: next, limits: defaults(t), failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
			response, err := checked.RoundTrip(modernPost(t))
			if err != nil {
				t.Fatalf("FAIL modern response with Mcp-Session-Id rejected: %v", err)
			}
			defer func() { _ = response.Body.Close() }()
			if got := response.Header.Get("Mcp-Session-Id"); got != "" {
				t.Errorf("FAIL Mcp-Session-Id reached the SDK on a modern connection: %q", got)
			}
			if response.StatusCode != tc.want {
				t.Errorf("FAIL status changed: %d, want %d", response.StatusCode, tc.want)
			}
			if err := checked.failure.Err(); err != nil {
				t.Errorf("FAIL modern connection failed by Mcp-Session-Id: %v", err)
			}
			if checked.era.Legacy() {
				t.Error("FAIL Mcp-Session-Id selected the legacy era")
			}
		})
	}
}

// FA36: a DELETE on a connection that is not a legacy session is a local
// no-op: an empty 2xx, nothing forwarded, the connection not failed.
func TestClientModernDeleteIsLocalNoOp(t *testing.T) {
	for _, modern := range []bool{false, true} {
		var forwarded atomic.Int32
		next := roundTripFunc(func(*http.Request) (*http.Response, error) {
			forwarded.Add(1)
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
		})
		checked := &checkedRoundTripper{next: next, limits: defaults(t), failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
		if modern {
			if _, err := defaults(t).check([]byte(modernListTools), checked.era, true); err != nil {
				t.Fatal(err)
			}
		}
		request, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "https://example.invalid/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Mcp-Session-Id", "stray")
		response, err := checked.RoundTrip(request)
		if err != nil {
			t.Errorf("FAIL modern=%v DELETE failed: %v", modern, err)
			continue
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 || len(body) != 0 {
			t.Errorf("FAIL modern=%v DELETE answered %d %q, want an empty 2xx", modern, response.StatusCode, body)
		}
		if forwarded.Load() != 0 {
			t.Errorf("FAIL modern=%v DELETE was forwarded", modern)
		}
		if err := checked.failure.Err(); err != nil {
			t.Errorf("FAIL modern=%v DELETE failed the connection: %v", modern, err)
		}
	}
}

type lockedCloser struct{ mu *sync.Mutex }

func (c lockedCloser) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return nil
}

// FA36: the SDK sends DELETE from inside its connection Close. A DELETE that
// recorded a connection failure would close the connection again from within
// that Close and deadlock; on a modern connection it never does.
func TestClientModernDeleteNoReentrantClose(t *testing.T) {
	next := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	checked := &checkedRoundTripper{next: next, limits: defaults(t), failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
	if _, err := defaults(t).check([]byte(modernListTools), checked.era, true); err != nil {
		t.Fatal(err)
	}
	var closing sync.Mutex
	checked.failure.Attach(lockedCloser{mu: &closing})
	done := make(chan error, 1)
	go func() {
		// The SDK's Close holds its own state while it sends DELETE.
		closing.Lock()
		defer closing.Unlock()
		request, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "https://example.invalid/mcp", nil)
		if err != nil {
			done <- err
			return
		}
		response, err := checked.RoundTrip(request)
		if err == nil {
			_ = response.Body.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("FAIL DELETE inside Close returned %v", err)
		}
	case <-time.After(sessionGuard(t)):
		t.Fatal("FAIL DELETE inside Close re-entered the closing connection and hung")
	}
}
