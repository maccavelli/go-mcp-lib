package transporthandle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// replyGuard bounds a wait for an entry to end. It is a hang guard taken
// from the test binary's deadline, never a speed assertion.
func replyGuard(t *testing.T) time.Duration {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline) - 10*time.Second; remaining > 0 {
			return remaining
		}
		// Within 10 s of the binary's deadline no wait may outlast it: a
		// failure line, not go test's panic, must be what ends the run.
		return 0
	}
	return 10 * time.Minute
}

// open reports, without waiting, whether entry has not ended.
func open(entry *replyEntry) bool {
	select {
	case <-entry.Done():
		return false
	default:
		return true
	}
}

// awaitEnded waits for entry to end under the hang guard.
func awaitEnded(t *testing.T, entry *replyEntry) bool {
	t.Helper()
	timer := time.NewTimer(replyGuard(t))
	defer timer.Stop()
	select {
	case <-entry.Done():
		return true
	case <-timer.C:
		return false
	}
}

// begin starts one entry in failure's ledger for the call ID written as wire,
// keyed as the transport keys it (R50).
func begin(t *testing.T, failure *Failure, wire string) *replyEntry {
	t.Helper()
	key, ok := replyKey([]byte(wire))
	if !ok {
		t.Fatalf("FAIL fixture: ID %s has no ledger key", wire)
	}
	return failure.ledger().begin(key)
}

// pending reports the entries not yet ended in failure's own ledger.
func pending(failure *Failure) int { return failure.ledger().pendingCount() }

// pipeWriter is a guarded stream writer over an io.Pipe whose far end is
// drained, so a write returns once its frame has been read.
func pipeWriter(t *testing.T, bounds limits, failure *Failure) *frameWriter {
	t.Helper()
	reader, writer := io.Pipe()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		_, _ = io.Copy(io.Discard, reader)
	}()
	t.Cleanup(func() { _ = writer.Close(); <-drained })
	return &frameWriter{source: writer, limits: bounds, failure: failure}
}

func writeFrame(t *testing.T, w *frameWriter, name string, frame []byte) {
	t.Helper()
	if _, err := w.Write(joined(frame, newline)); err != nil {
		t.Errorf("FAIL %s: write: %v", name, err)
	}
}

// serverReader is the guarded stream reader of a server carrier whose failure
// tracks replies (R49), over frames; with track false it is a client
// carrier's reader.
func serverReader(t *testing.T, failure *Failure, track bool, frames ...[]byte) *frameReader {
	t.Helper()
	if track {
		failure.TrackReplies()
	}
	var input bytes.Buffer
	for _, frame := range frames {
		input.Write(frame)
		input.WriteByte('\n')
	}
	return newFrameReader(context.Background(), io.NopCloser(&input), defaults(t), failure, false, false)
}

func readCall(t *testing.T, reader *frameReader, name string) {
	t.Helper()
	if _, err := reader.frame(); err != nil {
		t.Fatalf("FAIL %s: reading a frame: %v", name, err)
	}
}

const notificationFrame = `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"t","progress":1}}`

func callFrame(t *testing.T, id string) []byte { return paddedRequest(t, id, 300) }

func cancelFrame(requestID string) []byte {
	return []byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":` + requestID + `}}`)
}

// 0029 R31, R47, R48: an entry ends when a guarded writer has written a reply
// with its request ID, or when its carrier closes; never at a request, a
// notification or another ID's reply. Entries are counted per key; a mark
// with no entry is dropped. "Stays open" is checked without waiting after
// the write has returned; every wait for an end is bounded by a hang guard.
func TestReplyLedgerMarksWrittenOrClosed(t *testing.T) {
	t.Run("stream", func(t *testing.T) {
		bounds := defaults(t)
		bounds.frame = 512
		failure := NewFailure()
		w := pipeWriter(t, bounds, failure)
		entry := begin(t, failure, "7")
		writeFrame(t, w, "other-id", paddedResponse(t, "8", 200))
		if !open(entry) {
			t.Errorf("FAIL stream: a reply with another ID ended the entry")
		}
		writeFrame(t, w, "request", paddedRequest(t, "7", 300))
		if !open(entry) {
			t.Errorf("FAIL stream: a request with the same ID ended the entry")
		}
		writeFrame(t, w, "notification", []byte(notificationFrame))
		if !open(entry) {
			t.Errorf("FAIL stream: a notification ended the entry")
		}
		// An oversized reply is replaced by the transport's error reply for the
		// same ID; that reply, once written, ends the entry.
		writeFrame(t, w, "oversized", paddedResponse(t, "7", 2048))
		if !awaitEnded(t, entry) {
			t.Errorf("FAIL stream: the oversize reply for ID 7 was written and the entry is still open")
		}
		named := begin(t, failure, `"abc"`)
		writeFrame(t, w, "string-id", paddedResponse(t, `"abc"`, 200))
		if !awaitEnded(t, named) {
			t.Errorf("FAIL stream: the reply for ID \"abc\" was written and the entry is still open")
		}
	})

	httpGuard := func(t *testing.T, contentType string) (*responseGuard, *httptest.ResponseRecorder) {
		t.Helper()
		recorder := httptest.NewRecorder()
		scope := newResponseScope(recorder)
		guard := &responseGuard{target: recorder, header: make(http.Header), limits: defaults(t), failure: NewFailure(),
			cancel: func() {}, scope: scope, requestID: []byte("5")}
		guard.header.Set("Content-Type", contentType)
		if err := scope.claim(guard, false); err != nil {
			t.Fatalf("FAIL fixture scope: %v", err)
		}
		t.Cleanup(scope.finish)
		return guard, recorder
	}

	t.Run("http-json", func(t *testing.T) {
		guard, recorder := httpGuard(t, "application/json")
		entry := begin(t, guard.failure, "5")
		body := paddedResponse(t, "5", 300)
		if n, err := guard.Write(body); n != len(body) || err != nil {
			t.Fatalf("FAIL http-json: write %d, %v", n, err)
		}
		if !open(entry) {
			t.Errorf("FAIL http-json: the entry ended when write buffered the JSON body, before it was written")
		}
		guard.finish()
		if recorder.Body.Len() != len(body) {
			t.Errorf("FAIL http-json: body not written: %d bytes", recorder.Body.Len())
		}
		if !awaitEnded(t, entry) {
			t.Fatal("FAIL http-json: the JSON body was written and the entry is still open")
		}
		if closed := guard.failure.ledger().endedByClose; closed != 0 {
			t.Errorf("FAIL http-json: the entry ended by the exchange's close, not by the mark after the body was written")
		}
	})

	t.Run("http-sse", func(t *testing.T) {
		guard, recorder := httpGuard(t, "text/event-stream")
		entry := begin(t, guard.failure, "5")
		other := begin(t, guard.failure, "6")
		event := joined([]byte("event: message\ndata: "), paddedResponse(t, "5", 300), []byte("\n\n"))
		if n, err := guard.Write(event); n != len(event) || err != nil {
			t.Fatalf("FAIL http-sse: write %d, %v", n, err)
		}
		if recorder.Body.Len() == 0 {
			t.Errorf("FAIL http-sse: event not written")
		}
		if !awaitEnded(t, entry) {
			t.Fatal("FAIL http-sse: the SSE event carrying the reply was written and the entry is still open")
		}
		if closed := guard.failure.ledger().endedByClose; closed != 0 {
			t.Errorf("FAIL http-sse: the entry ended by the exchange's close, not by the mark")
		}
		if !open(other) {
			t.Errorf("FAIL http-sse: the reply for ID 5 ended the entry for ID 6")
		}
	})

	t.Run("closed", func(t *testing.T) {
		for name, finish := range map[string]func(*Failure){
			"fail":   func(f *Failure) { _ = f.Fail(errors.New("carrier cut")) },
			"finish": func(f *Failure) { f.Finish(nil) },
		} {
			failure := NewFailure()
			entry := begin(t, failure, "1")
			finish(failure)
			if !awaitEnded(t, entry) {
				t.Errorf("FAIL closed/%s: the carrier closed and the entry is still open", name)
			}
			if late := begin(t, failure, "2"); open(late) {
				t.Errorf("FAIL closed/%s: an entry begun after the carrier closed is open", name)
			}
		}
	})

	t.Run("unregistered-mark", func(t *testing.T) {
		failure := NewFailure()
		w := pipeWriter(t, defaults(t), failure)
		begin(t, failure, "1")
		writeFrame(t, w, "mark-before-entry", paddedResponse(t, "7", 200))
		entry := begin(t, failure, "7")
		if !open(entry) {
			t.Errorf("FAIL unregistered-mark: a mark written before the entry began ended it")
		}
	})

	t.Run("reused-id", func(t *testing.T) {
		failure := NewFailure()
		w := pipeWriter(t, defaults(t), failure)
		first := begin(t, failure, "7")
		second := begin(t, failure, "7")
		writeFrame(t, w, "first-reply", paddedResponse(t, "7", 200))
		if !awaitEnded(t, first) {
			t.Errorf("FAIL reused-id: the first reply did not end the first entry")
		}
		if !open(second) {
			t.Errorf("FAIL reused-id: one reply ended both entries of ID 7")
		}
		writeFrame(t, w, "second-reply", paddedResponse(t, "7", 200))
		if !awaitEnded(t, second) {
			t.Errorf("FAIL reused-id: the second reply did not end the second entry")
		}
	})

	t.Run("empty-after-many", func(t *testing.T) {
		failure := NewFailure()
		w := pipeWriter(t, defaults(t), failure)
		for i := range 1000 {
			begin(t, failure, strconv.Itoa(i))
			writeFrame(t, w, "reply-"+strconv.Itoa(i), paddedResponse(t, strconv.Itoa(i), 120))
		}
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL empty-after-many: %d entries still pending after 1,000 replies were written", count)
		}
	})

	t.Run("concurrent", func(t *testing.T) {
		failure := NewFailure()
		w := pipeWriter(t, defaults(t), failure)
		var group sync.WaitGroup
		for i := range 16 {
			group.Go(func() {
				entry := begin(t, failure, strconv.Itoa(100+i))
				if _, err := w.Write(joined(paddedResponse(t, strconv.Itoa(100+i), 150), newline)); err != nil {
					t.Errorf("FAIL concurrent %d: write: %v", i, err)
					return
				}
				if !awaitEnded(t, entry) {
					t.Errorf("FAIL concurrent %d: the reply was written and the entry is still open", i)
				}
			})
		}
		group.Wait()
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL concurrent: %d entries still pending", count)
		}
	})

	// R49: a server-carrier reader begins the entry before Read returns; a
	// client-carrier reader begins none.
	t.Run("server-begin", func(t *testing.T) {
		failure := NewFailure()
		readCall(t, serverReader(t, failure, true, callFrame(t, "7")), "server")
		if count := pending(failure); count != 1 {
			t.Errorf("FAIL server-begin: %d entries pending after a server-carrier reader read one call, want 1", count)
		}
		client := NewFailure()
		readCall(t, serverReader(t, client, false, callFrame(t, "7")), "client")
		if count := pending(client); count != 0 {
			t.Errorf("FAIL server-begin: a client-carrier reader began %d entries, want 0", count)
		}
	})

	t.Run("listen-excluded", func(t *testing.T) {
		listen := []byte(`{"jsonrpc":"2.0","id":3,"method":"subscriptions/listen","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`)
		failure := NewFailure()
		readCall(t, serverReader(t, failure, true, listen), "listen")
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL listen-excluded: a stream listen began %d entries, want 0", count)
		}
		serveFixture(t, string(listen), "", true, func(ledger *Failure) {
			if count := pending(ledger); count != 0 {
				t.Errorf("FAIL listen-excluded: a listen exchange began %d entries, want 0", count)
			}
		})
		serveFixture(t, string(listen), "", false, func(ledger *Failure) {
			if count := pending(ledger); count != 0 {
				t.Errorf("FAIL listen-excluded: a listen call in a non-listen exchange began %d entries, want 0", count)
			}
		})
	})

	t.Run("http-begin", func(t *testing.T) {
		var seen int
		serveFixture(t, string(callFrame(t, "9")), "", false, func(ledger *Failure) { seen = pending(ledger) })
		if seen != 1 {
			t.Errorf("FAIL http-begin: %d entries pending when the SDK handler started, want 1", seen)
		}
	})

	t.Run("notification-and-response", func(t *testing.T) {
		nullID := []byte(`{"jsonrpc":"2.0","id":null,"method":"tools/call","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`)
		response := paddedResponse(t, "4", 200)
		failure := NewFailure()
		reader := serverReader(t, failure, true, []byte(notificationFrame), nullID, response)
		for _, name := range []string{"notification", "null-id", "response"} {
			readCall(t, reader, name)
		}
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL notification-and-response: a stream reader began %d entries, want 0", count)
		}
		for name, body := range map[string][]byte{"notification": []byte(notificationFrame), "null-id": nullID, "response": response} {
			serveFixture(t, string(body), "", false, func(ledger *Failure) {
				if count := pending(ledger); count != 0 {
					t.Errorf("FAIL notification-and-response/%s: serve began %d entries, want 0", name, count)
				}
			})
		}
	})

	t.Run("legacy-batch", func(t *testing.T) {
		batch := "[" + string(callFrame(t, "11")) + "," + string(callFrame(t, "12")) + "," + notificationFrame + "]"
		var begun int
		serveFixture(t, batch, "session-1", false, func(ledger *Failure) { begun = pending(ledger) })
		if begun != 2 {
			t.Errorf("FAIL legacy-batch: a batch of two calls and one notification began %d entries, want 2", begun)
		}
	})

	t.Run("reader-reused-id", func(t *testing.T) {
		failure := NewFailure()
		reader := serverReader(t, failure, true, callFrame(t, "7"), callFrame(t, "7"))
		readCall(t, reader, "first")
		readCall(t, reader, "second")
		if count := pending(failure); count != 2 {
			t.Errorf("FAIL reader-reused-id: %d entries pending after two calls with one ID, want 2", count)
		}
	})
}

// serveFixture runs one POST through guardedServer.serve with a handler that
// calls inspect with the exchange's failure when it starts. It returns the
// handler's response status.
func serveFixture(t *testing.T, body, session string, listen bool, inspect func(*Failure)) int {
	t.Helper()
	bounds := defaults(t)
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		inspect(FromContext(request.Context()))
		writer.WriteHeader(http.StatusAccepted)
	})
	server := guardedServer{next: next, bounds: bounds, exchanges: newExchangeIndex()}
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
	}
	recorder := httptest.NewRecorder()
	server.serve(recorder, request, []byte(body), listen, nil)
	return recorder.Code
}

// 0029 R51: a legacy POST carrying a batch begins one entry per call, each in
// the exchange's own ledger; in SSE mode each reply event ends one entry.
func TestLegacyBatchSSERepliesEndEntries(t *testing.T) {
	batch := "[" + string(paddedRequest(t, "11", 300)) + "," + string(paddedRequest(t, "12", 300)) + "]"
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		failure := FromContext(request.Context())
		if count := pending(failure); count != 2 {
			t.Errorf("FAIL legacy-batch: %d entries pending at the handler, want 2", count)
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		for _, id := range []string{"11", "12"} {
			event := joined([]byte("event: message\ndata: "), paddedResponse(t, id, 200), []byte("\n\n"))
			if _, err := writer.Write(event); err != nil {
				t.Errorf("FAIL legacy-batch: SSE write: %v", err)
			}
			want := 1
			if id == "12" {
				want = 0
			}
			if count := pending(failure); count != want {
				t.Errorf("FAIL legacy-batch: %d entries pending after the reply for %s, want %d", count, id, want)
			}
		}
	})
	server := guardedServer{next: next, bounds: defaults(t), exchanges: newExchangeIndex()}
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(batch)))
	request.Header.Set("Mcp-Session-Id", "session-1")
	server.serve(httptest.NewRecorder(), request, []byte(batch), false, nil)
}

// 0029 R49, R30: AwaitReplies returns true at once with nothing pending,
// calls onPending once, returns true after the last pending entry ends (on
// the own ledger, and on two exchanges indexed under one session ID), and
// returns false when its context is cancelled first. Ordering is by channels.
func TestReplyAwait(t *testing.T) {
	guard := func(t *testing.T) (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), replyGuard(t))
	}
	waitFor := func(t *testing.T, ctx context.Context, failure *Failure, session string) (<-chan bool, <-chan struct{}, *int) {
		calls := new(int)
		told := make(chan struct{}, 4)
		result := make(chan bool, 1)
		go func() {
			result <- failure.AwaitReplies(ctx, session, func() { *calls++; told <- struct{}{} })
		}()
		return result, told, calls
	}
	// awaitTold waits until the wait found an entry pending, under the hang
	// guard; a wait that returned first never found one.
	awaitTold := func(t *testing.T, ctx context.Context, told <-chan struct{}, result <-chan bool) bool {
		t.Helper()
		select {
		case <-told:
			return true
		case got := <-result:
			t.Errorf("FAIL await: returned %v without finding the pending entry", got)
		case <-ctx.Done():
			t.Errorf("FAIL await: onPending not called before the hang guard ended")
		}
		return false
	}

	t.Run("nothing-pending", func(t *testing.T) {
		failure := NewFailure()
		called := false
		if !failure.AwaitReplies(cancelled(), "", func() { called = true }) || called {
			t.Errorf("FAIL await: nothing pending must return true without calling onPending (called=%v)", called)
		}
	})

	t.Run("own-ledger", func(t *testing.T) {
		ctx, cancel := guard(t)
		defer cancel()
		failure := NewFailure()
		begin(t, failure, "1")
		second := begin(t, failure, "2")
		result, told, calls := waitFor(t, ctx, failure, "")
		if !awaitTold(t, ctx, told, result) {
			return
		}
		w := pipeWriter(t, defaults(t), failure)
		writeFrame(t, w, "reply-1", paddedResponse(t, "1", 200))
		select {
		case <-result:
			t.Fatal("FAIL await: returned with an entry still pending")
		default:
		}
		_ = second
		writeFrame(t, w, "reply-2", paddedResponse(t, "2", 200))
		if !<-result || *calls != 1 {
			t.Errorf("FAIL await: want true after the last entry ended with onPending once, calls=%d", *calls)
		}
	})

	t.Run("indexed-exchanges", func(t *testing.T) {
		ctx, cancel := guard(t)
		defer cancel()
		index := newExchangeIndex()
		context1 := NewFailure()
		context1.exchanges = index
		one, two := NewFailure(), NewFailure()
		one.exchanges, two.exchanges = index, index
		first, second := begin(t, one, "5"), begin(t, two, "6")
		index.publish("s", one)
		index.publish("s", two)
		if context1.AwaitReplies(cancelled(), "other-session", nil) != true {
			t.Errorf("FAIL await: an exchange of another session must not be waited for")
		}
		result, told, calls := waitFor(t, ctx, context1, "s")
		if !awaitTold(t, ctx, told, result) {
			return
		}
		one.markReply(json.RawMessage("5"))
		if !awaitEnded(t, first) {
			t.Fatal("FAIL await: mark did not end the first exchange's entry")
		}
		select {
		case <-result:
			t.Fatal("FAIL await: returned while the second exchange still had an entry pending")
		default:
		}
		two.markReply(json.RawMessage("6"))
		if !awaitEnded(t, second) {
			t.Fatal("FAIL await: mark did not end the second exchange's entry")
		}
		if !<-result || *calls != 1 {
			t.Errorf("FAIL await: want true once both exchanges' entries ended, with onPending once, calls=%d", *calls)
		}
	})

	t.Run("retired-exchange", func(t *testing.T) {
		ctx, cancel := guard(t)
		defer cancel()
		index := newExchangeIndex()
		owner, exchange := NewFailure(), NewFailure()
		owner.exchanges, exchange.exchanges = index, index
		begin(t, exchange, "5")
		index.publish("s", exchange)
		result, told, _ := waitFor(t, ctx, owner, "s")
		if !awaitTold(t, ctx, told, result) {
			return
		}
		index.retire("s", exchange)
		if !<-result {
			t.Errorf("FAIL await: a retired exchange must no longer be waited for")
		}
	})

	t.Run("context-first", func(t *testing.T) {
		failure := NewFailure()
		begin(t, failure, "1")
		if failure.AwaitReplies(cancelled(), "", nil) {
			t.Errorf("FAIL await: a cancelled context with an entry pending must return false")
		}
	})
}

// 0029 R55: a server-carrier stream reader that admits notifications/cancelled
// ends the oldest pending entry of the call it names, keyed by R50.
func TestReplyCancelEndsEntry(t *testing.T) {
	t.Run("cancel-ends-entry", func(t *testing.T) {
		failure := NewFailure()
		reader := serverReader(t, failure, true, callFrame(t, "7"), cancelFrame("7"))
		readCall(t, reader, "call")
		readCall(t, reader, "cancel")
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL cancel-ends-entry: %d entries pending after the cancel with no reply, want 0", count)
		}
		if !failure.AwaitReplies(cancelled(), "", nil) {
			t.Errorf("FAIL cancel-ends-entry: AwaitReplies must return true at once")
		}
	})

	t.Run("cancel-then-late-reply", func(t *testing.T) {
		failure := NewFailure()
		reader := serverReader(t, failure, true, callFrame(t, "7"), cancelFrame("7"), callFrame(t, "7"))
		readCall(t, reader, "call")
		readCall(t, reader, "cancel")
		w := pipeWriter(t, defaults(t), failure)
		writeFrame(t, w, "late-reply", paddedResponse(t, "7", 200))
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL cancel-then-late-reply: %d entries pending, want 0", count)
		}
		readCall(t, reader, "second call")
		if count := pending(failure); count != 1 {
			t.Errorf("FAIL cancel-then-late-reply: the late reply's mark left something behind: %d pending after a new call, want 1", count)
		}
	})

	t.Run("cancel-reused-id", func(t *testing.T) {
		failure := NewFailure()
		reader := serverReader(t, failure, true, callFrame(t, "7"), callFrame(t, "7"), cancelFrame("7"), cancelFrame("7"))
		for _, name := range []string{"call 1", "call 2", "cancel 1"} {
			readCall(t, reader, name)
		}
		if count := pending(failure); count != 1 {
			t.Errorf("FAIL cancel-reused-id: %d pending after one cancel of two calls, want 1", count)
		}
		readCall(t, reader, "cancel 2")
		if count := pending(failure); count != 0 {
			t.Errorf("FAIL cancel-reused-id: %d pending after the second cancel, want 0", count)
		}
	})

	t.Run("cancel-id-forms", func(t *testing.T) {
		for _, form := range []struct {
			cancel, call string
			ends         bool
		}{
			{"1.0", "1", true}, {"1e0", "1", true}, {"-0", "0", true}, {`"1"`, "1", false}, {"1", `"1"`, false},
		} {
			failure := NewFailure()
			reader := serverReader(t, failure, true, callFrame(t, form.call), cancelFrame(form.cancel))
			readCall(t, reader, "call")
			readCall(t, reader, "cancel")
			want := 1
			if form.ends {
				want = 0
			}
			if count := pending(failure); count != want {
				t.Errorf("FAIL cancel-id-forms: cancel %s of call %s left %d pending, want %d", form.cancel, form.call, count, want)
			}
		}
	})

	t.Run("cancel-nothing", func(t *testing.T) {
		for name, cancel := range map[string]string{
			"absent": `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{}}`,
			"null":   string(cancelFrame("null")), "object": string(cancelFrame("{}")), "array": string(cancelFrame("[]")),
			"bool": string(cancelFrame("true")), "unknown": string(cancelFrame("99")),
		} {
			failure := NewFailure()
			reader := serverReader(t, failure, true, callFrame(t, "7"), []byte(cancel))
			readCall(t, reader, name+" call")
			readCall(t, reader, name+" cancel")
			if count := pending(failure); count != 1 {
				t.Errorf("FAIL cancel-nothing/%s: %d pending, want 1 (the cancel must end nothing)", name, count)
			}
		}
		// A cancel read before its call ends nothing and is not remembered.
		failure := NewFailure()
		reader := serverReader(t, failure, true, cancelFrame("7"), callFrame(t, "7"))
		readCall(t, reader, "early cancel")
		readCall(t, reader, "call")
		if count := pending(failure); count != 1 {
			t.Errorf("FAIL cancel-nothing/early: the later call has %d pending, want 1", count)
		}
		// A client-carrier reader ends nothing.
		client := NewFailure()
		begin(t, client, "7")
		readCall(t, serverReader(t, client, false, cancelFrame("7")), "client cancel")
		if count := pending(client); count != 1 {
			t.Errorf("FAIL cancel-nothing/client: %d pending after a client-carrier cancel, want 1", count)
		}
	})
}

func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// decodeKey computes the expected ledger key with the pinned go-sdk decoder:
// the ID of a call carrying raw (R50).
func decodeKey(t *testing.T, raw string) (string, bool) {
	t.Helper()
	message, err := jsonrpc.DecodeMessage([]byte(`{"jsonrpc":"2.0","id":` + raw + `,"method":"m"}`))
	if err != nil {
		return "", false
	}
	request, ok := message.(*jsonrpc.Request)
	if !ok || !request.ID.IsValid() {
		return "", false
	}
	return ReplyKey(request.ID.Raw()), true
}

// 0029 R50: one function keys begin, mark and cancel by go-sdk's own reading
// of the ID. Expected keys are computed by the pinned decoder, so the table is
// right on every pin.
func TestReplyKeyMatchesWireID(t *testing.T) {
	forms := []string{"1", "1.0", "1e0", "1.5", "-0", "9007199254740993", "9223372036854775808", `"1"`, `"abc"`, `"<a&b>"`, `"é"`, `"\u00e9"`}
	for _, raw := range forms {
		want, wantOK := decodeKey(t, raw)
		got, ok := replyKey([]byte(raw))
		if got != want || ok != wantOK {
			t.Errorf("FAIL reply key %s: got %q (%v), the pinned decoder reads %q (%v)", raw, got, ok, want, wantOK)
		}
	}
	for _, raw := range []string{"null", "true", "{}", "[]", ""} {
		if key, ok := replyKey([]byte(raw)); ok {
			t.Errorf("FAIL reply key %s: got %q, want no key", raw, key)
		}
	}
	// 1, 1.0 and 1e0 are one ID; "1" is another.
	one, _ := replyKey([]byte("1"))
	for _, same := range []string{"1.0", "1e0", "1.5"} {
		if key, _ := replyKey([]byte(same)); key != one {
			t.Errorf("FAIL reply key: %s keys as %q, want %q (go-sdk reads it as 1)", same, key, one)
		}
	}
	if key, _ := replyKey([]byte(`"1"`)); key == one {
		t.Errorf("FAIL reply key: the string \"1\" keys like the number 1")
	}
	// The forms whose key differs from their raw bytes on every pin: keying by
	// the compacted raw bytes would leave an entry pending after its reply.
	for _, raw := range []string{"1.0", "1e0", "1.5", "-0"} {
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if key, _ := replyKey([]byte(raw)); key == compact.String() {
			t.Errorf("FAIL reply key %s: equals its raw bytes %q, so a reply with another form of the ID would miss it", raw, key)
		}
	}
}
