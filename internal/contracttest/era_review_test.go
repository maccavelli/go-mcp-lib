package contracttest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// EI04/EI11: once the probe has retried at a mutual modern revision, no later
// outcome (here the EI08 timeout) selects legacy.
func TestEraRetryThenTimeoutNeverInitializes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, count map[string]int) {
		switch frame.Method {
		case "server/discover":
			if count["server/discover"] == 1 {
				peer.send(t, unsupportedVersion(frame.ID, modernRevision))
			}
		case "initialize":
			peer.send(t, result(frame.ID, scriptedInitialize(legacyRevision)))
		}
	})
	_, err := newClient(t, &mcp.ClientOptions{DiscoverTimeout: 300 * time.Millisecond}).Connect(ctx, handle)
	if err == nil || !isTyped(err) {
		t.Errorf("FAIL a retried modern probe that then timed out must be a typed error: %v", err)
	}
	if log.count(true, "initialize") != 0 {
		t.Errorf("FAIL a server shown to be modern was treated as legacy: %v", log.methods(true))
	}
}

// EI04/EI11: -32020, -32021 and -32022 identify a modern server whatever
// their data, so none selects legacy.
func TestEraModernErrorNeverFallsBack(t *testing.T) {
	for name, reply := range map[string]string{
		"-32021":         `{"code":-32021,"message":"Missing required client capabilities"}`,
		"-32021-data":    `{"code":-32021,"message":"Missing required client capabilities","data":{"required":{"sampling":{}}}}`,
		"-32022-no-data": `{"code":-32022,"message":"Unsupported protocol version"}`,
		"-32020":         `{"code":-32020,"message":"Header mismatch"}`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, _ map[string]int) {
				switch frame.Method {
				case "server/discover":
					peer.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":%s}`, frame.ID, reply))
				case "initialize":
					peer.send(t, result(frame.ID, scriptedInitialize(legacyRevision)))
				}
			})
			_, err := newClient(t, nil).Connect(ctx, handle)
			if err == nil || !isTyped(err) {
				t.Errorf("FAIL modern error %s must end Connect with a typed error: %v", name, err)
			}
			if log.count(true, "initialize") != 0 {
				t.Errorf("FAIL modern error %s fell back to initialize: %v", name, log.methods(true))
			}
		})
	}
}

// probeStatusNoFallback checks that an HTTP status answering the probe is a
// typed failure with no fallback and no era cache entry.
func probeStatusNoFallback(t *testing.T, status int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	front := &switchHandler{next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "refused", status)
	})}
	listener := httptest.NewServer(front)
	defer listener.Close()
	endpoint := listener.URL + "/mcp"
	client := newClient(t, nil)
	log := &httpLog{}
	if session, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log))); err == nil || !isTyped(err) {
		if session != nil {
			_ = session.Close()
		}
		t.Errorf("FAIL %d during probe must be a typed error: %v", status, err)
	}
	if slices.Contains(log.rpcs(), "initialize") {
		t.Errorf("FAIL %d fell back to initialize: %v", status, log.rpcs())
	}
	front.set(proxyTo(t, startPeerHTTP(t)))
	log.reset()
	session, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL connect after %d: %v (%v)", status, err, log.rpcs())
	}
	defer func() { _ = session.Close() }()
	if rpcs := log.rpcs(); len(rpcs) == 0 || rpcs[0] != "server/discover" {
		t.Errorf("FAIL %d wrote an era cache entry: %v", status, rpcs)
	}
}

// EI03 (review amendment): 3xx, 407, 408 and 429 are typed failures, like
// 401, 403 and 5xx; only another 4xx without a modern body selects legacy.
func TestEraProbeHTTPStatusNoFallback(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusProxyAuthRequired, http.StatusRequestTimeout, http.StatusTooManyRequests} {
		t.Run(fmt.Sprint(status), func(t *testing.T) { probeStatusNoFallback(t, status) })
	}
}

type bigInput struct {
	Size int `json:"size"`
}

type bigOutput struct {
	Data string `json:"data"`
}

// EI13/D02 (review amendment): a legacy HTTP result passes the same response
// guard as a modern one; an oversized result is rejected, never delivered.
func TestEraLegacyHTTPResponseGuarded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server := newEraServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "big"},
		func(_ context.Context, _ *mcp.ToolRequest, input bigInput) (*p.CallToolResult, bigOutput, error) {
			return nil, bigOutput{Data: strings.Repeat("z", input.Size)}, nil
		}); err != nil {
		t.Fatal(err)
	}
	limit := 4096
	handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{Limits: transport.Limits{FrameBytes: &limit, EventBytes: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	defer listener.Close()
	raw := &rawLegacy{endpoint: listener.URL}
	raw.open(t, ctx)
	status, reply, err := raw.post(ctx, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"big","arguments":{"size":8192}}}`)
	if err == nil && status == http.StatusOK && strings.Contains(string(reply), strings.Repeat("z", 8192)) {
		t.Errorf("FAIL oversized legacy result delivered unguarded: %d, %d bytes", status, len(reply))
	}
	// A result within the bound still flows on the same session.
	status, reply, err = raw.post(ctx, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"msg":"guarded"}}}`)
	if err != nil || status != http.StatusOK || !strings.Contains(string(reply), "guarded") {
		t.Errorf("FAIL bounded legacy result after a rejection: %d %s %v", status, reply, err)
	}
}

// FA33: a legacy session idle past the configured timeout answers 404.
func TestLegacySessionIdleExpires404(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	handler, err := newEraServer(t, nil).HTTPHandler(&mcp.HTTPServerOptions{LegacySessionTimeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	defer listener.Close()
	raw := &rawLegacy{endpoint: listener.URL}
	raw.open(t, ctx)
	list := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	if status, reply, err := raw.post(ctx, list); err != nil || status != http.StatusOK {
		t.Fatalf("FAIL active legacy session: %d %s %v", status, reply, err)
	}
	time.Sleep(time.Second)
	if status, reply, err := raw.post(ctx, list); err != nil || status != http.StatusNotFound {
		t.Errorf("FAIL idle legacy session not expired with 404: %d %s %v", status, reply, err)
	}
}

// FA34: a legacy session's server-initiated notifications arrive over the
// GET stream (FA23 over HTTP). A stream cut on the way, as Phase 7 pass 3
// saw, is reopened and the session survives (FA37): notifications sent in the
// gap are lost, so the change is repeated on the reopened stream.
func TestClientLegacyHTTPGetStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	listener := httptest.NewServer(proxyTo(t, startPeerHTTP(t)))
	defer listener.Close()
	options, seen := changeOptions()
	log := &httpLog{}
	session, err := newClient(t, options).Connect(ctx, httpHandle(t, listener.URL+"/mcp", recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL legacy HTTP connect: %v", err)
	}
	defer func() { _ = session.Close() }()
	waitOpenGets(t, log, 1)
	mutateAndAwait(t, ctx, session, seen, log)
	get := false
	for _, record := range log.snapshot() {
		if record.method == http.MethodGet {
			get = true
			if record.header.Get("Last-Event-ID") != "" {
				t.Errorf("FAIL legacy GET stream asked for replay: %q", record.header.Get("Last-Event-ID"))
			}
		}
	}
	if !get {
		t.Errorf("FAIL no legacy GET stream was opened: %v", log.rpcs())
	}
	// A count above one means the stream was cut and reopened (FA37).
	t.Logf("legacy GET streams opened %d, GETs sent %d, reopens %d", openGets(log), sentGets(log), max(openGets(log)-1, 0))
	if err := session.Err(); err != nil {
		t.Errorf("FAIL legacy GET stream failed the session: %v", err)
	}
}

// FA15: Probe reports a dead peer on both transports, and the HTTP probe is a
// server/discover POST with its Mcp-Method header.
func TestProbeDeadPeer(t *testing.T) {
	t.Run("stdio", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		clientReader, serverWriter := io.Pipe()
		serverReader, clientWriter := io.Pipe()
		serverHandle, _ := tappedIO(t, serverReader, serverWriter)
		server := newEraServer(t, nil)
		serverSession, err := server.Connect(ctx, serverHandle)
		if err != nil {
			t.Fatal(err)
		}
		clientHandle, _ := tappedIO(t, clientReader, clientWriter)
		session, err := newClient(t, nil).Connect(ctx, clientHandle)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = session.Close() }()
		if err := session.Probe(ctx); err != nil {
			t.Fatalf("FAIL live stdio probe: %v", err)
		}
		_ = serverSession.Shutdown(context.Background())
		_ = serverWriter.Close()
		probeCtx, probeCancel := context.WithTimeout(ctx, 3*time.Second)
		defer probeCancel()
		if err := session.Probe(probeCtx); err == nil {
			t.Error("FAIL probe of a closed stdio peer succeeded")
		}
	})
	t.Run("http", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		listener := httptest.NewServer(libraryHTTPHandler(t, newEraServer(t, nil)))
		log := &httpLog{}
		session, err := newClient(t, nil).Connect(ctx, httpHandle(t, listener.URL, recordingClient(log)))
		if err != nil {
			listener.Close()
			t.Fatal(err)
		}
		defer func() { _ = session.Close() }()
		log.reset()
		if err := session.Probe(ctx); err != nil {
			t.Errorf("FAIL live HTTP probe: %v", err)
		}
		probed := false
		for _, record := range log.snapshot() {
			if record.method == http.MethodPost && record.rpc == "server/discover" && record.header.Get("Mcp-Method") == "server/discover" {
				probed = true
			}
		}
		if !probed {
			t.Errorf("FAIL HTTP probe did not POST server/discover with Mcp-Method: %v", log.snapshot())
		}
		listener.Close()
		probeCtx, probeCancel := context.WithTimeout(ctx, 3*time.Second)
		defer probeCancel()
		if err := session.Probe(probeCtx); err == nil {
			t.Error("FAIL probe of a stopped HTTP server succeeded")
		}
	})
}

// malformedModernErrors are modern JSON-RPC errors whose data has an
// unexpected shape; the code alone identifies a modern server (EI04/EI11).
var malformedModernErrors = map[string]string{
	"-32020-string-data":       `{"code":-32020,"message":"Header mismatch","data":"x"}`,
	"-32021-array-data":        `{"code":-32021,"message":"Missing required client capabilities","data":[1]}`,
	"-32022-supported-string":  `{"code":-32022,"message":"Unsupported protocol version","data":{"supported":"2026-07-28"}}`,
	"-32022-supported-absent":  `{"code":-32022,"message":"Unsupported protocol version","data":{"requested":"2026-07-28"}}`,
	"-32022-supported-numbers": `{"code":-32022,"message":"Unsupported protocol version","data":{"supported":[1,2]}}`,
}

func TestEraModernErrorMalformedDataNeverFallsBack(t *testing.T) {
	for name, reply := range malformedModernErrors {
		t.Run("stdio/"+name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, _ map[string]int) {
				switch frame.Method {
				case "server/discover":
					peer.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":%s}`, frame.ID, reply))
				case "initialize":
					peer.send(t, result(frame.ID, scriptedInitialize(legacyRevision)))
				}
			})
			_, err := newClient(t, nil).Connect(ctx, handle)
			if err == nil || !isTyped(err) {
				t.Errorf("FAIL stdio %s must end Connect with a typed error: %v", name, err)
			}
			if log.count(true, "initialize") != 0 {
				t.Errorf("FAIL stdio %s fell back to initialize: %v", name, log.methods(true))
			}
		})
		t.Run("http/"+name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":1,"error":%s}`, reply)
			}))
			defer listener.Close()
			log := &httpLog{}
			_, err := newClient(t, nil).Connect(ctx, httpHandle(t, listener.URL, recordingClient(log)))
			if err == nil || !isTyped(err) {
				t.Errorf("FAIL http %s must end Connect with a typed error: %v", name, err)
			}
			if slices.Contains(log.rpcs(), "initialize") {
				t.Errorf("FAIL http %s fell back to initialize: %v", name, log.rpcs())
			}
		})
	}
}
