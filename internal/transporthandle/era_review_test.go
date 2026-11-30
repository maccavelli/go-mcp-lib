package transporthandle

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeConnection struct {
	incoming chan jsonrpc.Message
}

func (c *fakeConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	select {
	case message := <-c.incoming:
		return message, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (*fakeConnection) Write(context.Context, jsonrpc.Message) error { return nil }
func (*fakeConnection) Close() error                                 { return nil }
func (*fakeConnection) SessionID() string                            { return "" }

type fakeTransport struct{ connection sdk.Connection }

func (t fakeTransport) Connect(context.Context) (sdk.Connection, error) { return t.connection, nil }

// EI15 (review amendment): the timeout and the retirement of the probe are
// one step, so a discovery reply read after the bound expired is discarded.
func TestProbeLateDiscoverRetiredAtomically(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	era := NewEra(nil)
	era.ConfigureClient(nil, time.Hour, "")
	inner := &fakeConnection{incoming: make(chan jsonrpc.Message, 4)}
	probe, err := (&probeTransport{source: fakeTransport{inner}, era: era, state: &connection{}}).Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The probe is on the wire, as the guarded writer records it.
	if _, err := defaults(t).check([]byte(validRequest), era, true); err != nil {
		t.Fatal(err)
	}
	// The bound expires before the reply is read.
	if !era.timedOut("1") {
		t.Fatal("probe was not outstanding")
	}
	id, err := jsonrpc.MakeID(float64(1))
	if err != nil {
		t.Fatal(err)
	}
	inner.incoming <- &jsonrpc.Response{ID: id, Result: json.RawMessage(`{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{}}`)}
	readCtx, readCancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer readCancel()
	message, err := probe.Read(readCtx)
	if response, ok := message.(*jsonrpc.Response); err == nil && ok && response.Error == nil {
		t.Errorf("FAIL a discovery reply read after the timeout reached the SDK: %v", response.ID)
	}
}

// FA34: the GET server-to-client stream is forwarded only on a legacy
// session, never with a replay request; a modern connection rejects GET.
func TestClientModernHTTPGetRejected(t *testing.T) {
	var forwarded atomic.Int32
	var replay atomic.Value
	next := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		forwarded.Add(1)
		replay.Store(request.Header.Get("Last-Event-ID"))
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	get := func() *http.Request {
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.invalid/mcp", nil)
		request.Header.Set("Accept", "text/event-stream")
		request.Header.Set("Last-Event-ID", "earlier")
		return request
	}
	modern := &checkedRoundTripper{next: next, limits: defaults(t), failure: NewFailure(), era: NewEra(nil)}
	if _, err := defaults(t).check([]byte(validRequest), modern.era, true); err != nil {
		t.Fatal(err)
	}
	if _, err := modern.RoundTrip(get()); err == nil || forwarded.Load() != 0 {
		t.Errorf("FAIL GET on a modern connection was forwarded: %v (%d)", err, forwarded.Load())
	}
	legacy := &checkedRoundTripper{next: next, limits: defaults(t), failure: NewFailure(), era: NewEra(nil)}
	for _, step := range []struct {
		body     string
		outbound bool
	}{{legacyInitialize, true}, {legacyInitResult, false}} {
		if _, err := defaults(t).check([]byte(step.body), legacy.era, step.outbound); err != nil {
			t.Fatal(err)
		}
	}
	response, err := legacy.RoundTrip(get())
	if err != nil || forwarded.Load() != 1 {
		t.Fatalf("FAIL GET on a legacy session was not forwarded: %v (%d)", err, forwarded.Load())
	}
	_ = response.Body.Close()
	if got, _ := replay.Load().(string); got != "" {
		t.Errorf("FAIL legacy GET forwarded a replay request: %q", got)
	}
	if err := legacy.failure.Err(); err != nil {
		t.Errorf("FAIL legacy GET failed the connection: %v", err)
	}
}

// FA33: the 30-minute default is what reaches the legacy SDK handler.
func TestDefaultLegacySessionTimeout(t *testing.T) {
	if DefaultLegacySessionTimeout != 30*time.Minute {
		t.Errorf("FAIL DefaultLegacySessionTimeout = %s, want 30m", DefaultLegacySessionTimeout)
	}
	for _, tc := range []struct {
		configured, want time.Duration
	}{{0, 30 * time.Minute}, {2 * time.Minute, 2 * time.Minute}} {
		options, err := legacyHandlerOptions(HTTPServerOptions{LegacySessionTimeout: tc.configured}, defaults(t))
		if err != nil || options.SessionTimeout != tc.want {
			t.Errorf("FAIL configured %s reached the legacy handler as %v (%v), want %s", tc.configured, options, err, tc.want)
			continue
		}
		if options.Stateless || options.PropagateRequestCancellation {
			t.Errorf("FAIL legacy handler options are not stateful/disconnect-tolerant: %+v", options)
		}
	}
	if _, err := legacyHandlerOptions(HTTPServerOptions{LegacySessionTimeout: -time.Second}, defaults(t)); err == nil {
		t.Error("FAIL negative LegacySessionTimeout accepted")
	}
}
