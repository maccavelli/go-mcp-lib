package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// noticeFront forwards to the legacy peer and records, as the server sees
// them, the IDs of the client's tools/call requests and of the requests
// notifications/cancelled names. It can also stand in for the server: it
// holds the GET stream itself and sends a server-to-client ping on it, it can
// stall the client's reply to that ping, and it can stall every
// notifications/cancelled POST.
type noticeFront struct {
	next http.Handler
	// stallReply holds the client's reply to an injected ping until the
	// request's context ends.
	stallReply bool
	// stallNotices holds each notifications/cancelled until the request's
	// context ends, and answers DELETE itself.
	stallNotices bool
	// holdGet answers GET itself, with a stream that carries injected pings.
	holdGet bool
	inject  chan string

	mu         sync.Mutex
	calls      []string
	notices    []string
	replies    int
	repliesEnd int
}

func (f *noticeFront) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet && f.holdGet {
		writer.Header().Set("Content-Type", "text/event-stream")
		writer.WriteHeader(http.StatusOK)
		// A priming event: each stream delivers one, so the client's Timeout
		// cutting it is an ordinary reopen, never a failed attempt (FA37j).
		_, _ = io.WriteString(writer, "id: primed\ndata:\n\n")
		_ = http.NewResponseController(writer).Flush()
		for {
			select {
			case id := <-f.inject:
				_, _ = fmt.Fprintf(writer, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"method\":\"ping\"}\n\n", id)
				_ = http.NewResponseController(writer).Flush()
			case <-request.Context().Done():
				return
			}
		}
	}
	if request.Method == http.MethodDelete && f.stallNotices {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	body, _ := io.ReadAll(request.Body)
	request.Body = io.NopCloser(bytes.NewReader(body))
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			RequestID json.RawMessage `json:"requestId"`
		} `json:"params"`
	}
	if request.Method != http.MethodPost || json.Unmarshal(body, &message) != nil {
		f.next.ServeHTTP(writer, request)
		return
	}
	switch {
	case message.Method == "tools/call":
		f.mu.Lock()
		f.calls = append(f.calls, string(message.ID))
		f.mu.Unlock()
	case message.Method == "notifications/cancelled":
		f.mu.Lock()
		f.notices = append(f.notices, string(message.Params.RequestID))
		f.mu.Unlock()
		if f.stallNotices {
			<-request.Context().Done()
			return
		}
	case message.Method == "" && f.stallReply:
		// The client's reply to the injected ping.
		f.mu.Lock()
		f.replies++
		f.mu.Unlock()
		<-request.Context().Done()
		f.mu.Lock()
		f.repliesEnd++
		f.mu.Unlock()
		return
	}
	f.next.ServeHTTP(writer, request)
}

func (f *noticeFront) seen() (calls, notices []string, replies, repliesEnded int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls), slices.Clone(f.notices), f.replies, f.repliesEnd
}

// noticeGoroutines counts goroutines running the library's cancel notice.
func noticeGoroutines() int {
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
		if strings.Contains(stack, "transporthandle/cancel_notice.go") {
			count++
		}
	}
	return count
}

// FA38d-1: a reply the client returns to a server request is never named in
// a notifications/cancelled, even when its POST outlives the client's
// Timeout. The server's request IDs are not the client's: the client's own
// later request with the same numeric ID is still cancelled with one notice
// that reaches the server, and the session survives.
func TestClientReplyTimeoutSendsNoCancel(t *testing.T) {
	front := &noticeFront{next: proxyTo(t, startPeerHTTP(t)), stallReply: true, holdGet: true, inject: make(chan string, 1)}
	listener := httptest.NewServer(front)
	t.Cleanup(listener.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	log := &httpLog{}
	client := recordingClient(log)
	client.Timeout = time.Second
	session := connectEra(t, ctx, "legacy", listener.URL+"/mcp", client, log)
	callEcho(t, ctx, session, "first")
	calls, _, _, _ := front.seen()
	if len(calls) != 1 {
		t.Fatalf("FAIL want one tools/call so far, got %v", calls)
	}
	var first int
	if _, err := fmt.Sscan(calls[0], &first); err != nil {
		t.Fatalf("FAIL tools/call ID %q is not a number: %v", calls[0], err)
	}
	// The server's ping takes the ID the client's next request will have.
	next := fmt.Sprint(first + 1)
	front.inject <- next
	if !waitFor(10*time.Second, func() bool { _, _, _, ended := front.seen(); return ended >= 1 }) {
		t.Fatal("FAIL the client's reply to the ping did not outlive its Timeout")
	}
	if waitFor(time.Second, func() bool { _, notices, _, _ := front.seen(); return len(notices) != 0 }) {
		_, notices, _, _ := front.seen()
		t.Errorf("FAIL a reply to a server request was named in notifications/cancelled: %v", notices)
	}
	if err := session.Err(); err != nil {
		t.Errorf("FAIL the reply's Timeout ended the session: %v", err)
	}
	endedCall(t, ctx, session, "deadline")
	calls, _, _, _ = front.seen()
	if len(calls) < 2 || calls[1] != next {
		t.Fatalf("FAIL the ended call's ID %v is not %s; the fixture's ID assumption failed", calls, next)
	}
	if !waitFor(5*time.Second, func() bool { _, notices, _, _ := front.seen(); return slices.Contains(notices, next) }) {
		_, notices, _, _ := front.seen()
		t.Errorf("FAIL the client's own request %s was not cancelled at the server: %v", next, notices)
	}
	if waitFor(time.Second, func() bool { _, notices, _, _ := front.seen(); return len(notices) > 1 }) {
		_, notices, _, _ := front.seen()
		t.Errorf("FAIL want one notifications/cancelled, got %v", notices)
	}
	if err := session.Close(); err != nil {
		t.Errorf("FAIL close: %v", err)
	}
}

// FA38d-1: the library's notice is sent off the caller's path. Against a
// notice endpoint that never answers, a call returns promptly after its
// deadline, Close is prompt, and no notice goroutine is left behind.
func TestClientCancelNoticeOffCallerPath(t *testing.T) {
	front := &noticeFront{next: proxyTo(t, startPeerHTTP(t)), stallNotices: true}
	listener := httptest.NewServer(front)
	t.Cleanup(listener.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	log := &httpLog{}
	session := connectEra(t, ctx, "legacy", listener.URL+"/mcp", recordingClient(log), log)
	before := noticeGoroutines()
	callCtx, callCancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer callCancel()
	started := time.Now()
	_, err := session.CallTool(callCtx, "slow", map[string]any{"ms": 10000})
	if elapsed := time.Since(started); err == nil || elapsed > time.Second {
		t.Errorf("FAIL a 300 ms call returned after %s (%v); its notice must not delay it", elapsed, err)
	}
	if !waitFor(5*time.Second, func() bool { _, notices, _, _ := front.seen(); return len(notices) == 1 }) {
		_, notices, _, _ := front.seen()
		t.Errorf("FAIL want the one notice sent, got %v", notices)
	}
	started = time.Now()
	if err := session.Close(); err != nil {
		t.Errorf("FAIL close: %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("FAIL Close waited %s behind a stalled notice", elapsed)
	}
	if !waitFor(3*time.Second, func() bool { return noticeGoroutines() <= before }) {
		t.Errorf("FAIL %d notice goroutines left after Close (before the call: %d)", noticeGoroutines(), before)
	}
}
