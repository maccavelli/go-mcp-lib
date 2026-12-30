package transporthandle

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPServerOptions are owned policy, with no SDK HTTP option alias.
type HTTPServerOptions struct {
	JSONResponse   bool
	Limits         Limits
	TrustedOrigins []string
	Middleware     func(http.Handler) http.Handler
	// LegacySessionTimeout expires a legacy (2025-11-25 and earlier) HTTP
	// session after this long idle; the client's next request is answered 404
	// and it starts a new session (FA33). Zero selects
	// DefaultLegacySessionTimeout; a negative value is rejected. Modern
	// requests are stateless and unaffected.
	LegacySessionTimeout time.Duration
}

// DefaultLegacySessionTimeout is the idle expiry of a legacy HTTP session.
const DefaultLegacySessionTimeout = 30 * time.Minute

func decodedHeader(value string) (string, error) {
	if strings.HasPrefix(value, "=?base64?") && strings.HasSuffix(value, "?=") {
		body, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSuffix(strings.TrimPrefix(value, "=?base64?"), "?="))
		if err != nil {
			return "", rejection("malformed encoded header")
		}
		return string(body), nil
	}
	return value, nil
}

func requestHeaders(request *http.Request, message *envelope) error {
	if message.Method == "" {
		return rejection("HTTP client responses are unavailable")
	}
	if mediaType(request.Header.Get("Content-Type")) != "application/json" {
		return rejection("application/json request required")
	}
	if request.Header.Get("MCP-Protocol-Version") != protocol.ProtocolRevision || request.Header.Get("Mcp-Method") != message.Method {
		return rejection("missing or mismatched revision/method header")
	}
	key := ""
	switch message.Method {
	case "tools/call", "prompts/get":
		key = "name"
	case "resources/read":
		key = "uri"
	}
	if key != "" {
		var name string
		header, err := decodedHeader(request.Header.Get("Mcp-Name"))
		if err != nil || json.Unmarshal(message.Params[key], &name) != nil || name == "" || header != name {
			return rejection("missing or mismatched name header")
		}
	}
	return nil
}

// HTTPHandler composes strict outer validation with the pinned SDK handlers.
// One endpoint serves both eras (EI06): an era dispatcher routes legacy
// traffic (stateful sessions, Mcp-Session-Id) to a stateful SDK handler and
// modern stateless requests to a stateless one, over the same SDK server.
// versions is the server's narrowing; nil serves every SDK revision.
func HTTPHandler(server *sdk.Server, versions []string, options *HTTPServerOptions) (http.Handler, error) {
	if server == nil {
		return nil, errors.New("transport: server is required")
	}
	served := NewEra(versions).Versions()
	legacyServed := slices.ContainsFunc(served, func(v string) bool { return !IsModernRevision(v) })
	var owned HTTPServerOptions
	if options != nil {
		owned = *options
		owned.TrustedOrigins = append([]string(nil), options.TrustedOrigins...)
	}
	bounds, err := resolveLimits(owned.Limits)
	if err != nil {
		return nil, err
	}
	protection := http.NewCrossOriginProtection()
	for _, origin := range owned.TrustedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}
	get := func(*http.Request) *sdk.Server { return server }
	modern := sdk.NewStreamableHTTPHandler(get, &sdk.StreamableHTTPOptions{
		Stateless: true, JSONResponse: owned.JSONResponse, MaxRequestBodyBytes: int64(bounds.frame), PropagateRequestCancellation: true,
	})
	// Legacy sessions follow the 2025-11-25 transport: an unknown session is
	// 404 (EI12); a disconnect is not a cancellation, while a
	// notifications/cancelled POST is accepted and cancels (EI14).
	legacyOptions, err := legacyHandlerOptions(owned, bounds)
	if err != nil {
		return nil, err
	}
	legacy := sdk.NewStreamableHTTPHandler(get, legacyOptions)
	next := http.Handler(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if routed, _ := request.Context().Value(legacyRouteKey{}).(bool); routed {
			legacy.ServeHTTP(writer, request)
			return
		}
		modern.ServeHTTP(writer, request)
	}))
	if owned.Middleware != nil {
		next = owned.Middleware(next)
		if next == nil {
			return nil, errors.New("transport: middleware returned nil handler")
		}
	}
	serveGuarded := guardedServer{next: next, bounds: bounds, exchanges: newExchangeIndex()}.serve
	checked := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body []byte
		if request.Method == http.MethodPost {
			if mediaType(request.Header.Get("Content-Type")) != "application/json" {
				http.Error(writer, "application/json required", http.StatusUnsupportedMediaType)
				return
			}
			// The body is bounded before routing and never truncated: an
			// oversized body is 413 on either era. net/http owns closing it.
			var err error
			body, err = io.ReadAll(http.MaxBytesReader(writer, request.Body, int64(bounds.frame)))
			if err != nil {
				if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
					writeRejection(writer, nil, &rpcRejection{status: http.StatusRequestEntityTooLarge, code: jsonrpc.CodeInvalidRequest, text: "request too large"})
					return
				}
				writeRejection(writer, nil, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeParseError, text: "request body unreadable"})
				return
			}
		}
		if legacyRoute(request, body) {
			if !legacyServed {
				id, rejection := legacyRejection(request, body, served)
				if rejection.status == http.StatusMethodNotAllowed {
					writer.Header().Set("Allow", "POST")
				}
				writeRejection(writer, id, rejection)
				return
			}
			if request.Method == http.MethodPost {
				// 0002 D02's strict raw-JSON checks stay on the legacy era.
				if err := bounds.raw(body, scanValueCap); err != nil {
					writeRejection(writer, nil, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeParseError, text: "Parse error"})
					return
				}
			}
			// Legacy responses pass the same guard as modern ones, checked
			// with the legacy-era policy (EI13, 0002 D02).
			serveGuarded(writer, request.WithContext(context.WithValue(request.Context(), legacyRouteKey{}, true)), body, false, legacyResponseEra(served, body, bounds))
			return
		}
		message, rejection := modernRejection(request, body, bounds, served)
		if rejection != nil {
			var id json.RawMessage
			if message != nil {
				id = message.ID
			}
			writeRejection(writer, id, rejection)
			return
		}
		serveGuarded(writer, request, body, message.Method == "subscriptions/listen", nil)
	})
	return protection.Handler(checked), nil
}

// legacyHandlerOptions configures the stateful SDK handler for legacy
// sessions. They follow the 2025-11-25 transport: an unknown session is 404
// (EI12); a disconnect is not a cancellation, while a notifications/cancelled
// POST is accepted and cancels (EI14). An idle session expires (FA33), so a
// crashed client's session does not live forever; an expired one answers 404
// like an unknown one.
func legacyHandlerOptions(owned HTTPServerOptions, bounds limits) (*sdk.StreamableHTTPOptions, error) {
	if owned.LegacySessionTimeout < 0 {
		return nil, errors.New("transport: legacy session timeout must not be negative")
	}
	idle := owned.LegacySessionTimeout
	if idle == 0 {
		idle = DefaultLegacySessionTimeout
	}
	return &sdk.StreamableHTTPOptions{JSONResponse: owned.JSONResponse, MaxRequestBodyBytes: int64(bounds.frame), SessionTimeout: idle}, nil
}

// legacyResponseEra is the policy state for one legacy HTTP exchange: an
// initialize request negotiates it; any other legacy request belongs to a
// session that already negotiated a legacy revision.
func legacyResponseEra(served []string, body []byte, bounds limits) *Era {
	era := NewEra(served)
	var frame struct {
		Method string `json:"method"`
	}
	if json.Unmarshal(body, &frame) == nil && frame.Method == "initialize" {
		if _, err := bounds.check(body, era, false); err == nil {
			return era
		}
	}
	era.state = eraLegacy
	return era
}

// guardedServer runs the SDK handler behind the response guard: frame and
// event limits, the era policy and failure binding.
type guardedServer struct {
	next   http.Handler
	bounds limits
	// exchanges indexes this handler's live legacy exchanges (0029 R48).
	exchanges *exchangeIndex
}

func (g guardedServer) serve(writer http.ResponseWriter, request *http.Request, body []byte, listen bool, era *Era) {
	next, bounds := g.next, g.bounds
	{
		ctx, cancel := context.WithCancel(request.Context())
		failure := NewFailure()
		failure.exchanges = g.exchanges
		guard := &responseGuard{target: writer, header: make(http.Header), limits: bounds, failure: failure, cancel: cancel, era: era}
		var posted postedCall
		postedErr := json.Unmarshal(body, &posted)
		if postedErr == nil && len(posted.ID) != 0 && string(posted.ID) != "null" {
			guard.requestID = posted.ID
		}
		// This exchange serves a server: it begins one reply entry in its own
		// ledger for each call the POSTed body carries, before the SDK handler
		// runs, so an entry exists before its reply can be written (0029 R49,
		// R51). A subscriptions/listen exchange begins none.
		if g.exchanges != nil {
			failure.TrackReplies()
			if !listen {
				beginPostedCalls(failure, body, posted, postedErr)
			}
			// A legacy session's operations carry its first exchange's
			// failure, so shutdown finds this exchange's ledger through the
			// session ID, from now until the exchange returns (R48).
			if session := request.Header.Get("Mcp-Session-Id"); session != "" {
				g.exchanges.publish(session, failure)
				defer g.exchanges.retire(session, failure)
			}
		}
		scope, bound := request.Context().Value(responseScopeKey{}).(*responseScope)
		if !bound {
			scope = newResponseScope(writer)
		}
		if err := scope.claim(guard, listen); err != nil {
			cancel()
			if !bound {
				scope.finish()
			}
			http.Error(writer, "HTTP response abort configuration rejected", http.StatusInternalServerError)
			return
		}
		guard.scope = scope
		failure.BindEmitter(guard.emit)
		failure.Attach(httpAbort{guard: guard, cancel: cancel})
		joined := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { failure.record(ctx.Err()); close(joined) })
		returned := false
		defer func() {
			if !returned {
				failure.record(errors.New("transport: HTTP handler did not complete"))
			}
			if !stop() {
				<-joined
			}
			cancel()
			scope.retire()
			if !bound {
				scope.finish()
			}
		}()
		copy := request.Clone(WithFailure(ctx, failure))
		if body != nil {
			copy.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(guard, copy)
		guard.finish()
		returned = true
	}
}

// postedCall is the part of one POSTed JSON-RPC message that begins a reply
// entry: its ID and method.
type postedCall struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
}

// beginPostedCalls begins one entry in failure's ledger for each call of a
// POSTed body (0029 R49, R51): a single message, or each member of a legacy
// batch. A notification, a null ID, a client response and a
// subscriptions/listen member begin nothing. posted and postedErr are the
// body decoded as one message.
func beginPostedCalls(failure *Failure, body []byte, posted postedCall, postedErr error) {
	if postedErr == nil {
		posted.begin(failure)
		return
	}
	if trimmed := bytes.TrimSpace(body); len(trimmed) != 0 && trimmed[0] == '[' {
		var members []postedCall
		if json.Unmarshal(trimmed, &members) == nil {
			for _, member := range members {
				member.begin(failure)
			}
		}
	}
}

func (c postedCall) begin(failure *Failure) {
	if c.Method != "" && c.Method != "subscriptions/listen" && len(c.ID) != 0 && string(c.ID) != "null" {
		failure.beginCall(c.ID)
	}
}

type responseGuard struct {
	target   http.ResponseWriter
	header   http.Header
	status   int
	sent     bool
	limits   limits
	failure  *Failure
	cancel   context.CancelFunc
	pending  []byte
	mu       Gate
	finished bool
	scope    *responseScope
	// era is nil for modern responses (strict policy) and the exchange's
	// legacy era otherwise.
	era *Era
	// requestID is the POSTed request's ID, nil for notifications and GET.
	requestID json.RawMessage
	// oversized marks a JSON response replaced by its limit error (FA21).
	oversized bool
}

type httpAbort struct {
	guard  *responseGuard
	cancel context.CancelFunc
}

func (a httpAbort) Close() error {
	a.cancel()
	return a.guard.scope.interrupt(a.guard)
}

func (w *responseGuard) Header() http.Header { return w.header }
func (w *responseGuard) WriteHeader(status int) {
	if err := w.mu.Lock(context.Background()); err != nil {
		w.failure.record(err)
		return
	}
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = status
	}
}
func (w *responseGuard) Unwrap() http.ResponseWriter { return w.target }

func (w *responseGuard) commit() {
	if w.sent {
		return
	}
	for key, values := range w.header {
		w.target.Header()[key] = append([]string(nil), values...)
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.target.WriteHeader(w.status)
	w.sent = true
}

func (w *responseGuard) reject(err error) error {
	w.rejectResponse(err)
	return w.failure.Err()
}

func (w *responseGuard) rejectResponse(err error) {
	w.cancel()
	w.failure.record(err)
	if !w.sent {
		http.Error(w.target, "response rejected", http.StatusInternalServerError)
		w.sent = true
	}
}

func (w *responseGuard) Write(body []byte) (int, error) {
	if err := w.mu.Lock(context.Background()); err != nil {
		return 0, err
	}
	defer w.mu.Unlock()
	if err := w.scope.acquire(w); err != nil {
		return 0, err
	}
	defer w.scope.users.Done()
	return w.write(body)
}

func (w *responseGuard) write(body []byte) (int, error) {
	if w.finished {
		return 0, io.ErrClosedPipe
	}
	if err := w.failure.Err(); err != nil {
		return 0, err
	}
	limit := w.limits.frame
	sse := mediaType(w.header.Get("Content-Type")) == "text/event-stream"
	if sse {
		limit = w.limits.event
	}
	if w.oversized {
		return len(body), nil // the rest of a replaced JSON response
	}
	if len(body) > limit-len(w.pending) {
		return w.oversize(body, sse)
	}
	w.pending = append(w.pending, body...)
	if sse {
		for {
			end := bytes.Index(w.pending, []byte("\n\n"))
			if end < 0 {
				break
			}
			frame := w.pending[:end+2]
			if _, after, ok := bytes.Cut(frame, []byte("data:")); ok && overValueCap(bytes.TrimSpace(after)) {
				return w.oversize(frame, true)
			}
			reader := newSizedFrameReader(context.Background(), io.NopCloser(bytes.NewReader(frame)), w.limits, w.failure, true, false, len(frame))
			reader.era, reader.outbound = w.era, true
			checked, err := io.ReadAll(reader)
			if err != nil {
				return 0, w.reject(err)
			}
			w.commit()
			if n, err := w.target.Write(checked); err != nil || n != len(checked) {
				if err == nil {
					err = io.ErrShortWrite
				}
				return 0, w.reject(err)
			}
			if last := reader.last; last != nil && last.Method == "" {
				// The event carrying a reply has been written (0029 R48).
				w.failure.markReply(last.ID)
			}
			w.pending = bytes.Clone(w.pending[end+2:])
		}
	}
	return len(body), nil
}

// oversize handles one outbound write over the body or event limit (FA21).
// The response to the POSTed request is replaced by a JSON-RPC error for the
// same ID, in the same framing; any other message is refused to its sender.
// Neither ends the exchange or the session. Without a request ID, or with a
// partial event pending, the response is rejected as before.
func (w *responseGuard) oversize(body []byte, sse bool) (int, error) {
	if w.requestID == nil || len(w.pending) != 0 {
		return 0, w.reject(&Error{Kind: ErrLimit, Message: "outbound body/event limit exceeded"})
	}
	if !sse {
		w.pending, w.oversized = oversizeReply(w.requestID), true
		return len(body), nil
	}
	_, after, ok := bytes.Cut(body, []byte("data:"))
	if !ok {
		return 0, oversizeLimitError()
	}
	prefix := bytes.TrimLeft(after, " ")
	if len(prefix) > w.limits.frame {
		prefix = prefix[:w.limits.frame]
	}
	id, response := oversizeHead(prefix)
	if !response || idKey(id) != idKey(w.requestID) {
		return 0, oversizeLimitError()
	}
	event := append(append([]byte("event: message\ndata: "), oversizeReply(id)...), '\n', '\n')
	if _, err := w.write(event); err != nil {
		return 0, err
	}
	return len(body), nil
}

func (w *responseGuard) FlushError() error {
	if err := w.mu.Lock(context.Background()); err != nil {
		return err
	}
	defer w.mu.Unlock()
	if err := w.scope.acquire(w); err != nil {
		return err
	}
	defer w.scope.users.Done()
	return w.flush()
}

func (w *responseGuard) flush() error {
	if err := w.failure.Err(); err != nil {
		return err
	}
	if w.sent {
		if err := http.NewResponseController(w.target).Flush(); err != nil {
			return w.reject(err)
		}
	}
	return nil
}
func (w *responseGuard) Flush() {
	if err := w.FlushError(); err != nil {
		w.failure.record(err)
	}
}

func (w *responseGuard) emit(ctx context.Context, body []byte) error {
	// A notification over a limit is refused before the strict check reports
	// it as a wire error and before commitEmission marks its outcome unknown:
	// nothing was written, so the outcome is known and the session survives
	// (FA21, 0024 V54). It is measured as write measures an event: its data
	// against the frame (the event's check) and the whole event against the
	// event limit. This writer adds no FA25 marker, so no allowance applies.
	_, response := oversizeHead(body)
	if !response && len(body) > w.limits.frame {
		return oversizeLimitError()
	}
	if _, err := w.limits.message(body); err != nil {
		return err
	}
	if err := w.mu.Lock(ctx); err != nil {
		return err
	}
	defer w.mu.Unlock()
	if w.finished || !w.sent || mediaType(w.header.Get("Content-Type")) != "text/event-stream" || len(w.pending) != 0 {
		return rejection("subscription carrier is not ready")
	}
	if err := w.scope.acquire(w); err != nil {
		return err
	}
	defer w.scope.users.Done()
	frame := append(append([]byte("event: message\ndata: "), body...), '\n', '\n')
	if !response && len(frame) > w.limits.event {
		return oversizeLimitError()
	}
	err := commitEmission(ctx, func() error {
		if _, err := w.write(frame); err != nil {
			return err
		}
		return w.flush()
	}, w.failure.record)
	if err != nil {
		var transportError *Error
		if errors.As(err, &transportError) && transportError.OutcomeUnknown {
			w.failure.record(err)
		}
	}
	return err
}

func (w *responseGuard) finish() {
	if err := w.mu.Lock(context.Background()); err != nil {
		w.failure.record(err)
		return
	}
	defer w.mu.Unlock()
	defer func() { w.finished = true; w.failure.Finish(w.failure.Err()) }()
	if err := w.scope.acquire(w); err != nil {
		w.failure.record(err)
		return
	}
	defer w.scope.users.Done()
	if w.failure.Err() != nil {
		return
	}
	if mediaType(w.header.Get("Content-Type")) == "text/event-stream" {
		if len(w.pending) != 0 {
			w.rejectResponse(rejection("incomplete outbound event"))
		}
		return
	}
	var reply *envelope
	if len(w.pending) != 0 && (w.status == 0 || w.status >= 200 && w.status < 300) {
		if overValueCap(w.pending) {
			if w.requestID == nil {
				w.rejectResponse(oversizeLimitError())
				return
			}
			w.pending = oversizeReply(w.requestID)
		}
		message, err := w.limits.check(w.pending, w.era, true)
		if err != nil {
			w.rejectResponse(err)
			return
		}
		if message.Method == "" {
			reply = message
		}
	}
	w.commit()
	if len(w.pending) != 0 {
		if n, err := w.target.Write(w.pending); err != nil || n != len(w.pending) {
			if err == nil {
				err = io.ErrShortWrite
			}
			w.failure.record(err)
			return
		}
		if reply != nil {
			// A JSON reply is marked once its body has been written, never
			// when write buffers it (0029 R48); an oversize reply included.
			w.failure.markReply(reply.ID)
		}
	}
}
