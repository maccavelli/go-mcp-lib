package contracttest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// twoServerHost is recall's shape: a read-only server on /mcp and an admin
// server on /mcp/internal, each its own Server and HTTPHandler, in one process.
type twoServerHost struct {
	public, admin *mcp.Server
	url           string
}

const twoServerPublicFrame = 2048

func newTwoServerHost(t *testing.T) *twoServerHost {
	t.Helper()
	host := &twoServerHost{}
	host.public = newConsumerServer(t, "recall-public", "search")
	host.admin = newConsumerServer(t, "recall-admin", "reload")
	frame := twoServerPublicFrame
	public, err := host.public.HTTPHandler(&mcp.HTTPServerOptions{
		Limits:               transport.Limits{FrameBytes: &frame},
		LegacySessionTimeout: 200 * time.Millisecond,
		Middleware: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("X-Deny") != "" {
					http.Error(writer, "denied", http.StatusForbidden)
					return
				}
				next.ServeHTTP(writer, request)
			})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := host.admin.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", public)
	mux.Handle("/mcp/internal", admin)
	listener := httptest.NewServer(mux)
	t.Cleanup(listener.Close)
	host.url = listener.URL
	return host
}

func newConsumerServer(t *testing.T, name, tool string) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: implementation(name)})
	if err != nil {
		t.Fatal(err)
	}
	addConsumerTool(t, server, tool)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "fail", Description: "always fails"},
		func(context.Context, *mcp.ToolRequest, commandEmpty) (*p.CallToolResult, commandEmpty, error) {
			return nil, commandEmpty{}, errors.New("deliberate failure")
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

func addConsumerTool(t *testing.T, server *mcp.Server, name string) {
	t.Helper()
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name, Description: name},
		func(_ context.Context, _ *mcp.ToolRequest, input echoInput) (*p.CallToolResult, echoOutput, error) {
			return nil, echoOutput{Echo: name + ":" + input.Msg}, nil
		}); err != nil {
		t.Fatal(err)
	}
}

// toolNames lists one endpoint's tools through a modern library client.
func toolNames(t *testing.T, ctx context.Context, endpoint string) []string {
	t.Helper()
	session, err := newClient(t, nil).Connect(ctx, httpHandle(t, endpoint, http.DefaultClient))
	if err != nil {
		t.Fatalf("FAIL connect %s: %v", endpoint, err)
	}
	defer func() { _ = session.Close() }()
	result, err := session.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL list %s: %v", endpoint, err)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// rawPost sends one legacy (2025-11-25) request and returns status, session
// and body.
func rawPost(t *testing.T, ctx context.Context, endpoint, session, body string, header http.Header) (int, string, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for key, values := range header {
		request.Header[key] = values
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
		request.Header.Set("MCP-Protocol-Version", legacyRevision)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	reply, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header.Get("Mcp-Session-Id"), string(reply)
}

func legacyInitialize(pad string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":%q,"capabilities":{"experimental":{"pad":{"text":%q}}},"clientInfo":{"name":"legacy","version":"1"}}}`, legacyRevision, pad)
}

// openLegacy opens a legacy session on endpoint and returns its ID.
func openLegacy(t *testing.T, ctx context.Context, endpoint string) string {
	t.Helper()
	status, session, body := rawPost(t, ctx, endpoint, "", legacyInitialize(""), nil)
	if status != http.StatusOK || session == "" {
		t.Fatalf("FAIL legacy initialize on %s: %d %q %s", endpoint, status, session, body)
	}
	if status, _, body := rawPost(t, ctx, endpoint, session, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil); status != http.StatusAccepted {
		t.Fatalf("FAIL legacy initialized on %s: %d %s", endpoint, status, body)
	}
	return session
}

func legacyList(t *testing.T, ctx context.Context, endpoint, session string) (int, string) {
	t.Helper()
	status, _, body := rawPost(t, ctx, endpoint, session, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, nil)
	return status, body
}

func sameNames(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, name := range got {
		seen[name] = true
	}
	for _, name := range want {
		if !seen[name] {
			return false
		}
	}
	return true
}

// FA11: two independent Servers serve two HTTP handlers in one process.
// Registrations, sessions, limits and failures on one never reach the other.
func TestConsumerTwoHTTPServers(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	host := newTwoServerHost(t)
	public, admin := host.url+"/mcp", host.url+"/mcp/internal"

	t.Run("registrations", func(t *testing.T) {
		if names := toolNames(t, ctx, public); !sameNames(names, "search", "fail") {
			t.Errorf("FAIL public tools %v", names)
		}
		if names := toolNames(t, ctx, admin); !sameNames(names, "reload", "fail") {
			t.Errorf("FAIL admin tools %v", names)
		}
		addConsumerTool(t, host.admin, "purge")
		if names := toolNames(t, ctx, admin); !sameNames(names, "reload", "fail", "purge") {
			t.Errorf("FAIL admin runtime registration missing: %v", names)
		}
		if names := toolNames(t, ctx, public); !sameNames(names, "search", "fail") {
			t.Errorf("FAIL admin registration leaked to public: %v", names)
		}
	})

	t.Run("sessions", func(t *testing.T) {
		publicSession, adminSession := openLegacy(t, ctx, public), openLegacy(t, ctx, admin)
		if publicSession == adminSession {
			t.Fatalf("FAIL both servers issued session %q", publicSession)
		}
		if status, body := legacyList(t, ctx, admin, publicSession); status != http.StatusNotFound {
			t.Errorf("FAIL public session accepted by admin: %d %s", status, body)
		}
		if status, body := legacyList(t, ctx, public, adminSession); status != http.StatusNotFound {
			t.Errorf("FAIL admin session accepted by public: %d %s", status, body)
		}
		if status, body := legacyList(t, ctx, admin, adminSession); status != http.StatusOK || !strings.Contains(body, `"reload"`) || strings.Contains(body, `"search"`) {
			t.Errorf("FAIL admin legacy session tools: %d %s", status, body)
		}
		// Public sessions expire after 200ms idle; admin keeps the default.
		time.Sleep(time.Second)
		if status, body := legacyList(t, ctx, public, publicSession); status != http.StatusNotFound {
			t.Errorf("FAIL public session outlived its idle timeout: %d %s", status, body)
		}
		if status, body := legacyList(t, ctx, admin, adminSession); status != http.StatusOK {
			t.Errorf("FAIL public expiry ended the admin session: %d %s", status, body)
		}
		deleted := openLegacy(t, ctx, public)
		request, err := http.NewRequestWithContext(ctx, http.MethodDelete, public, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Mcp-Session-Id", deleted)
		request.Header.Set("MCP-Protocol-Version", legacyRevision)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if status, body := legacyList(t, ctx, admin, adminSession); status != http.StatusOK {
			t.Errorf("FAIL public DELETE ended the admin session: %d %s", status, body)
		}
	})

	t.Run("limits", func(t *testing.T) {
		oversize := legacyInitialize(strings.Repeat("x", 2*twoServerPublicFrame))
		if status, _, body := rawPost(t, ctx, public, "", oversize, nil); status != http.StatusRequestEntityTooLarge {
			t.Errorf("FAIL public frame limit not applied: %d %s", status, body)
		}
		if status, session, body := rawPost(t, ctx, admin, "", oversize, nil); status != http.StatusOK || session == "" {
			t.Errorf("FAIL public frame limit applied to admin: %d %s", status, body)
		}
	})

	t.Run("failures", func(t *testing.T) {
		adminSession := openLegacy(t, ctx, admin)
		denied := http.Header{"X-Deny": []string{"1"}}
		for _, attempt := range []struct {
			body   string
			header http.Header
		}{
			{`{"jsonrpc":"2.0","id":1,"method":`, nil},
			{`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, http.Header{"Mcp-Protocol-Version": []string{"2026-07-28"}}},
			{legacyInitialize(""), denied},
		} {
			if status, _, body := rawPost(t, ctx, public, "", attempt.body, attempt.header); status < 400 {
				t.Errorf("FAIL public accepted a failing request: %d %s", status, body)
			}
		}
		session, err := newClient(t, nil).Connect(ctx, httpHandle(t, public, http.DefaultClient))
		if err != nil {
			t.Fatalf("FAIL connect public: %v", err)
		}
		result, err := session.CallTool(ctx, "fail", nil)
		_ = session.Close()
		if err == nil {
			if failed, _ := result.IsError.Get(); !failed {
				t.Errorf("FAIL public failing tool succeeded: %+v", result)
			}
		}
		if status, body := legacyList(t, ctx, admin, adminSession); status != http.StatusOK || !strings.Contains(body, `"reload"`) {
			t.Errorf("FAIL public failures reached the admin session: %d %s", status, body)
		}
		if names := toolNames(t, ctx, admin); !sameNames(names, "reload", "fail", "purge") {
			t.Errorf("FAIL public failures changed admin registrations: %v", names)
		}
		if status, _, body := rawPost(t, ctx, admin, "", legacyInitialize(""), denied); status != http.StatusOK {
			t.Errorf("FAIL public middleware applied to admin: %d %s", status, body)
		}
	})
}
