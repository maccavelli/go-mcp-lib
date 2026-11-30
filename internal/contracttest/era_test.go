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
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const (
	modernRevision = "2026-07-28"
	legacyRevision = "2025-11-25"
	metaVersion    = "io.modelcontextprotocol/protocolVersion"
)

// serverPair connects a library server to a library client over a recorded
// in-process IO transport.
func serverPair(t *testing.T, ctx context.Context, server *mcp.Server, client *mcp.Client) (*mcp.ClientSession, *frameLog) {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	serverHandle, err := transport.IO(serverReader, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	serverSession, err := server.Connect(ctx, serverHandle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Shutdown(context.Background()) })
	clientHandle, log := tappedIO(t, clientReader, clientWriter)
	session, err := client.Connect(ctx, clientHandle)
	if err != nil {
		t.Fatalf("FAIL modern connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, log
}

func TestEraModernModernStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, log := serverPair(t, ctx, newEraServer(t, nil), newClient(t, nil))
	callEcho(t, ctx, session, "modern-stdio")
	if !hasTool(t, ctx, session, "echo") {
		t.Error("FAIL modern stdio tools/list lacks echo")
	}
	outbound := log.decoded(true)
	if len(outbound) == 0 || outbound[0].Method != "server/discover" {
		t.Errorf("FAIL modern stdio did not open with server/discover: %v", log.methods(true))
	}
	if log.count(true, "initialize") != 0 {
		t.Errorf("FAIL modern stdio sent initialize: %v", log.methods(true))
	}
	for _, frame := range outbound {
		if frame.Method == "" || frame.ID == nil {
			continue
		}
		var version string
		if json.Unmarshal(frame.Params.Meta[metaVersion], &version) != nil || version != modernRevision {
			t.Errorf("FAIL modern stdio request %s lacks per-request _meta revision: %q", frame.Method, version)
		}
	}
	// server/discover is optional for a modern client.
	reader, writer := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	handle, err := transport.IO(serverReader, writer, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := newEraServer(t, nil)
	serverSession, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = serverSession.Shutdown(context.Background()) }()
	request := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}` + "\n"
	go func() { _, _ = io.WriteString(clientWriter, request) }()
	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil || !strings.Contains(line, `"echo"`) || !strings.Contains(line, `"result"`) {
		t.Errorf("FAIL modern request without server/discover: %q %v", line, err)
	}
	_ = clientWriter.Close()
}

func TestEraModernModernHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	listener := httptest.NewServer(libraryHTTPHandler(t, newEraServer(t, nil)))
	defer listener.Close()
	log := &httpLog{}
	session, err := newClient(t, nil).Connect(ctx, httpHandle(t, listener.URL, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL modern HTTP connect: %v", err)
	}
	defer func() { _ = session.Close() }()
	callEcho(t, ctx, session, "modern-http")
	records := log.snapshot()
	if len(records) == 0 || records[0].rpc != "server/discover" {
		t.Errorf("FAIL modern HTTP did not open with server/discover: %v", log.rpcs())
	}
	for _, record := range records {
		if record.rpc == "initialize" || record.version != modernRevision || record.sessionID != "" {
			t.Errorf("FAIL modern HTTP request %s version=%q session=%q", record.rpc, record.version, record.sessionID)
		}
		var frame wireFrame
		if json.Unmarshal(record.body, &frame) == nil && frame.ID != nil {
			var version string
			if json.Unmarshal(frame.Params.Meta[metaVersion], &version) != nil || version != modernRevision {
				t.Errorf("FAIL modern HTTP request %s lacks per-request _meta revision", frame.Method)
			}
		}
	}
	// A modern request without a prior server/discover is served.
	body := `{"jsonrpc":"2.0","id":9,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, listener.URL, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", modernRevision)
	request.Header.Set("Mcp-Method", "tools/list")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	reply, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || !bytes.Contains(reply, []byte(`"echo"`)) {
		t.Errorf("FAIL modern HTTP request without server/discover: %d %s", response.StatusCode, reply)
	}
}

// connectLegacyStdio connects a library client to the go-sdk v1.6.1 server.
func connectLegacyStdio(t *testing.T, ctx context.Context, client *mcp.Client, options *mcp.ConnectOptions, args ...string) (*mcp.ClientSession, *frameLog, error) {
	t.Helper()
	child := startPeer(t, append([]string{"-mode", "server-stdio"}, args...)...)
	handle, log := tappedIO(t, child.stdout, child.stdin)
	var session *mcp.ClientSession
	var err error
	if options != nil {
		session, err = client.ConnectWithOptions(ctx, handle, options)
	} else {
		session, err = client.Connect(ctx, handle)
	}
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}
	return session, log, err
}

func initializeVersion(t *testing.T, log *frameLog) string {
	t.Helper()
	for _, frame := range log.decoded(true) {
		if frame.Method == "initialize" {
			return frame.Params.ProtocolVersion
		}
	}
	return ""
}

func TestEraClientLegacyStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, log, err := connectLegacyStdio(t, ctx, newClient(t, nil), nil)
	if err != nil {
		t.Fatalf("FAIL library client to legacy stdio server: %v", err)
	}
	methods := log.methods(true)
	if len(methods) < 2 || methods[0] != "server/discover" || methods[1] != "initialize" {
		t.Errorf("FAIL probe then fallback order: %v", methods)
	}
	if version := initializeVersion(t, log); version != legacyRevision {
		t.Errorf("FAIL fallback initialize revision %q, want %s", version, legacyRevision)
	}
	if !hasTool(t, ctx, session, "echo") {
		t.Error("FAIL legacy stdio tools/list lacks echo")
	}
	callEcho(t, ctx, session, "legacy-stdio")
	if log.count(true, "server/discover") != 1 {
		t.Errorf("FAIL legacy session re-probed: %v", log.methods(true))
	}
}

// proxyTo forwards to the legacy HTTP peer, streaming SSE unbuffered.
func proxyTo(t *testing.T, endpoint string) http.Handler {
	t.Helper()
	target, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: target.Scheme, Host: target.Host})
	proxy.FlushInterval = -1
	return proxy
}

func TestEraClientLegacyHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	peer := startPeerHTTP(t)
	listener := httptest.NewServer(proxyTo(t, peer))
	defer listener.Close()
	endpoint := listener.URL + "/mcp"
	log := &httpLog{}
	client := newClient(t, nil)
	session, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL library client to legacy HTTP server: %v (requests %v)", err, log.rpcs())
	}
	records := log.snapshot()
	if len(records) < 2 || records[0].rpc != "server/discover" || records[0].status < 400 || records[0].status >= 500 || records[1].rpc != "initialize" {
		t.Errorf("FAIL HTTP probe then fallback: %v", records)
	}
	if !hasTool(t, ctx, session, "echo") {
		t.Error("FAIL legacy HTTP tools/list lacks echo")
	}
	callEcho(t, ctx, session, "legacy-http")
	for _, record := range log.snapshot()[2:] {
		if record.sessionID == "" && record.method == http.MethodPost {
			t.Errorf("FAIL legacy HTTP request %s without Mcp-Session-Id", record.rpc)
		}
	}
	if err := session.Close(); err != nil {
		t.Errorf("FAIL legacy HTTP close: %v", err)
	}
	// The era is cached per origin: the next connect opens with initialize.
	log.reset()
	second, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL cached legacy reconnect: %v", err)
	}
	defer func() { _ = second.Close() }()
	if rpcs := log.rpcs(); len(rpcs) == 0 || rpcs[0] != "initialize" {
		t.Errorf("FAIL legacy era not cached per origin: %v", rpcs)
	}
	callEcho(t, ctx, second, "legacy-http-cached")
}

// scriptedPeer answers a library client over pipes.
type scriptedPeer struct {
	writer *io.PipeWriter
}

func (s *scriptedPeer) send(t *testing.T, line string) {
	t.Helper()
	_, _ = io.WriteString(s.writer, line+"\n")
}

func startScripted(t *testing.T, script func(peer *scriptedPeer, frame wireFrame, count map[string]int)) (transport.Handle, *frameLog) {
	t.Helper()
	clientReader, peerWriter := io.Pipe()
	peerReader, clientWriter := io.Pipe()
	peer := &scriptedPeer{writer: peerWriter}
	go func() {
		scanner := bufio.NewScanner(peerReader)
		scanner.Buffer(make([]byte, 1<<20), 4<<20)
		count := map[string]int{}
		for scanner.Scan() {
			var frame wireFrame
			if json.Unmarshal(scanner.Bytes(), &frame) != nil {
				continue
			}
			count[frame.Method]++
			script(peer, frame, count)
		}
		_ = peerWriter.Close()
	}()
	handle, log := tappedIO(t, clientReader, clientWriter)
	t.Cleanup(func() { _ = clientWriter.Close(); _ = peerWriter.Close() })
	return handle, log
}

func unsupportedVersion(id json.RawMessage, supported ...string) string {
	list, _ := json.Marshal(supported)
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"supported":%s,"requested":"2026-07-28"}}}`, id, list)
}

const scriptedDiscover = `{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}},"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"scripted","version":"1"}}}`

func scriptedInitialize(version string) string {
	return fmt.Sprintf(`{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":"scripted","version":"1"}}`, version)
}

func result(id json.RawMessage, body string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":%s}`, id, body)
}

func versionError(err error) bool {
	return err != nil && errors.Is(err, mcp.ErrProtocol) && strings.Contains(err.Error(), "protocol version")
}

func TestEraUnsupportedVersionRetryModern(t *testing.T) {
	for _, always := range []bool{false, true} {
		t.Run(map[bool]string{false: "retry-succeeds", true: "modern-error-ends"}[always], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, count map[string]int) {
				switch frame.Method {
				case "server/discover":
					if always || count["server/discover"] == 1 {
						peer.send(t, unsupportedVersion(frame.ID, modernRevision))
					} else {
						peer.send(t, result(frame.ID, scriptedDiscover))
					}
				case "initialize":
					peer.send(t, result(frame.ID, scriptedInitialize(legacyRevision)))
				}
			})
			session, err := newClient(t, nil).Connect(ctx, handle)
			if session != nil {
				defer func() { _ = session.Close() }()
			}
			if log.count(true, "initialize") != 0 {
				t.Errorf("FAIL initialize sent after a modern -32022: %v", log.methods(true))
			}
			if log.count(true, "server/discover") != 2 {
				t.Errorf("FAIL discover attempts: %v", log.methods(true))
			}
			if always {
				if !versionError(err) {
					t.Errorf("FAIL modern -32022 after retry must end Connect with a typed version error: %v", err)
				}
			} else if err != nil {
				t.Errorf("FAIL retried modern discover: %v", err)
			}
		})
	}
}

func TestEraUnsupportedVersionRetryLegacy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const older = "2025-06-18"
	handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, _ map[string]int) {
		switch frame.Method {
		case "server/discover":
			peer.send(t, unsupportedVersion(frame.ID, older, "2025-03-26"))
		case "initialize":
			peer.send(t, result(frame.ID, scriptedInitialize(frame.Params.ProtocolVersion)))
		case "tools/list":
			peer.send(t, result(frame.ID, `{"tools":[{"name":"scripted","inputSchema":{"type":"object"}}]}`))
		}
	})
	session, err := newClient(t, nil).Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL legacy -32022 must fall back to initialize: %v (%v)", err, log.methods(true))
	}
	defer func() { _ = session.Close() }()
	if version := initializeVersion(t, log); version != older {
		t.Errorf("FAIL initialize revision %q, want highest mutual legacy %s", version, older)
	}
	if !hasTool(t, ctx, session, "scripted") {
		t.Error("FAIL legacy session after -32022 negotiation")
	}
}

func TestEraUnsupportedVersionRetryNoMatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, _ map[string]int) {
		switch frame.Method {
		case "server/discover":
			peer.send(t, unsupportedVersion(frame.ID, "2099-01-01", "2023-01-01"))
		case "initialize":
			peer.send(t, result(frame.ID, scriptedInitialize(legacyRevision)))
		}
	})
	_, err := newClient(t, nil).Connect(ctx, handle)
	if !versionError(err) {
		t.Errorf("FAIL no mutually supported version must be a typed version error: %v", err)
	}
	if log.count(true, "initialize") != 0 {
		t.Errorf("FAIL initialize sent with no mutual version: %v", log.methods(true))
	}
}

// serveLegacyClient runs the go-sdk v1.6.1 client against a library server.
func serveLegacyClient(t *testing.T, server *mcp.Server) (*childProcess, *frameLog) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	child := startPeer(t, "-mode", "client-stdio")
	handle, log := tappedIO(t, child.stdout, child.stdin)
	session, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Shutdown(context.Background()) })
	return child, log
}

func TestEraServerLegacyStdio(t *testing.T) {
	child, _ := serveLegacyClient(t, newEraServer(t, nil))
	err := child.wait(t, 15*time.Second)
	output := child.stderr.String()
	if err != nil || !strings.Contains(output, "LEGACY negotiated="+legacyRevision) || !strings.Contains(output, `echo={"echo":"legacy"}`) {
		t.Errorf("FAIL legacy client on library stdio server: %v\n%s", err, output)
	}
}

func TestEraServerDualHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	log := &httpLog{}
	listener := httptest.NewServer(recordingHandler(libraryHTTPHandler(t, newEraServer(t, nil)), log))
	defer listener.Close()
	legacy := startPeer(t, "-mode", "client-http", "-url", listener.URL)
	modernDone := make(chan error, 1)
	go func() {
		session, err := newClient(t, nil).Connect(ctx, httpHandle(t, listener.URL, nil))
		if err != nil {
			modernDone <- err
			return
		}
		defer func() { _ = session.Close() }()
		for index := range 5 {
			result, err := session.CallTool(ctx, "echo", map[string]any{"msg": fmt.Sprint("modern-", index)})
			if err != nil {
				modernDone <- err
				return
			}
			if failed, _ := result.IsError.Get(); failed {
				modernDone <- errors.New("modern echo returned isError")
				return
			}
		}
		modernDone <- nil
	}()
	err := legacy.wait(t, 15*time.Second)
	output := legacy.stderr.String()
	if err != nil || !strings.Contains(output, "LEGACY session=true") || !strings.Contains(output, "LEGACY negotiated="+legacyRevision) {
		t.Errorf("FAIL legacy client on dual-era HTTP endpoint: %v\n%s", err, output)
	}
	if err := <-modernDone; err != nil {
		t.Errorf("FAIL modern client on dual-era HTTP endpoint: %v", err)
	}
	legacySessions, modern := 0, 0
	for _, record := range log.snapshot() {
		if record.sessionID != "" {
			legacySessions++
		}
		if record.version == modernRevision {
			modern++
		}
	}
	if legacySessions == 0 || modern == 0 {
		t.Errorf("FAIL dual-era traffic legacy=%d modern=%d", legacySessions, modern)
	}
}

func TestEraModernOnlyNarrowing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t.Run("server-initialize-names-versions", func(t *testing.T) {
		child, log := serveLegacyClient(t, newEraServer(t, &mcp.ServerOptions{ProtocolVersions: []string{modernRevision}}))
		if err := child.wait(t, 15*time.Second); err == nil {
			t.Errorf("FAIL legacy client accepted by a modern-only server:\n%s", child.stderr.String())
		}
		named := false
		for _, frame := range log.decoded(true) {
			if frame.Error == nil {
				continue
			}
			var data struct {
				Supported []string `json:"supported"`
			}
			if json.Unmarshal(frame.Error.Data, &data) == nil && slices.Equal(data.Supported, []string{modernRevision}) {
				named = true
			}
		}
		if !named {
			t.Errorf("FAIL modern-only initialize error does not name its supported versions: %v", log.decoded(true))
		}
	})
	t.Run("client-never-initializes", func(t *testing.T) {
		_, log, err := connectLegacyStdio(t, ctx, newClient(t, &mcp.ClientOptions{ProtocolVersions: []string{modernRevision}}), nil)
		if err == nil || !isTyped(err) {
			t.Errorf("FAIL modern-only client connected to a legacy server: %v", err)
		}
		if log.count(true, "initialize") != 0 {
			t.Errorf("FAIL modern-only client sent initialize: %v", log.methods(true))
		}
	})
	t.Run("client-subset-selects-fallback", func(t *testing.T) {
		const older = "2025-06-18"
		session, log, err := connectLegacyStdio(t, ctx, newClient(t, &mcp.ClientOptions{ProtocolVersions: []string{modernRevision, older}}), nil)
		if err != nil {
			t.Fatalf("FAIL narrowed client to legacy server: %v", err)
		}
		if version := initializeVersion(t, log); version != older {
			t.Errorf("FAIL narrowed fallback revision %q, want %s", version, older)
		}
		callEcho(t, ctx, session, "narrowed")
	})
	t.Run("never-widen", func(t *testing.T) {
		for _, versions := range [][]string{{"1999-01-01"}, {modernRevision, "2099-01-01"}, {legacyRevision}, {modernRevision, modernRevision}} {
			if _, err := mcp.NewServer(&mcp.ServerOptions{Implementation: implementation("narrow"), ProtocolVersions: versions}); !errors.Is(err, mcp.ErrRegistration) {
				t.Errorf("FAIL server ProtocolVersions %v accepted: %v", versions, err)
			}
			if _, err := mcp.NewClient(&mcp.ClientOptions{Implementation: implementation("narrow"), ProtocolVersions: versions}); !errors.Is(err, mcp.ErrRegistration) {
				t.Errorf("FAIL client ProtocolVersions %v accepted: %v", versions, err)
			}
		}
	})
}

func TestEraSilentLegacyProbeTimeout(t *testing.T) {
	for _, configured := range []time.Duration{300 * time.Millisecond, 0} {
		t.Run(fmt.Sprint("timeout-", configured), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			started := time.Now()
			session, log, err := connectLegacyStdio(t, ctx, newClient(t, &mcp.ClientOptions{DiscoverTimeout: configured}), nil, "-discover", "silent")
			elapsed := time.Since(started)
			if err != nil {
				t.Fatalf("FAIL silent legacy server after %s: %v (%v)", elapsed, err, log.methods(true))
			}
			bound := configured
			if bound == 0 {
				bound = 5 * time.Second
			}
			if elapsed < bound || elapsed > bound+3*time.Second {
				t.Errorf("FAIL probe bound %s not applied: elapsed %s", bound, elapsed)
			}
			if version := initializeVersion(t, log); version != legacyRevision {
				t.Errorf("FAIL fallback after silent probe: %v", log.methods(true))
			}
			callEcho(t, ctx, session, "silent")
		})
	}
	if _, err := mcp.NewClient(&mcp.ClientOptions{Implementation: implementation("negative"), DiscoverTimeout: -time.Second}); !errors.Is(err, mcp.ErrRegistration) {
		t.Errorf("FAIL negative DiscoverTimeout accepted: %v", err)
	}
}

func TestEraCacheReprobe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	peer := startPeerHTTP(t)
	front := &switchHandler{next: proxyTo(t, peer)}
	listener := httptest.NewServer(front)
	defer listener.Close()
	endpoint := listener.URL + "/mcp"
	client := newClient(t, nil)
	log := &httpLog{}
	first, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL legacy connect: %v", err)
	}
	_ = first.Close()
	// The deployment at this origin becomes modern-only.
	front.set(libraryHTTPHandler(t, newEraServer(t, &mcp.ServerOptions{ProtocolVersions: []string{modernRevision}})))
	log.reset()
	if session, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log))); err == nil {
		_ = session.Close()
		t.Error("FAIL cached legacy era used against a modern-only server unexpectedly succeeded")
	}
	if rpcs := log.rpcs(); !slices.Equal(rpcs, []string{"initialize"}) {
		t.Errorf("FAIL cached connect must try the cached era once, without looping: %v", rpcs)
	}
	log.reset()
	third, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL re-probe after a failed cached era: %v (%v)", err, log.rpcs())
	}
	defer func() { _ = third.Close() }()
	if rpcs := log.rpcs(); len(rpcs) == 0 || rpcs[0] != "server/discover" {
		t.Errorf("FAIL next connect did not re-probe: %v", rpcs)
	}
	callEcho(t, ctx, third, "reprobed")
}

func TestEraProbeTransportErrorNoCache(t *testing.T) {
	t.Run("stdio-eof", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var closer *scriptedPeer
		handle, log := startScripted(t, func(peer *scriptedPeer, frame wireFrame, _ map[string]int) {
			if frame.Method == "server/discover" {
				closer = peer
				_ = peer.writer.Close()
			}
		})
		_, err := newClient(t, nil).Connect(ctx, handle)
		_ = closer
		if err == nil || !errors.Is(err, mcp.ErrTransport) || errors.Is(err, mcp.ErrProtocol) {
			t.Errorf("FAIL EOF during probe must be a typed transport error: %v", err)
		}
		if log.count(true, "initialize") != 0 {
			t.Errorf("FAIL EOF during probe fell back to initialize: %v", log.methods(true))
		}
	})
	t.Run("stdio-cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		handle, log := startScripted(t, func(*scriptedPeer, wireFrame, map[string]int) {})
		time.AfterFunc(100*time.Millisecond, cancel)
		_, err := newClient(t, &mcp.ClientOptions{DiscoverTimeout: 5 * time.Second}).Connect(ctx, handle)
		if !errors.Is(err, mcp.ErrCancelled) {
			t.Errorf("FAIL cancelled probe must be a typed cancellation: %v", err)
		}
		if log.count(true, "initialize") != 0 {
			t.Errorf("FAIL cancelled probe fell back to initialize: %v", log.methods(true))
		}
	})
	t.Run("http-connection-reset", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		front := &switchHandler{next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			connection, _, err := http.NewResponseController(writer).Hijack()
			if err == nil {
				_ = connection.Close()
			}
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
			t.Errorf("FAIL reset during probe must be a typed error: %v", err)
		}
		if slices.Contains(log.rpcs(), "initialize") {
			t.Errorf("FAIL reset during probe fell back to initialize: %v", log.rpcs())
		}
		front.set(proxyTo(t, startPeerHTTP(t)))
		log.reset()
		session, err := client.Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
		if err != nil {
			t.Fatalf("FAIL connect after transport failure: %v (%v)", err, log.rpcs())
		}
		defer func() { _ = session.Close() }()
		if rpcs := log.rpcs(); len(rpcs) == 0 || rpcs[0] != "server/discover" {
			t.Errorf("FAIL transport failure wrote an era cache entry: %v", rpcs)
		}
	})
}

func TestEraProbeForbiddenNoFallback(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			front := &switchHandler{next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				http.Error(writer, "denied", status)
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
			if rpcs := log.rpcs(); !slices.Equal(rpcs, []string{"server/discover"}) {
				t.Errorf("FAIL %d fell back or retried: %v", status, rpcs)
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
		})
	}
}

func waitForOutput(t *testing.T, child *childProcess, text string, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !strings.Contains(child.stderr.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("FAIL %q not seen within %s:\n%s", text, limit, child.stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEraLegacySessionUnknown404(t *testing.T) {
	log := &httpLog{}
	front := &switchHandler{next: recordingHandler(libraryHTTPHandler(t, newEraServer(t, nil)), log)}
	listener := httptest.NewServer(front)
	defer listener.Close()
	child := startPeer(t, "-mode", "client-http", "-url", listener.URL, "-scenario", "restart")
	waitForOutput(t, child, "LEGACY ready-for-restart", 15*time.Second)
	// Restart: a new server process holds none of the old sessions.
	front.set(recordingHandler(libraryHTTPHandler(t, newEraServer(t, nil)), log))
	log.reset()
	if _, err := io.WriteString(child.stdin, "restarted\n"); err != nil {
		t.Fatal(err)
	}
	err := child.wait(t, 15*time.Second)
	output := child.stderr.String()
	if err != nil || !strings.Contains(output, "stale-session error missing=true") || !strings.Contains(output, "LEGACY reconnected session=true") {
		t.Errorf("FAIL legacy client did not start a new session after restart: %v\n%s", err, output)
	}
	unknown := false
	for _, record := range log.snapshot() {
		if record.sessionID != "" && record.status == http.StatusNotFound {
			unknown = true
		}
		if record.sessionID != "" && record.status == http.StatusBadRequest {
			t.Errorf("FAIL unknown session answered 400: %s", record.rpc)
		}
	}
	if !unknown {
		t.Errorf("FAIL unknown legacy session was not answered 404: %v", log.snapshot())
	}
}

// rawLegacy drives the 2025-11-25 Streamable HTTP binding directly.
type rawLegacy struct {
	endpoint string
	session  string
}

func (r *rawLegacy) post(ctx context.Context, body string) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if r.session != "" {
		request.Header.Set("Mcp-Session-Id", r.session)
		request.Header.Set("MCP-Protocol-Version", legacyRevision)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if id := response.Header.Get("Mcp-Session-Id"); id != "" {
		r.session = id
	}
	reply, err := io.ReadAll(response.Body)
	return response.StatusCode, reply, err
}

func (r *rawLegacy) open(t *testing.T, ctx context.Context) {
	t.Helper()
	status, reply, err := r.post(ctx, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`)
	if err != nil || status != http.StatusOK || r.session == "" {
		t.Fatalf("FAIL raw legacy initialize: %d %s %v", status, reply, err)
	}
	if status, reply, err := r.post(ctx, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); err != nil || status != http.StatusAccepted {
		t.Fatalf("FAIL raw legacy initialized: %d %s %v", status, reply, err)
	}
}

type slowInput struct {
	MS int `json:"ms"`
}

type slowOutput struct {
	Done bool `json:"done"`
}

// slowServer reports each slow call's start and outcome.
func slowServer(t *testing.T) (*mcp.Server, chan struct{}, chan string) {
	t.Helper()
	server := newEraServer(t, nil)
	started, outcome := make(chan struct{}, 4), make(chan string, 4)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "slow", Description: "sleep"},
		func(ctx context.Context, _ *mcp.ToolRequest, input slowInput) (*p.CallToolResult, slowOutput, error) {
			started <- struct{}{}
			select {
			case <-time.After(time.Duration(input.MS) * time.Millisecond):
				outcome <- "completed"
				return nil, slowOutput{Done: true}, nil
			case <-ctx.Done():
				outcome <- "cancelled"
				return nil, slowOutput{}, ctx.Err()
			}
		}); err != nil {
		t.Fatal(err)
	}
	return server, started, outcome
}

func awaitOutcome(t *testing.T, outcome chan string, want string) {
	t.Helper()
	select {
	case got := <-outcome:
		if got != want {
			t.Errorf("FAIL legacy call outcome %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("FAIL legacy call outcome not observed, want %q", want)
	}
}

func TestEraLegacyDisconnectNotCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server, started, outcome := slowServer(t)
	listener := httptest.NewServer(libraryHTTPHandler(t, server))
	defer listener.Close()
	raw := &rawLegacy{endpoint: listener.URL}
	raw.open(t, ctx)
	callCtx, callCancel := context.WithCancel(ctx)
	go func() {
		<-started
		callCancel() // the client disconnects mid-call
	}()
	_, _, _ = raw.post(callCtx, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"slow","arguments":{"ms":600}}}`)
	awaitOutcome(t, outcome, "completed")
}

func TestEraLegacyCancelledNotification(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server, started, outcome := slowServer(t)
	listener := httptest.NewServer(libraryHTTPHandler(t, server))
	defer listener.Close()
	raw := &rawLegacy{endpoint: listener.URL}
	raw.open(t, ctx)
	go func() {
		_, _, _ = raw.post(ctx, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"slow","arguments":{"ms":8000}}}`)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("FAIL legacy slow call never started")
	}
	status, reply, err := raw.post(ctx, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"caller"}}`)
	if err != nil || status != http.StatusAccepted {
		t.Errorf("FAIL legacy notifications/cancelled: %d %s %v", status, reply, err)
	}
	awaitOutcome(t, outcome, "cancelled")
}

func TestEraPerConnectDiscoverTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := newClient(t, &mcp.ClientOptions{DiscoverTimeout: 30 * time.Second})
	started := time.Now()
	session, log, err := connectLegacyStdio(t, ctx, client, &mcp.ConnectOptions{DiscoverTimeout: 250 * time.Millisecond}, "-discover", "silent")
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("FAIL per-connect DiscoverTimeout: %v after %s (%v)", err, elapsed, log.methods(true))
	}
	if elapsed < 250*time.Millisecond || elapsed > 3*time.Second {
		t.Errorf("FAIL per-connect DiscoverTimeout not applied: %s", elapsed)
	}
	callEcho(t, ctx, session, "per-connect")
	if _, err := client.ConnectWithOptions(ctx, transport.Stdio(), &mcp.ConnectOptions{DiscoverTimeout: -time.Second}); !errors.Is(err, mcp.ErrRegistration) {
		t.Errorf("FAIL negative per-connect DiscoverTimeout accepted: %v", err)
	}
}

func TestEraLateDiscoverDiscarded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	session, log, err := connectLegacyStdio(t, ctx, newClient(t, &mcp.ClientOptions{DiscoverTimeout: 200 * time.Millisecond}), nil, "-discover", "late", "-late", "700ms")
	if err != nil {
		t.Fatalf("FAIL connect with a late discover result: %v (%v)", err, log.methods(true))
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		late := false
		for _, frame := range log.decoded(false) {
			if frame.Result != nil && frame.Result["supportedVersions"] != nil {
				late = true
			}
		}
		if late {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("FAIL late discover result never arrived")
		}
		time.Sleep(20 * time.Millisecond)
	}
	callEcho(t, ctx, session, "after-late-discover")
	if err := session.Err(); err != nil {
		t.Errorf("FAIL late discover result disturbed the session: %v", err)
	}
	if log.count(true, "server/discover") != 1 || initializeVersion(t, log) != legacyRevision {
		t.Errorf("FAIL chosen era changed after a late discover result: %v", log.methods(true))
	}
}

type changes struct {
	tools, resources, prompts chan struct{}
}

func changeOptions() (*mcp.ClientOptions, changes) {
	seen := changes{make(chan struct{}, 8), make(chan struct{}, 8), make(chan struct{}, 8)}
	return &mcp.ClientOptions{
		ToolsChanged:     func(context.Context) { seen.tools <- struct{}{} },
		ResourcesChanged: func(context.Context) { seen.resources <- struct{}{} },
		PromptsChanged:   func(context.Context) { seen.prompts <- struct{}{} },
	}, seen
}

func (c changes) await(t *testing.T) {
	t.Helper()
	for name, channel := range map[string]chan struct{}{"tools": c.tools, "resources": c.resources, "prompts": c.prompts} {
		select {
		case <-channel:
		case <-time.After(5 * time.Second):
			t.Errorf("FAIL %s list_changed not delivered", name)
		}
	}
}

func TestClientListChangedModern(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	server := newEraServer(t, nil)
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "seed", URI: "file:///seed"},
		func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return &p.ReadResourceResult{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "seed"},
		func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
			return &p.GetPromptResult{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	options, seen := changeOptions()
	// The SDK opens subscriptions/listen without waiting for it; changes made
	// before the acknowledgment have no subscriber yet.
	acknowledged := make(chan struct{}, 1)
	options.SubscriptionsAcknowledged = func(context.Context, *mcp.RequestContext[p.SubscriptionsAcknowledgedNotificationParams]) {
		acknowledged <- struct{}{}
	}
	serverPair(t, ctx, server, newClient(t, options))
	select {
	case <-acknowledged:
	case <-time.After(5 * time.Second):
		t.Fatal("FAIL subscriptions/listen was not acknowledged")
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "added"},
		func(context.Context, *mcp.ToolRequest, echoInput) (*p.CallToolResult, echoOutput, error) {
			return nil, echoOutput{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "added", URI: "file:///added"},
		func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return &p.ReadResourceResult{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "added"},
		func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
			return &p.GetPromptResult{}, nil
		}); err != nil {
		t.Fatal(err)
	}
	seen.await(t)
}

func TestClientListChangedLegacy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	options, seen := changeOptions()
	session, log, err := connectLegacyStdio(t, ctx, newClient(t, options), nil)
	if err != nil {
		t.Fatalf("FAIL legacy connect: %v", err)
	}
	if _, err := session.CallTool(ctx, "mutate", nil); err != nil {
		t.Fatalf("FAIL legacy mutate: %v", err)
	}
	seen.await(t)
	if log.count(true, "subscriptions/listen") != 0 {
		t.Errorf("FAIL subscriptions/listen sent on a legacy session: %v", log.methods(true))
	}
}

// FA15: Probe is server/discover on modern sessions and ping on legacy ones.
func TestProbeModern(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, log := serverPair(t, ctx, newEraServer(t, nil), newClient(t, nil))
	if err := session.Probe(ctx); err != nil {
		t.Errorf("FAIL modern probe: %v", err)
	}
	if log.count(true, "server/discover") != 2 || log.count(true, "ping") != 0 {
		t.Errorf("FAIL modern probe must send server/discover: %v", log.methods(true))
	}
	if err := session.Err(); err != nil {
		t.Errorf("FAIL modern probe disturbed the session: %v", err)
	}
	callEcho(t, ctx, session, "after-probe")
}

func TestProbeLegacy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, log, err := connectLegacyStdio(t, ctx, newClient(t, nil), nil)
	if err != nil {
		t.Fatalf("FAIL legacy connect: %v", err)
	}
	if err := session.Probe(ctx); err != nil {
		t.Errorf("FAIL legacy probe: %v", err)
	}
	if log.count(true, "ping") != 1 || log.count(true, "server/discover") != 1 {
		t.Errorf("FAIL legacy probe must send ping: %v", log.methods(true))
	}
	callEcho(t, ctx, session, "after-legacy-probe")
}

// EI13 through application middleware: a legacy session's results pass the
// owned middleware view as complete results.
func TestEraServerLegacyWithMiddleware(t *testing.T) {
	server := newEraServer(t, nil)
	seen := make(chan string, 8)
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			result, err := next(ctx, method, request)
			if err == nil {
				seen <- method
			}
			return result, err
		}
	}); err != nil {
		t.Fatal(err)
	}
	child, _ := serveLegacyClient(t, server)
	err := child.wait(t, 15*time.Second)
	output := child.stderr.String()
	if err != nil || !strings.Contains(output, `echo={"echo":"legacy"}`) {
		t.Errorf("FAIL legacy client through application middleware: %v\n%s", err, output)
	}
	methods := map[string]bool{}
	for len(seen) > 0 {
		methods[<-seen] = true
	}
	if !methods["tools/call"] || !methods["tools/list"] {
		t.Errorf("FAIL middleware did not see the legacy calls: %v", methods)
	}
}
