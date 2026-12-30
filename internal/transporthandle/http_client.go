package transporthandle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPClientOptions preserve application-owned HTTP/TLS/auth behavior.
type HTTPClientOptions struct {
	Client *http.Client
	Limits Limits
}

// HTTPClient constructs one guarded SDK transport: modern stateless POSTs, or
// a legacy session (with its GET stream and DELETE) after the probe selects it.
func HTTPClient(endpoint string, options *HTTPClientOptions) (Handle, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return Handle{}, errors.New("transport: absolute HTTP(S) endpoint without userinfo or fragment required")
	}
	var owned HTTPClientOptions
	if options != nil {
		owned = *options
	}
	bounds, err := resolveLimits(owned.Limits)
	if err != nil {
		return Handle{}, err
	}
	client := http.Client{}
	if owned.Client != nil {
		client = *owned.Client
	}
	parent := client.Transport
	if parent == nil {
		parent = http.DefaultTransport
	}
	failure := NewFailure()
	era := NewEra(nil)
	raw := NewRawResults()
	checked := &checkedRoundTripper{next: parent, limits: bounds, failure: failure, era: era, raw: raw}
	client.Transport = checked
	redirect := client.CheckRedirect
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if !strings.EqualFold(request.URL.Scheme, u.Scheme) || !strings.EqualFold(request.URL.Host, u.Host) {
			return failure.Fail(rejection("cross-origin redirect rejected"))
		}
		if redirect != nil {
			return redirect(request, via)
		}
		if len(via) >= 10 {
			return errors.New("transport: redirect limit exceeded")
		}
		return nil
	}
	// FA37f: a legacy GET stream reopen is the library's own request, sent as
	// the application's client would send it: same transport, redirect policy,
	// cookie jar and Timeout.
	checked.get = &http.Client{Transport: parent, CheckRedirect: client.CheckRedirect, Jar: client.Jar, Timeout: client.Timeout}
	// The SDK opens the standalone GET stream only on legacy sessions; the
	// guarded round tripper admits GET only there (FA34).
	source := &sdk.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &client, MaxEventSize: bounds.event}
	handle := New(&guardedTransport{source: source, failure: failure})
	handle.state.failure, handle.state.era, handle.state.raw = failure, era, raw
	handle.state.origin = strings.ToLower(u.Scheme + "://" + u.Host)
	discover := func(ctx context.Context, params []byte) error { return httpDiscover(ctx, &client, endpoint, params) }
	handle.state.discover.Store(&discover)
	return handle, nil
}

// httpDiscover sends one stateless server/discover request (FA15). Modern
// HTTP requests are independent, so the probe needs no session.
func httpDiscover(ctx context.Context, client *http.Client, endpoint string, params []byte) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": probeID(), "method": "server/discover", "params": json.RawMessage(params)})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", protocol.ProtocolRevision)
	request.Header.Set("Mcp-Method", "server/discover")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	reply, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("transport: probe answered HTTP %d", response.StatusCode)
	}
	if mediaType(response.Header.Get("Content-Type")) == "text/event-stream" {
		for line := range bytes.SplitSeq(reply, []byte("\n")) {
			if data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:")); ok {
				reply = bytes.TrimSpace(data)
			}
		}
	}
	var message struct {
		Result json.RawMessage `json:"result"`
		Error  *jsonrpc.Error  `json:"error"`
	}
	if err := json.Unmarshal(reply, &message); err != nil {
		return err
	}
	if message.Error != nil {
		return message.Error
	}
	if message.Result == nil {
		return rejection("probe reply has no result")
	}
	return nil
}

type checkedRoundTripper struct {
	next    http.RoundTripper
	limits  limits
	failure *Failure
	era     *Era
	raw     *RawResults
	// get is the application's client over the application's transport: every
	// legacy GET stream reopen goes through it (FA37f), as does the library's
	// own notifications/cancelled (FA38d-1).
	get *http.Client
	// cancels names each abandoned request in one notice only (FA38d-1).
	cancels cancelClaims
	// expiry starts the one drain watcher of an expiring session (0029 R65);
	// drainWatched, when set (tests only), closes as that watcher ends.
	expiry       sync.Once
	drainWatched chan struct{}
}

// errRequestsEnded is the cancel cause of a request a client close ended
// (0029 R66), told apart from the caller's own cancel (FA38d).
var errRequestsEnded = errors.New("transport: the client session closed")

// expire starts a legacy session's expiry, or joins the one already started,
// whichever 404 shows that the server no longer knows the session (0029 R64,
// R65). The first error is kept and returned with the channel that closes once
// the operations admitted before have finished. The transport then fails the
// session itself, so its end does not depend on the GET stream.
func (t *checkedRoundTripper) expire(err error) (drained <-chan struct{}, expired error) {
	drained = t.failure.Expire(err)
	t.expiry.Do(func() { go t.failWhenDrained(drained) })
	return drained, t.failure.Expired()
}

// failWhenDrained fails an expiring session as expired once its admitted
// operations have finished. A session that is closing by then is ended by its
// close (FA37d), and one that has already ended needs nothing.
func (t *checkedRoundTripper) failWhenDrained(drained <-chan struct{}) {
	if t.drainWatched != nil {
		defer close(t.drainWatched)
	}
	select {
	case <-drained:
	case <-t.failure.Done():
		return
	}
	if t.failure.LocalClosing() {
		return
	}
	_ = t.failure.Fail(t.failure.Expired())
}

// sessionRequest reports a 404 to a request of a legacy session that carries
// the session ID: go-sdk takes it as the session's end unless its body is a
// JSON-RPC error response (go-sdk mcp/streamable.go checkResponse; 0029 R65).
func (t *checkedRoundTripper) sessionRequest(request *http.Request, status int) bool {
	return status == http.StatusNotFound && t.era.Legacy() && request.Header.Get("Mcp-Session-Id") != ""
}

// errorResponse reports a JSON-RPC error response, as go-sdk decodes one.
func errorResponse(body []byte) bool {
	message, err := jsonrpc.DecodeMessage(body)
	response, ok := message.(*jsonrpc.Response)
	return err == nil && ok && response.Error != nil
}

// closedError is the result of a request a client close ended (0029 R66):
// the session's own error, which the close has recorded.
func (t *checkedRoundTripper) closedError(cause error) error {
	if err := t.failure.Err(); err != nil {
		return err
	}
	return &Error{Kind: ErrInterrupted, Cause: errors.Join(errRequestsEnded, cause), Message: "client session closed", OutcomeUnknown: true}
}

func readBody(body io.ReadCloser, limit int) (data []byte, returned error) {
	if body == nil {
		return nil, rejection("message body is required")
	}
	defer func() { returned = errors.Join(returned, body.Close()) }()
	data, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, &Error{Kind: ErrLimit, Message: "HTTP body limit exceeded"}
	}
	return data, nil
}

func mediaType(value string) string {
	name, _, err := mime.ParseMediaType(value)
	if err != nil {
		return ""
	}
	return strings.ToLower(name)
}

func (t *checkedRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := t.failure.Err(); err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, err
	}
	if expired := t.failure.Expired(); expired != nil {
		return t.afterExpiry(request, expired)
	}
	legacy := t.era.Legacy()
	if request.Method != http.MethodPost {
		// A legacy session opens the GET server-to-client stream and ends with
		// DELETE (2025-11-25 transport); a modern connection is POST-only.
		if legacy && request.Method == http.MethodGet {
			return t.legacyStream(request)
		}
		if !legacy && request.Method == http.MethodDelete {
			// FA36: a modern connection has no session to end. The SDK sends
			// DELETE from inside its own Close, so the answer is a local empty
			// 2xx: recording a failure here would re-enter that Close. The
			// carrier's own close has started (0029 R2).
			t.failure.MarkCloseStarted()
			if request.Body != nil {
				_ = request.Body.Close()
			}
			return &http.Response{StatusCode: http.StatusNoContent, Status: "204 No Content", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
				Header: http.Header{}, Body: http.NoBody, Request: request}, nil
		}
		if !legacy || request.Method != http.MethodDelete {
			if request.Body != nil {
				_ = request.Body.Close()
			}
			return nil, t.failure.Fail(rejection("modern MCP requires POST; legacy replay is unavailable"))
		}
		// The SDK sends DELETE from inside its connection Close, so its outcome
		// is returned without recording a connection failure: that would
		// re-enter the closing connection. The carrier's own close has started:
		// a client close's drain bound waits for the DELETE (0029 R2).
		t.failure.MarkCloseStarted()
		response, err := t.next.RoundTrip(request.Clone(request.Context()))
		if err == nil && response.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, int64(t.limits.frame)))
		}
		return response, err
	}
	// The limit applies to the body actually sent, after the private FA25
	// marker is stripped; the read allows for the marker.
	body, err := readBody(request.Body, t.limits.frame+t.raw.allowance())
	if errors.Is(err, ErrLimit) {
		// FA21: an outbound request over the limit fails that request only;
		// nothing was sent and the connection survives.
		return nil, oversizeLimitError()
	}
	if err != nil {
		return nil, t.failure.Fail(err)
	}
	if body, err = t.raw.strip(body); err != nil {
		return nil, t.failure.Fail(err)
	}
	if len(body) > t.limits.frame || overValueCap(body) {
		return nil, oversizeLimitError()
	}
	message, err := t.limits.check(body, t.era, true)
	if err != nil {
		return nil, t.failure.Fail(err)
	}
	if legacy && message.Method == "notifications/cancelled" {
		if id := cancelledRequest(body); id != nil && !t.cancels.claim(id) {
			// FA38d-1: the library already named this request; go-sdk's own
			// notice is not sent a second time.
			return acceptedLocally(request), nil
		}
	}
	if message.Method == "initialize" {
		if body, err = t.era.rewriteInitialize(body); err != nil {
			return nil, t.failure.Fail(err)
		}
	} else if !legacy {
		if err := requestHeaders(request, message); err != nil {
			return nil, t.failure.Fail(err)
		}
	}
	// A message without a method is the client's response to a server
	// request: its ID is the server's, so it is never named in a cancel
	// notice (FA38d-1).
	var own json.RawMessage
	if message.Method != "" {
		own = message.ID
	}
	return t.forward(request, body, message.ID, own, message.Method == "server/discover")
}

// afterExpiry answers a request of an expired legacy session without sending
// it (0029 R64): the server would answer 404, on which go-sdk fails the whole
// connection and the operations still in flight with it. A call fails alone
// with the expiry error; a notification, a response to a server request and
// the DELETE are accepted locally.
func (t *checkedRoundTripper) afterExpiry(request *http.Request, expired error) (*http.Response, error) {
	switch request.Method {
	case http.MethodDelete:
		t.failure.MarkCloseStarted()
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return acceptedLocally(request), nil
	case http.MethodPost:
		body, err := readBody(request.Body, t.limits.frame+t.raw.allowance())
		if err != nil {
			return nil, expired
		}
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(body, &message) == nil && (message.Method == "" || len(message.ID) == 0) {
			return acceptedLocally(request), nil
		}
		return nil, expired
	}
	if request.Body != nil {
		_ = request.Body.Close()
	}
	return nil, expired
}

// legacyStream forwards a legacy session's GET stream (FA34). It never asks
// for a replay: SSE resumption is out of scope (FA12), so Last-Event-ID is
// dropped. Its events pass the same frame, event and legacy-era checks. An
// opened stream is reopened by the library when it ends (FA37). A first GET
// answered 401 or 403 fails the session at once (FA37g); any other refusal
// reaches go-sdk unchanged.
func (t *checkedRoundTripper) legacyStream(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.Header.Del("Last-Event-ID")
	response, err := t.next.RoundTrip(copy)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		return nil, err
	}
	if response == nil || response.Body == nil {
		return nil, rejection("HTTP response body missing")
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		// FA37g: an authorization refusal of the GET stream fails the session
		// at once, as on the protocol probe.
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, int64(t.limits.frame)))
		_ = response.Body.Close()
		return nil, t.failure.Fail(unauthorizedGet("the legacy GET stream", response.StatusCode))
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 && mediaType(response.Header.Get("Content-Type")) == "text/event-stream" {
		response.Body = t.openLegacyGet(copy, response.Body)
	}
	return response, nil
}

// forward sends one checked POST. id is the message's JSON-RPC ID; own is
// that ID only when the message is one of the client's own requests, and nil
// for a response to a server request.
//
// The request runs under its own context until its response body closes, so
// a client close can end it (0029 R66): from the send, through the headers and
// a JSON reply's read, to the end of an SSE response stream.
func (t *checkedRoundTripper) forward(request *http.Request, body []byte, id, own json.RawMessage, probe bool) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(request.Context())
	stop := context.AfterFunc(t.failure.requestsEnded(), func() { cancel(errRequestsEnded) })
	release := func() {
		stop()
		cancel(nil)
	}
	response, err := t.send(request, request.Clone(ctx), body, id, own, probe)
	if err != nil || response == nil || response.Body == nil {
		release()
		return response, err
	}
	response.Body = &releasingBody{ReadCloser: response.Body, release: release}
	return response, nil
}

// send is forward's one exchange, copy being the request under forward's
// context.
func (t *checkedRoundTripper) send(request, copy *http.Request, body []byte, id, own json.RawMessage, probe bool) (*http.Response, error) {
	if body != nil {
		copy.Body = io.NopCloser(bytes.NewReader(body))
		copy.ContentLength = int64(len(body))
	}
	response, err := t.next.RoundTrip(copy)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if ended := context.Cause(copy.Context()); errors.Is(ended, errRequestsEnded) {
			// 0029 R66: a client close ended the request; it is not the caller's
			// cancel, so no server is told.
			return nil, t.closedError(err)
		}
		if cause := requestEnded(copy.Context()); cause != nil && !probe && id != nil {
			// FA38d: the request's own context ended before the response
			// headers. Only this call ends, with that context's error; the
			// session goes on, and a legacy server is told of its own
			// abandoned request (FA38d-1).
			t.cancelRequest(copy, own, cause)
			return nil, errors.Join(cause, err)
		}
		interrupted := &Error{Kind: ErrInterrupted, Cause: err, Message: "HTTP transport failed", OutcomeUnknown: true}
		if t.failure.Expired() != nil {
			// 0029 R64: an expiring session is failed once its operations have
			// finished, so one of them dropped here fails alone.
			return nil, interrupted
		}
		if probe {
			t.era.ProbeFailed(interrupted)
		}
		return nil, t.failure.Fail(interrupted)
	}
	if response == nil || response.Body == nil {
		return nil, t.failure.Fail(rejection("HTTP response body missing"))
	}
	if !probe && t.sessionRequest(copy, response.StatusCode) {
		// 0029 R64, R65: a 404 handed to go-sdk would fail the whole
		// connection, and the calls still in flight with it. Whichever request's
		// 404 comes first starts the expiry; this call alone fails, and a
		// notification or a response is accepted locally. A JSON-RPC error
		// response, which go-sdk delivers as this call's own error, reaches it
		// unchanged.
		reply, readErr := readBody(response.Body, t.limits.frame)
		if readErr == nil && errorResponse(reply) {
			response.Body = io.NopCloser(bytes.NewReader(reply))
		} else {
			if errors.Is(context.Cause(copy.Context()), errRequestsEnded) {
				return nil, t.closedError(readErr)
			}
			_, expired := t.expire(&Error{Kind: sdk.ErrSessionMissing, Message: "legacy session expired: a request was answered HTTP 404"})
			if own == nil {
				return acceptedLocally(request), nil
			}
			return nil, expired
		}
	}
	if !t.era.handshaking() {
		// FA36: a modern exchange ignores Mcp-Session-Id. Removing it before
		// the SDK reads the response means it is never stored, so no later
		// request carries it and Close sends no DELETE.
		response.Header.Del("Mcp-Session-Id")
	}
	if response.StatusCode >= 500 && !probe {
		// A 5xx whose body is a JSON-RPC error response to this request is the
		// peer's answer to it, as go-sdk's checkResponse delivered it: it
		// reaches the SDK as an ordinary JSON response, so that call alone
		// fails with the peer's error.
		reply, err := readBody(response.Body, t.limits.frame)
		if err == nil && id != nil {
			if message, err := t.limits.check(reply, t.era, false); err == nil && message.Method == "" && message.Error != nil &&
				message.ID != nil && idKey(message.ID) == idKey(id) {
				answer := *response
				answer.StatusCode, answer.Status = http.StatusOK, "200 OK"
				answer.Header = response.Header.Clone()
				answer.Header.Set("Content-Type", "application/json")
				answer.ContentLength = int64(len(reply))
				answer.Body = io.NopCloser(bytes.NewReader(reply))
				return &answer, nil
			}
		}
		// Any other 5xx is a transport-level failure of this request, not a
		// tool error: the caller sees an interruption with an unknown
		// outcome. The -32005 cause keeps the SDK connection usable for later
		// requests.
		return nil, &Error{Kind: ErrInterrupted, Cause: errors.Join(rejectedByTransport, fmt.Errorf("HTTP %d", response.StatusCode)),
			Message: "HTTP server error; execution outcome may be unknown", OutcomeUnknown: true}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if !probe {
			return response, nil
		}
		// EI03/EI11: a 4xx without a recognized modern error body selects
		// legacy; 3xx, 401, 403, 407, 408, 429 and 5xx never do.
		reply, err := readBody(response.Body, t.limits.frame)
		if err != nil {
			t.era.ProbeFailed(&Error{Kind: ErrInterrupted, Cause: err, Message: "probe response unreadable"})
			return nil, t.failure.Fail(err)
		}
		t.era.probeHTTPRejection(response.StatusCode, reply)
		response.Body = io.NopCloser(bytes.NewReader(reply))
		return response, nil
	}
	switch mediaType(response.Header.Get("Content-Type")) {
	case "application/json":
		body, err := readBody(response.Body, t.limits.frame)
		if err != nil && errors.Is(context.Cause(copy.Context()), errRequestsEnded) {
			// 0029 R66: a client close ended the read; no server is told.
			return nil, t.closedError(err)
		}
		if cause := requestEnded(copy.Context()); err != nil && cause != nil && !probe && id != nil && !errors.Is(err, ErrLimit) {
			// FA38d: the request's own context ended mid-body. Only this call
			// ends, with that context's error, never as an interruption; a
			// legacy server is told (FA38d-1).
			t.cancelRequest(copy, own, cause)
			return nil, errors.Join(cause, err)
		}
		if err != nil && !probe && id != nil && !errors.Is(err, ErrLimit) {
			// FA38b: a body cut mid-body fails this request only, as an
			// interruption; the -32005 cause keeps the connection usable.
			return nil, &Error{Kind: ErrInterrupted, Cause: errors.Join(rejectedByTransport, err),
				Message: "HTTP response body interrupted; execution outcome may be unknown", OutcomeUnknown: true}
		}
		if err != nil {
			return nil, t.failure.Fail(err)
		}
		message, err := t.limits.check(body, t.era, false)
		if err != nil {
			return nil, t.failure.Fail(err)
		}
		if message.Method != "" {
			return nil, t.failure.Fail(rejection("HTTP call requires a response object"))
		}
		t.raw.record(message, body)
		response.Body = io.NopCloser(bytes.NewReader(body))
	case "text/event-stream":
		events := newFrameReader(request.Context(), response.Body, t.limits, t.failure, true, true)
		events.era, events.raw = t.era, t.raw
		if !probe {
			// FA38: a request's response stream stands alone, on both eras.
			events.request = id
			// FA38d-1: a stream ended by its request's own context tells a
			// legacy server.
			events.ended = func(cause error) { t.cancelRequest(copy, own, cause) }
		}
		response.Body = events
	default:
		if response.StatusCode != http.StatusAccepted {
			_ = response.Body.Close()
			return nil, t.failure.Fail(rejection("unsupported HTTP response media type"))
		}
	}
	return response, nil
}

// ContextFailure binds operation state without wrapping SDK connection objects.
type failureContextKey struct{}

// WithFailure preserves the state in SDK-derived request contexts.
func WithFailure(ctx context.Context, failure *Failure) context.Context {
	return context.WithValue(ctx, failureContextKey{}, failure)
}

// FromContext obtains state for callback-created owned connection views.
func FromContext(ctx context.Context) *Failure {
	value, _ := ctx.Value(failureContextKey{}).(*Failure)
	return value
}
