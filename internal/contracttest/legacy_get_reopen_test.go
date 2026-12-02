package contracttest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	"github.com/maccavelli/go-mcp-lib/transport"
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
	// header is added to the answer, whatever it is.
	header http.Header
	// contentType replaces text/event-stream on a scripted 200 answer.
	contentType string
}

type getArrival struct {
	at          time.Time
	lastEventID string
	cookie      string
	url         string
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
	f.arrivals = append(f.arrivals, getArrival{at: time.Now(), lastEventID: request.Header.Get("Last-Event-ID"),
		cookie: request.Header.Get("Cookie"), url: request.URL.String()})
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
	maps.Copy(writer.Header(), action.header)
	switch {
	case action.drop:
		panic(http.ErrAbortHandler)
	case action.status == http.StatusNoContent:
		writer.WriteHeader(http.StatusNoContent)
		return
	case action.status != 0:
		http.Error(writer, http.StatusText(action.status), action.status)
		return
	}
	contentType := "text/event-stream"
	if action.contentType != "" {
		contentType = action.contentType
	}
	writer.Header().Set("Content-Type", contentType)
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

// drain discards signals left from earlier rounds, so a round counts only the
// notifications its own change caused.
func (c changes) drain() {
	for _, channel := range []chan struct{}{c.tools, c.resources, c.prompts} {
		for len(channel) > 0 {
			<-channel
		}
	}
}

// mutateAndAwait changes the peer's lists and awaits all three list_changed
// notifications. Notifications sent while the GET stream is down are lost
// (FA37), so a round during which the stream was reopened is repeated on the
// reopened stream, at most three rounds; a round without a reopen must
// deliver. Each round starts with drained signal channels.
func mutateAndAwait(t *testing.T, ctx context.Context, session *mcp.ClientSession, seen changes, log *httpLog) {
	t.Helper()
	for round := 1; ; round++ {
		seen.drain()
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
	return connectLegacyWith(t, ctx, endpoint, options, recordingClient(log))
}

// connectLegacyWith connects through the application's own http.Client.
func connectLegacyWith(t *testing.T, ctx context.Context, endpoint string, options *mcp.ClientOptions, client *http.Client) *mcp.ClientSession {
	t.Helper()
	session, err := newClient(t, options).Connect(ctx, httpHandle(t, endpoint, client))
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

// FA37f: every reopen goes through the application's http.Client: its cookie
// jar, its redirect policy and its Timeout apply, and go-sdk's own reconnect
// never runs, even after Client.Timeout ends a stream.
func TestClientLegacyGetStreamReopenUsesClient(t *testing.T) {
	t.Run("cookie-jar", func(t *testing.T) {
		front, endpoint := startGetFront(t, func(n int) *getAction {
			cookie := http.Header{"Set-Cookie": []string{fmt.Sprintf("generation=%d; Path=/", n+1)}}
			if n == 0 {
				return &getAction{events: "retry: 20\n\n", header: cookie}
			}
			return &getAction{events: "retry: 20\n\n", hold: true, header: cookie}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		// The first GET carries the seeded cookie; its response replaces it,
		// and only the jar's current cookie may reach the reopen.
		origin, err := url.Parse(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		jar.SetCookies(origin, []*http.Cookie{{Name: "generation", Value: "0", Path: "/"}})
		log := &httpLog{}
		client := recordingClient(log)
		client.Jar = jar
		session := connectLegacyWith(t, ctx, endpoint, nil, client)
		if !waitFor(10*time.Second, func() bool { return len(front.gets()) >= 2 }) {
			t.Fatalf("FAIL legacy GET stream not reopened: %d GETs, err %v", len(front.gets()), session.Err())
		}
		if cookie := front.gets()[0].cookie; cookie != "generation=0" {
			t.Errorf("FAIL first GET did not carry the seeded cookie: Cookie %q", cookie)
		}
		if cookie := front.gets()[1].cookie; cookie != "generation=1" {
			t.Errorf("FAIL reopen did not carry exactly the jar's cookie from the first GET: Cookie %q", cookie)
		}
		callEcho(t, ctx, session, "after-jar-reopen")
	})
	t.Run("redirect", func(t *testing.T) {
		front, endpoint := startGetFront(t, func(n int) *getAction {
			switch n {
			case 0:
				return &getAction{events: "retry: 20\n\n"}
			case 1:
				return &getAction{status: http.StatusTemporaryRedirect, header: http.Header{"Location": []string{"/mcp?redirected=1"}}}
			}
			return &getAction{events: "retry: 20\n\n", hold: true}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var redirects atomic.Int32
		log := &httpLog{}
		client := recordingClient(log)
		client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
			redirects.Add(1)
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return nil
		}
		session := connectLegacyWith(t, ctx, endpoint, nil, client)
		if !waitFor(10*time.Second, func() bool { return len(front.gets()) >= 3 }) {
			t.Fatalf("FAIL legacy GET stream not reopened: %d GETs, err %v", len(front.gets()), session.Err())
		}
		if target := front.gets()[2].url; !strings.Contains(target, "redirected=1") {
			t.Errorf("FAIL reopen did not follow the 307: third GET %q", target)
		}
		if n := redirects.Load(); n != 1 {
			t.Errorf("FAIL the application's redirect policy saw %d redirects, want 1", n)
		}
		callEcho(t, ctx, session, "after-redirect-reopen")
		if err := session.Err(); err != nil {
			t.Errorf("FAIL a redirected reopen failed the session: %v", err)
		}
	})
	t.Run("client-timeout", func(t *testing.T) {
		// Every stream sends an event and stays open: only the client's 300 ms
		// Timeout ends it. go-sdk's own reconnect would count these ends as
		// retries without progress and fail the session after five.
		front, endpoint := startGetFront(t, func(int) *getAction {
			return &getAction{events: "retry: 20\n\n", hold: true}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		baseline := streamGoroutines()
		log := &httpLog{}
		client := recordingClient(log)
		client.Timeout = 300 * time.Millisecond
		session := connectLegacyWith(t, ctx, endpoint, nil, client)
		const want = 9
		reached := waitFor(15*time.Second, func() bool { return len(front.gets()) >= want || session.Err() != nil })
		gets, ends := len(front.gets()), len(front.ended())
		t.Logf("GETs %d, ended streams %d, sent through the client %d", gets, ends, sentGets(log))
		if !reached || gets < want {
			t.Fatalf("FAIL %d GETs, want %d reopens past Client.Timeout: err %v", gets, want, session.Err())
		}
		if err := session.Err(); err != nil {
			t.Errorf("FAIL Client.Timeout on the GET stream failed the session: %v", err)
		}
		if ends < want-1 {
			t.Errorf("FAIL Client.Timeout did not end the reopened streams: %d of %d ended", ends, gets)
		}
		// The client logs a GET once its response headers return; the server
		// counted it on arrival.
		if !waitFor(2*time.Second, func() bool { return sentGets(log) >= gets }) {
			t.Errorf("FAIL %d GETs reached the server but only %d went through the application's client", gets, sentGets(log))
		}
		noReplay(t, front)
		// The connection's context no longer reaches a stream past its first
		// Client.Timeout; closing must still end it (FA37d).
		if err := session.Close(); err != nil {
			t.Errorf("FAIL close: %v", err)
		}
		if !waitFor(2*time.Second, func() bool { return streamGoroutines() <= baseline }) {
			t.Errorf("FAIL %d GET stream goroutines left after close, baseline %d", streamGoroutines(), baseline)
		}
	})
}

// sessionFailure waits, bounded, for the session to fail and checks the
// typed GET stream error whose cause names want.
func sessionFailure(t *testing.T, ctx context.Context, session *mcp.ClientSession, want string) {
	t.Helper()
	waitCtx, waitCancel := context.WithTimeout(ctx, 10*time.Second)
	defer waitCancel()
	err := session.Wait(waitCtx)
	var typed *mcp.TypedError
	if err == nil || !errors.As(err, &typed) || !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, transport.ErrInterrupted) || errors.Is(err, mcp.ErrCancelled) {
		t.Fatalf("FAIL the session must fail with a typed transport interruption: %v", err)
	}
	if typed.Cause == nil || !strings.Contains(typed.Cause.Error(), want) || !strings.Contains(typed.Cause.Error(), "GET stream") {
		t.Errorf("FAIL the error does not name %q on the GET stream: %v", want, typed.Cause)
	}
}

// FA37g: a reopen answered 401 or 403 fails the session at once, with no
// further attempt.
func TestClientLegacyGetStreamReopenUnauthorized(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return &getAction{events: "retry: 20\n\n"}
				}
				return &getAction{status: status}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			session := connectLegacy(t, ctx, endpoint, nil, &httpLog{})
			sessionFailure(t, ctx, session, fmt.Sprintf("HTTP %d", status))
			if gets := len(front.gets()); gets != 2 {
				t.Errorf("FAIL %d GETs after a reopen answered %d, want 2", gets, status)
			}
		})
	}
}

// FA37g: a first GET answered 401 or 403 fails the session at once.
func TestClientLegacyGetStreamFirstGetUnauthorized(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			front, endpoint := startGetFront(t, func(int) *getAction { return &getAction{status: status} })
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			session, err := newClient(t, nil).Connect(ctx, httpHandle(t, endpoint, recordingClient(&httpLog{})))
			if err == nil {
				t.Cleanup(func() { _ = session.Close() })
				sessionFailure(t, ctx, session, fmt.Sprintf("HTTP %d", status))
			} else {
				var typed *mcp.TypedError
				if !errors.As(err, &typed) || !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, transport.ErrInterrupted) ||
					!strings.Contains(fmt.Sprint(typed.Cause), fmt.Sprintf("HTTP %d", status)) {
					t.Fatalf("FAIL connect must fail with the typed GET stream error: %v", err)
				}
			}
			if gets := len(front.gets()); gets != 1 {
				t.Errorf("FAIL %d GETs after a first GET answered %d, want 1", gets, status)
			}
		})
	}
}

// FA37h: a reopen answered 2xx without an SSE body ends the stream as that
// answer to the first GET does: no further attempt, and the session survives.
func TestClientLegacyGetStreamReopenNonSSE(t *testing.T) {
	for name, answer := range map[string]*getAction{
		"json-200": {events: "{}", contentType: "application/json"},
		"204":      {status: http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return &getAction{events: "retry: 20\n\n"}
				}
				return answer
			})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			session := connectLegacy(t, ctx, endpoint, nil, &httpLog{})
			if !waitFor(10*time.Second, func() bool { return len(front.gets()) >= 2 }) {
				t.Fatalf("FAIL legacy GET stream not reopened: %d GETs", len(front.gets()))
			}
			// Any further attempt would come within the 20 ms retry and its
			// doublings; one second spans them all.
			if waitFor(time.Second, func() bool { return len(front.gets()) > 2 || session.Err() != nil }) {
				t.Errorf("FAIL a reopen answered %s was retried or failed the session: %d GETs, err %v", name, len(front.gets()), session.Err())
			}
			callEcho(t, ctx, session, "after-"+name)
			if err := session.Close(); err != nil {
				t.Errorf("FAIL close after a reopen answered %s: %v", name, err)
			}
		})
	}
}

// FA37j: only a reopen that delivers an event resets the attempt count, so a
// server that opens the stream and closes it at once exhausts after five.
func TestClientLegacyGetStreamReopenNoProgress(t *testing.T) {
	for name, body := range map[string]string{"empty": "", "comment-only": ": keep-alive\n\n"} {
		t.Run(name, func(t *testing.T) {
			front, endpoint := startGetFront(t, func(n int) *getAction {
				if n == 0 {
					return &getAction{events: "retry: 20\n\n"}
				}
				return &getAction{events: body}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			log := &httpLog{}
			session := connectLegacy(t, ctx, endpoint, nil, log)
			sessionFailure(t, ctx, session, "not reopened after 5 attempts")
			if gets := sentGets(log); gets != 6 {
				t.Errorf("FAIL %d GETs sent, want the first and five reopens without an event", gets)
			}
			noReplay(t, front)
		})
	}
}
