package contracttest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// getAction scripts the front's answer to one legacy GET. A nil action
// proxies the GET to the legacy peer, where cut aborts it mid-stream.
type getAction struct {
	// status answers with this status and no stream.
	status int
	// drop aborts the connection before any response.
	drop bool
	// events opens a scripted stream that sends these SSE lines.
	events string
	// hold keeps the scripted stream open until a DELETE arrives.
	hold bool
	// cut then aborts the connection instead of ending the stream cleanly.
	cut bool
}

type getArrival struct {
	at          time.Time
	lastEventID string
}

// getFront stands in front of the legacy HTTP peer and scripts its GET
// server-to-client streams (FA37).
type getFront struct {
	proxy       http.Handler
	script      func(n int) *getAction
	deleteDelay time.Duration
	release     chan struct{}
	releaseOnce sync.Once

	mu       sync.Mutex
	arrivals []getArrival
	ends     []time.Time
	deletes  int
	cancels  []context.CancelFunc
}

func (f *getFront) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		f.serveGet(writer, request)
	case http.MethodDelete:
		f.mu.Lock()
		f.deletes++
		f.mu.Unlock()
		// The session is ending: scripted streams end cleanly now, while the
		// client's DELETE is still pending.
		f.releaseOnce.Do(func() { close(f.release) })
		time.Sleep(f.deleteDelay)
		f.proxy.ServeHTTP(writer, request)
	default:
		f.proxy.ServeHTTP(writer, request)
	}
}

func (f *getFront) serveGet(writer http.ResponseWriter, request *http.Request) {
	f.mu.Lock()
	n := len(f.arrivals)
	f.arrivals = append(f.arrivals, getArrival{at: time.Now(), lastEventID: request.Header.Get("Last-Event-ID")})
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.ends = append(f.ends, time.Now())
		f.mu.Unlock()
	}()
	var action *getAction
	if f.script != nil {
		action = f.script(n)
	}
	if action == nil {
		ctx, cancel := context.WithCancel(request.Context())
		defer cancel()
		f.mu.Lock()
		f.cancels = append(f.cancels, cancel)
		f.mu.Unlock()
		// A cancelled upstream read makes the reverse proxy abort the client
		// connection mid-stream: the cut Phase 7 pass 3 saw.
		f.proxy.ServeHTTP(writer, request.WithContext(ctx))
		return
	}
	switch {
	case action.drop:
		panic(http.ErrAbortHandler)
	case action.status != 0:
		http.Error(writer, http.StatusText(action.status), action.status)
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(writer, action.events)
	_ = http.NewResponseController(writer).Flush()
	if action.hold {
		select {
		case <-f.release:
		case <-request.Context().Done():
		}
	}
	if action.cut {
		panic(http.ErrAbortHandler)
	}
}

// cut aborts every proxied GET stream mid-stream.
func (f *getFront) cut() {
	f.mu.Lock()
	cancels := f.cancels
	f.cancels = nil
	f.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (f *getFront) gets() []getArrival {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]getArrival(nil), f.arrivals...)
}

func (f *getFront) ended() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.ends...)
}

func (f *getFront) deleteCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deletes
}

// waitFor polls a condition until a bounded limit; it reports whether the
// condition held.
func waitFor(limit time.Duration, condition func() bool) bool {
	deadline := time.Now().Add(limit)
	for !condition() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true
}

// startGetFront starts the legacy HTTP peer behind a scripted front and
// returns the front and the MCP endpoint.
func startGetFront(t *testing.T, script func(n int) *getAction) (*getFront, string) {
	t.Helper()
	front := &getFront{proxy: proxyTo(t, startPeerHTTP(t)), script: script, release: make(chan struct{})}
	listener := httptest.NewServer(front)
	t.Cleanup(listener.Close)
	return front, listener.URL + "/mcp"
}

// openGets counts the GET streams the library client opened (status 200).
func openGets(log *httpLog) int {
	count := 0
	for _, record := range log.snapshot() {
		if record.method == http.MethodGet && record.status == http.StatusOK {
			count++
		}
	}
	return count
}

// sentGets counts the GETs the library client sent.
func sentGets(log *httpLog) int {
	count := 0
	for _, record := range log.snapshot() {
		if record.method == http.MethodGet {
			count++
		}
	}
	return count
}

// waitOpenGets waits, bounded, until n GET streams have been opened.
func waitOpenGets(t *testing.T, log *httpLog, n int) {
	t.Helper()
	if !waitFor(10*time.Second, func() bool { return openGets(log) >= n }) {
		t.Fatalf("FAIL %d legacy GET streams opened, want %d: %v", openGets(log), n, log.rpcs())
	}
}

// collect waits one shared bounded period for all three list_changed
// notifications and returns the kinds that did not arrive.
func (c changes) collect(limit time.Duration) []string {
	deadline := time.Now().Add(limit)
	var missing []string
	for _, entry := range []struct {
		name    string
		channel chan struct{}
	}{{"tools", c.tools}, {"resources", c.resources}, {"prompts", c.prompts}} {
		select {
		case <-entry.channel:
			continue
		default:
		}
		select {
		case <-entry.channel:
		case <-time.After(time.Until(deadline)):
			missing = append(missing, entry.name)
		}
	}
	return missing
}

// mutateAndAwait changes the peer's lists and awaits all three list_changed
// notifications. Notifications sent while the GET stream is down are lost
// (FA37), so a round during which the stream was reopened is repeated on the
// reopened stream, at most three rounds; a round without a reopen must
// deliver.
func mutateAndAwait(t *testing.T, ctx context.Context, session *mcp.ClientSession, seen changes, log *httpLog) {
	t.Helper()
	for round := 1; ; round++ {
		opened := openGets(log)
		if _, err := session.CallTool(ctx, "mutate", nil); err != nil {
			t.Fatalf("FAIL legacy mutate: %v", err)
		}
		missing := seen.collect(5 * time.Second)
		if len(missing) == 0 {
			return
		}
		if openGets(log) == opened || round == 3 {
			t.Fatalf("FAIL %v list_changed not delivered (round %d, GET streams %d): %v", missing, round, openGets(log), session.Err())
		}
	}
}

// noReplay checks FA12 on every GET the front saw.
func noReplay(t *testing.T, front *getFront) {
	t.Helper()
	for n, get := range front.gets() {
		if get.lastEventID != "" {
			t.Errorf("FAIL legacy GET %d asked for replay: Last-Event-ID %q", n, get.lastEventID)
		}
	}
}

// streamGoroutines counts goroutines reading a legacy GET stream.
func streamGoroutines() int {
	buffer := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buffer, true)
		if n < len(buffer) {
			buffer = buffer[:n]
			break
		}
		buffer = make([]byte, 2*len(buffer))
	}
	count := 0
	for stack := range strings.SplitSeq(string(buffer), "\n\n") {
		if strings.Contains(stack, "handleSSE") || strings.Contains(stack, "legacyGetStream") {
			count++
		}
	}
	return count
}

func connectLegacy(t *testing.T, ctx context.Context, endpoint string, options *mcp.ClientOptions, log *httpLog) *mcp.ClientSession {
	t.Helper()
	session, err := newClient(t, options).Connect(ctx, httpHandle(t, endpoint, recordingClient(log)))
	if err != nil {
		t.Fatalf("FAIL legacy HTTP connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// FA37: a legacy GET stream cut mid-stream through the proxy is reopened; the
// session, an in-flight call and later calls survive, and notifications flow
// on the reopened stream.
func TestClientLegacyGetStreamReopensAfterCut(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	front, endpoint := startGetFront(t, nil)
	options, seen := changeOptions()
	log := &httpLog{}
	session := connectLegacy(t, ctx, endpoint, options, log)
	waitOpenGets(t, log, 1)
	mutateAndAwait(t, ctx, session, seen, log)
	inFlight := make(chan error, 1)
	go func() {
		_, err := session.CallTool(ctx, "slow", map[string]any{"ms": 400})
		inFlight <- err
	}()
	time.Sleep(100 * time.Millisecond)
	front.cut()
	if err := <-inFlight; err != nil {
		t.Errorf("FAIL in-flight call failed by the GET stream cut: %v", err)
	}
	waitOpenGets(t, log, 2)
	mutateAndAwait(t, ctx, session, seen, log)
	callEcho(t, ctx, session, "after-cut")
	noReplay(t, front)
	if err := session.Err(); err != nil {
		t.Errorf("FAIL a cut legacy GET stream failed the session: %v", err)
	}
}

// FA37: a GET stream that ends cleanly is reopened after the server's SSE
// retry; a successful reopen resets the attempt count, so four failures
// either side of one never exhaust it, and repeated clean ends never do.
func TestClientLegacyGetStreamReopensAfterEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	script := func(n int) *getAction {
		switch {
		case n == 0:
			return &getAction{events: "id: 7\nretry: 250\n\n"}
		case n == 1:
			return &getAction{events: "id: 7\nretry: 20\n\n"}
		case n >= 2 && n <= 5, n >= 7 && n <= 10:
			return &getAction{status: http.StatusServiceUnavailable}
		case n == 6, n >= 11 && n <= 13:
			return &getAction{events: "id: 7\n\n"}
		}
		return nil
	}
	front, endpoint := startGetFront(t, script)
	options, seen := changeOptions()
	log := &httpLog{}
	session := connectLegacy(t, ctx, endpoint, options, log)
	if !waitFor(20*time.Second, func() bool { return len(front.gets()) >= 15 }) {
		t.Fatalf("FAIL legacy GET stream not reopened past repeated ends: %d GETs, err %v", len(front.gets()), session.Err())
	}
	waitOpenGets(t, log, 7)
	gets, ends := front.gets(), front.ended()
	if gap := gets[1].at.Sub(ends[0]); gap < 250*time.Millisecond {
		t.Errorf("FAIL reopen after %s ignored the server's 250 ms SSE retry", gap)
	}
	mutateAndAwait(t, ctx, session, seen, log)
	callEcho(t, ctx, session, "after-eof")
	noReplay(t, front)
	if err := session.Err(); err != nil {
		t.Errorf("FAIL a cleanly ended legacy GET stream failed the session: %v", err)
	}
}

// FA37a: reopening that keeps failing stops after five consecutive attempts
// and fails the session with a typed transport error naming the GET stream.
func TestClientLegacyGetStreamReopenExhausted(t *testing.T) {
	for name, failing := range map[string]*getAction{
		"5xx":     {status: http.StatusServiceUnavailable},
		"dropped": {drop: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return &getAction{events: "retry: 20\n\n"}
				}
				return failing
			})
			log := &httpLog{}
			session := connectLegacy(t, ctx, endpoint, nil, log)
			waitCtx, waitCancel := context.WithTimeout(ctx, 15*time.Second)
			defer waitCancel()
			err := session.Wait(waitCtx)
			var typed *mcp.TypedError
			if err == nil || !errors.As(err, &typed) || !errors.Is(err, mcp.ErrTransport) || errors.Is(err, mcp.ErrCancelled) {
				t.Fatalf("FAIL exhausted reopening must fail the session with a typed transport error: %v", err)
			}
			if typed.Cause == nil || !strings.Contains(typed.Cause.Error(), "GET stream") {
				t.Errorf("FAIL exhausted reopening error does not name the GET stream: %v", typed.Cause)
			}
			if got := session.Err(); got == nil || !errors.Is(got, mcp.ErrTransport) {
				t.Errorf("FAIL Err does not report the exhausted GET stream: %v", got)
			}
			// Attempts are counted where the library hands them to the
			// application's transport: net/http itself may resend a GET once on
			// a reused connection the server dropped.
			if gets := sentGets(log); gets != 6 {
				t.Errorf("FAIL %d GETs sent, want the first and five reopen attempts", gets)
			}
			noReplay(t, front)
		})
	}
}

// FA37b: a reopen answered 404 ends the session as expired, as a legacy 404
// does: no further attempt and no DELETE for the unknown session.
func TestClientLegacyGetStreamReopen404EndsSession(t *testing.T) {
	for name, first := range map[string]*getAction{
		"after-eof": {events: "retry: 20\n\n"},
		"after-cut": {events: "retry: 20\n\n", cut: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return first
				}
				return &getAction{status: http.StatusNotFound}
			})
			log := &httpLog{}
			session := connectLegacy(t, ctx, endpoint, nil, log)
			waitCtx, waitCancel := context.WithTimeout(ctx, 15*time.Second)
			defer waitCancel()
			err := session.Wait(waitCtx)
			if err == nil || !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, sdk.ErrSessionMissing) {
				t.Fatalf("FAIL a reopen answered 404 must end the session as expired: %v", err)
			}
			_ = session.Close()
			if gets := len(front.gets()); gets != 2 {
				t.Errorf("FAIL %d GETs after a 404 reopen, want 2", gets)
			}
			if deletes := front.deleteCount(); deletes != 0 {
				t.Errorf("FAIL %d DELETEs sent for an expired session", deletes)
			}
		})
	}
}

// FA37c: a reopen answered 405 stops reopening and the session survives
// without notifications, as when the first GET is answered 405.
func TestClientLegacyGetStreamReopen405Survives(t *testing.T) {
	for name, script := range map[string]func(int) *getAction{
		"first": func(int) *getAction { return &getAction{status: http.StatusMethodNotAllowed} },
		"reopen": func(n int) *getAction {
			if n == 0 {
				return &getAction{events: "retry: 20\n\n"}
			}
			return &getAction{status: http.StatusMethodNotAllowed}
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			front, endpoint := startGetFront(t, script)
			log := &httpLog{}
			session := connectLegacy(t, ctx, endpoint, nil, log)
			want := 1
			if name == "reopen" {
				want = 2
			}
			if !waitFor(10*time.Second, func() bool { return len(front.gets()) >= want }) {
				t.Fatalf("FAIL %d GETs, want %d", len(front.gets()), want)
			}
			// Any further attempt would come within the 20 ms retry and its
			// doublings; one second spans them all.
			if waitFor(time.Second, func() bool { return len(front.gets()) > want || session.Err() != nil }) {
				t.Errorf("FAIL GET answered 405 was retried or failed the session: %d GETs, err %v", len(front.gets()), session.Err())
			}
			callEcho(t, ctx, session, "after-405")
			if err := session.Err(); err != nil {
				t.Errorf("FAIL GET answered 405 failed the session: %v", err)
			}
			if err := session.Close(); err != nil {
				t.Errorf("FAIL close after GET answered 405: %v", err)
			}
		})
	}
}

// FA37d: once the session is closing, or its context is done, the GET stream
// is not reopened; Close does not wait out the backoff and leaves no
// goroutine behind.
func TestClientLegacyGetStreamNoReopenAfterClose(t *testing.T) {
	cases := map[string]struct {
		first       *getAction
		deleteDelay time.Duration
	}{
		// The stream is down and a reopen is pending behind a 3 s retry.
		"reopen-pending": {first: &getAction{events: "retry: 3000\n\n"}},
		// The stream ends while Close's DELETE is still pending.
		"closing": {first: &getAction{events: "retry: 20\n\n", hold: true}, deleteDelay: 500 * time.Millisecond},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			baseline := streamGoroutines()
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return test.first
				}
				return nil
			})
			front.deleteDelay = test.deleteDelay
			log := &httpLog{}
			session := connectLegacy(t, ctx, endpoint, nil, log)
			waitOpenGets(t, log, 1)
			if !test.first.hold && !waitFor(10*time.Second, func() bool { return len(front.ended()) >= 1 }) {
				t.Fatal("FAIL scripted GET stream did not end")
			}
			started := time.Now()
			if err := session.Close(); err != nil {
				t.Errorf("FAIL close: %v", err)
			}
			if elapsed := time.Since(started); elapsed > 1500*time.Millisecond {
				t.Errorf("FAIL close took %s: it waited out the reopen backoff", elapsed)
			}
			if !waitFor(2*time.Second, func() bool { return streamGoroutines() <= baseline }) {
				t.Errorf("FAIL %d GET stream goroutines left after close, baseline %d", streamGoroutines(), baseline)
			}
			if gets := len(front.gets()); gets != 1 {
				t.Errorf("FAIL GET stream reopened while closing: %d GETs", gets)
			}
		})
	}
}
