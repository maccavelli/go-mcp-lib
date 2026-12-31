package mcp

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const shutdownLimit = 5 * time.Second

var errInactiveSubscription = errors.New("mcp: subscription is not active")

type serverOwnerKey struct{}
type operationKey struct{}

// serverConnection owns the actual connection, including handlers that have
// not acknowledged yet. No application callback runs while mu is held.
type serverConnection struct {
	server     *Server
	sdk        *sdk.ServerSession
	failure    *transporthandle.Failure
	mu         sync.Mutex
	operations map[*serverOperation]struct{}
	listens    map[string]*serverOperation
	changed    chan struct{}
	closing    bool
	done       chan struct{}
	closeOnce  sync.Once
	closed     chan struct{}
	closeErr   error
	// stream marks a connection Server.Connect made over a stream transport.
	// initialized, under mu, is set when ServerOptions.Initialized starts and
	// closed when it returns: one call per connection, and concurrent callers
	// wait on the channel until it returns (0036 IH1, IH8). legacy, under mu,
	// is set when initialize negotiated a 2025-11-25-or-earlier revision: such
	// a session's hook waits for notifications/initialized (0036 IH3).
	stream      bool
	initialized chan struct{}
	legacy      bool
}

type serverOperation struct {
	connection *serverConnection
	ctx        context.Context
	cancel     context.CancelFunc
	gate       transporthandle.Gate
	listen     bool
	id         p.RequestID
	key        string
	expected   string
	ready      bool
	ending     bool
	finished   bool
}

func (s *Server) connectionFor(session *sdk.ServerSession, failure *transporthandle.Failure) *serverConnection {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	return s.connectionForLocked(session, failure)
}

func (s *Server) connectionForLocked(session *sdk.ServerSession, failure *transporthandle.Failure) *serverConnection {
	if s.connections == nil {
		s.connections = make(map[*sdk.ServerSession]*serverConnection)
	}
	if connection := s.connections[session]; connection != nil {
		return connection
	}
	connection := &serverConnection{server: s, sdk: session, failure: failure,
		operations: make(map[*serverOperation]struct{}), listens: make(map[string]*serverOperation),
		changed: make(chan struct{}), done: make(chan struct{}), closed: make(chan struct{}), closing: s.closing}
	s.connections[session] = connection
	go connection.observe()
	return connection
}

func (c *serverConnection) view() *ServerSession {
	return &ServerSession{sdk: c.sdk, failure: c.failure, connection: c}
}

func ownedServerSession(ctx context.Context, session *sdk.ServerSession) *ServerSession {
	failure := transporthandle.FromContext(ctx)
	if session == nil {
		return &ServerSession{failure: failure}
	}
	if owner, ok := ctx.Value(serverOwnerKey{}).(*Server); ok {
		return owner.connectionFor(session, failure).view()
	}
	return &ServerSession{sdk: session, failure: failure}
}

func (c *serverConnection) signalLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *serverConnection) observe() {
	// SDK Wait owns the real completion, after resource/filter cleanup and
	// final response delivery. Failure.Done alone is not that witness.
	waited := make(chan error, 1)
	go func() { waited <- c.sdk.Wait() }()
	if c.failure != nil {
		select {
		case err := <-waited:
			c.finish(err)
			return
		case <-c.failure.PeerDone():
			c.mu.Lock()
			active := len(c.operations) != 0
			c.mu.Unlock()
			if active && !c.failure.LocalClosing() {
				c.failure.Finish(&transporthandle.Error{Kind: transporthandle.ErrInterrupted, Cause: io.EOF,
					Message: "peer input closed with active requests", OutcomeUnknown: true})
			}
		case <-c.failure.Done():
		}
		c.cancelOperations()
	}
	c.finish(<-waited)
}

func (c *serverConnection) finish(err error) {
	if hook := shutdownBeforeWaitRecorded.Load(); hook != nil {
		(*hook)(c)
	}
	if c.failure != nil {
		c.failure.Finish(err)
	}
	c.mu.Lock()
	c.closing = true
	c.signalLocked()
	c.mu.Unlock()
	c.server.lifecycleMu.Lock()
	delete(c.server.connections, c.sdk)
	c.server.lifecycleMu.Unlock()
	close(c.done)
}

func (c *serverConnection) cancelOperations() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for op := range c.operations {
		op.cancel()
	}
	c.signalLocked()
}

func requestIDKey(id p.RequestID) (string, error) {
	body, err := codec.Marshal(id, codec.DefaultBounds())
	return string(body), err
}

func (s *Server) beginOperation(ctx context.Context, method string, request sdk.Request) (context.Context, *serverOperation, error) {
	session, ok := request.GetSession().(*sdk.ServerSession)
	if !ok || session == nil {
		return ctx, nil, typed(ErrTransport, "server connection required", nil)
	}
	c := s.connectionFor(session, transporthandle.FromContext(ctx))
	child, cancel := context.WithCancel(ctx)
	op := &serverOperation{connection: c, ctx: child, cancel: cancel, listen: method == "subscriptions/listen"}
	// v1.9 exposes the exact request ID. The baseline has no public accessor;
	// its known numeric-ID defect stays visible in the unchanged comparison.
	if getter, ok := request.(interface{ GetID() jsonrpc.ID }); ok && getter.GetID().IsValid() {
		raw := getter.GetID().Raw()
		id, err := sdkbridge.FromSDK[p.RequestID](&raw)
		if err != nil {
			cancel()
			return ctx, nil, typed(ErrProtocol, "request identity rejected", err)
		}
		op.id = *id
		op.expected, err = requestIDKey(*id)
		if err != nil {
			cancel()
			return ctx, nil, typed(ErrProtocol, "request identity rejected", err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closing {
		cancel()
		return ctx, nil, typed(ErrTransport, "server connection is shutting down", nil)
	}
	c.operations[op] = struct{}{}
	c.signalLocked()
	return context.WithValue(child, operationKey{}, op), op, nil
}

func (op *serverOperation) finish() {
	op.cancel()
	c := op.connection
	c.mu.Lock()
	defer c.mu.Unlock()
	op.finished = true
	delete(c.operations, op)
	if c.listens[op.key] == op {
		delete(c.listens, op.key)
	}
	c.signalLocked()
}

func subscriptionIdentity(request sdk.Request) (p.RequestID, string, error) {
	var zero p.RequestID
	params := request.GetParams()
	if params == nil {
		return zero, "", errInactiveSubscription
	}
	raw, ok := params.GetMeta()["io.modelcontextprotocol/subscriptionId"]
	if !ok {
		return zero, "", errInactiveSubscription
	}
	id, err := sdkbridge.FromSDK[p.RequestID](&raw)
	if err != nil {
		return zero, "", err
	}
	key, err := requestIDKey(*id)
	return *id, key, err
}

func (s *Server) subscriptionSending() sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if method == "notifications/subscriptions/acknowledged" {
				return s.acknowledge(ctx, request, next)
			}
			_, key, err := subscriptionIdentity(request)
			if errors.Is(err, errInactiveSubscription) {
				return next(ctx, method, request)
			}
			if err != nil {
				return nil, typed(ErrProtocol, "notification identity rejected", err)
			}
			session, ok := request.GetSession().(*sdk.ServerSession)
			if !ok {
				return nil, typed(ErrProtocol, "subscription notification has no server session", nil)
			}
			s.lifecycleMu.Lock()
			c := s.connections[session]
			s.lifecycleMu.Unlock()
			if c == nil {
				return nil, typed(ErrProtocol, "subscription connection unavailable", errInactiveSubscription)
			}
			c.mu.Lock()
			op := c.listens[key]
			c.mu.Unlock()
			if op == nil {
				return nil, typed(ErrProtocol, "subscription unavailable", errInactiveSubscription)
			}
			if err := op.gate.Lock(ctx); err != nil {
				return nil, err
			}
			defer op.gate.Unlock()
			c.mu.Lock()
			active := op.ready && !op.ending && !op.finished && op.ctx.Err() == nil
			c.mu.Unlock()
			if !active {
				return nil, typed(ErrProtocol, "subscription no longer accepts updates", errInactiveSubscription)
			}
			return next(ctx, method, request)
		}
	}
}

func (s *Server) acknowledge(ctx context.Context, request sdk.Request, next sdk.MethodHandler) (sdk.Result, error) {
	op, ok := ctx.Value(operationKey{}).(*serverOperation)
	if !ok || !op.listen || op.connection.server != s {
		return nil, typed(ErrProtocol, "acknowledgment has no owned listen", nil)
	}
	id, key, err := subscriptionIdentity(request)
	if err != nil {
		return nil, typed(ErrProtocol, "acknowledgment identity rejected", err)
	}
	c := op.connection
	// The listen's gate is held while the listen is registered and its
	// acknowledgement sent (0028 MADR K23). An update that finds the listen
	// once the client may hold the acknowledgement waits here and is sent
	// after it, instead of being dropped. Nothing else can hold the gate of a
	// listen that is not registered yet, so the lock is taken at once and the
	// caller's cancellation is left to the send, as before. (A duplicate
	// acknowledgement of a registered listen waits at most for one in-flight
	// send, then is refused below.)
	if err := op.gate.Lock(context.WithoutCancel(ctx)); err != nil {
		return nil, err
	}
	// Released exactly once on every path: by the deferred call on a refusal,
	// a send error or a send that panics, which liveReceiving recovers, and
	// otherwise below, before the application callback, which may itself
	// send an update on this listen.
	held := true
	release := func() {
		if held {
			held = false
			op.gate.Unlock()
		}
	}
	defer release()
	c.mu.Lock()
	if op.key != "" || c.listens[key] != nil || op.expected != "" && key != op.expected || op.finished {
		c.mu.Unlock()
		return nil, typed(ErrProtocol, "duplicate or mismatched acknowledgment", nil)
	}
	op.id, op.key = id, key
	c.listens[key] = op
	c.signalLocked()
	c.mu.Unlock()
	result, err := next(ctx, "notifications/subscriptions/acknowledged", request)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	op.ready = true
	c.signalLocked()
	c.mu.Unlock()
	release()
	if ready := s.opts.SubscriptionReady; ready != nil {
		ready(ctx, c.view(), id)
	}
	return result, nil
}

// EndSubscription ends one acknowledged listen on this connection. Success
// means the cancellation was written/flushed and handler stop was signaled;
// Wait/Err observe later connection failures. The call is bounded by the earlier
// of ctx's deadline and five seconds. A failed uncertain write must not be retried.
func (s *ServerSession) EndSubscription(ctx context.Context, params *p.CancelledNotificationParams) error {
	ctx, cancel := context.WithTimeout(ctx, shutdownLimit)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return operationError(ctx, ErrCancelled, "subscription end canceled", err)
	}
	if s == nil || s.connection == nil {
		return typed(ErrTransport, "owned server session required", nil)
	}
	if params == nil {
		return typed(ErrProtocol, "cancellation parameters required", nil)
	}
	snapshot, err := cloneValue(params)
	if err != nil {
		return typed(ErrProtocol, "cancellation parameters rejected", err)
	}
	key, err := requestIDKey(snapshot.RequestID)
	if err != nil {
		return typed(ErrProtocol, "cancellation identity rejected", err)
	}
	meta, _ := snapshot.Meta.Get()
	if supplied, ok := meta.IoModelcontextprotocolSubscriptionID.Get(); ok {
		suppliedKey, err := requestIDKey(supplied)
		if err != nil || suppliedKey != key {
			return typed(ErrProtocol, "conflicting subscription metadata", err)
		}
	}
	meta.IoModelcontextprotocolSubscriptionID = p.Present(snapshot.RequestID)
	snapshot.Meta = p.Present(meta)
	body, err := codec.Marshal(p.CancelledNotification{JSONRPC: "2.0", Method: "notifications/cancelled", Params: *snapshot}, validation.MessageBounds())
	if err != nil {
		return typed(ErrProtocol, "cancellation notification rejected", err)
	}
	c := s.connection
	c.mu.Lock()
	op := c.listens[key]
	c.mu.Unlock()
	if op == nil {
		return typed(ErrProtocol, "subscription unavailable", errInactiveSubscription)
	}
	if err := op.gate.Lock(ctx); err != nil {
		return operationError(ctx, ErrTransport, "subscription end canceled", err)
	}
	defer op.gate.Unlock()
	c.mu.Lock()
	active := op.ready && !op.ending && !op.finished && op.ctx.Err() == nil
	c.mu.Unlock()
	if !active {
		return typed(ErrProtocol, "subscription unavailable or not ready", errInactiveSubscription)
	}
	if err := c.failure.Emit(ctx, body); err != nil {
		if c.failure != nil && c.failure.Err() != nil {
			op.cancel()
		}
		if errors.Is(err, transporthandle.ErrLimit) {
			return typed(ErrResourceLimit, "request exceeds the transport frame limit", err)
		}
		return operationError(ctx, ErrTransport, "subscription cancellation emission failed", err)
	}
	c.mu.Lock()
	op.ending = true
	op.cancel()
	c.signalLocked()
	c.mu.Unlock()
	return nil
}

// Shutdown quiesces ingress, ends acknowledged listens, then drains the original
// SDK connection. It returns an explicit incomplete error at the earlier of the
// caller deadline and five seconds; actual cleanup remains owned until it exits.
func (s *ServerSession) Shutdown(ctx context.Context) error {
	if s == nil || s.sdk == nil {
		return nil
	}
	if s.connection == nil {
		return typed(ErrTransport, "session lifecycle unavailable", nil)
	}
	ctx, cancel := context.WithTimeout(ctx, shutdownLimit)
	defer cancel()
	c := s.connection
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closing = true
		c.signalLocked()
		c.mu.Unlock()
		go c.shutdown(ctx)
	})
	select {
	case <-c.closed:
		return s.transportFailure(c.closeErr)
	case <-ctx.Done():
		return operationError(ctx, ErrTransport, "shutdown incomplete", errors.Join(ctx.Err(), c.failure.Err()))
	}
}

func (c *serverConnection) shutdown(ctx context.Context) {
	var failures []error
	defer func() {
		c.closeErr = errors.Join(failures...)
		close(c.closed)
	}()
	for {
		c.mu.Lock()
		pending := false
		var ready []p.RequestID
		for op := range c.operations {
			if op.listen && !op.ending && op.ctx.Err() == nil {
				if op.ready {
					ready = append(ready, op.id)
				} else {
					pending = true
				}
			}
		}
		changed := c.changed
		c.mu.Unlock()
		var group sync.WaitGroup
		var failureMu sync.Mutex
		for _, id := range ready {
			group.Go(func() {
				if err := c.view().EndSubscription(ctx, &p.CancelledNotificationParams{RequestID: id}); err != nil && !errors.Is(err, errInactiveSubscription) {
					failureMu.Lock()
					failures = append(failures, err)
					failureMu.Unlock()
				}
			})
		}
		group.Wait()
		if !pending {
			break
		}
		select {
		case <-changed:
		case <-ctx.Done():
			pending = false
		}
		if !pending {
			break
		}
	}
	c.awaitReplies(ctx)
	// SDK Close can wait for application code. Its worker and eventual Wait
	// remain accounted even when the caller's bounded observation returns early.
	joined := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		c.cancelOperations()
		if c.failure != nil {
			c.failure.Finish(&transporthandle.Error{Kind: transporthandle.ErrInterrupted, Cause: ctx.Err(),
				Message: "shutdown incomplete", OutcomeUnknown: true})
		}
		close(joined)
	})
	if c.failure != nil {
		c.failure.BeginShutdown()
	}
	if hook := shutdownBeforeSDKClose.Load(); hook != nil {
		(*hook)(c)
	}
	if err := c.sdk.Close(); err != nil {
		failures = append(failures, err)
	}
	// 0029 R62: go-sdk Wait's error reaches the Failure only through
	// observe, which Close does not wait for. Without this wait Shutdown can
	// return before that error is recorded. The bound ends the wait through
	// joined, not ctx.Done, so stop cannot forestall an AfterFunc that the
	// context is still starting.
	select {
	case <-c.done:
	case <-joined:
	}
	if !stop() {
		<-joined
		failures = append(failures, ctx.Err())
	}
}

// shutdownAwaitingReplies and shutdownBeforeSDKClose, when set (tests only),
// are told that a connection's shutdown found replies still pending and
// waits for them, and that it is about to call the SDK's Close, so tests
// order a held reply against the shutdown without a clock (0029 R31).
// shutdownBeforeWaitRecorded is told that the connection is about to record
// the SDK Wait's error, so tests hold that record back (0029 R62). Nil in
// production.
var (
	shutdownAwaitingReplies    atomic.Pointer[func(*serverConnection)]
	shutdownBeforeSDKClose     atomic.Pointer[func(*serverConnection)]
	shutdownBeforeWaitRecorded atomic.Pointer[func(*serverConnection)]
)

// awaitReplies waits, on the shutdown's own context, until no reply-ledger
// entry is pending on this connection: its own ledger and, on HTTP, the
// ledgers of the live exchanges indexed under its session ID (0029 R30, R49).
// An entry ends when its reply was written, the client cancelled its call, or
// its carrier closed. On the context's end the shutdown goes on as before
// (R16).
func (c *serverConnection) awaitReplies(ctx context.Context) {
	var told func()
	if hook := shutdownAwaitingReplies.Load(); hook != nil {
		told = func() { (*hook)(c) }
	}
	c.failure.AwaitReplies(ctx, c.sdk.ID(), told)
}

// Shutdown quiesces this server and attempts every live connection's cleanup.
// The application separately owns its HTTP listener and http.Server shutdown.
func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, shutdownLimit)
	defer cancel()
	s.lifecycleMu.Lock()
	s.closing = true
	connections := make([]*serverConnection, 0, len(s.connections))
	for _, c := range s.connections {
		connections = append(connections, c)
	}
	s.lifecycleMu.Unlock()
	results := make(chan error, len(connections))
	for _, c := range connections {
		go func() { results <- c.view().Shutdown(ctx) }()
	}
	var failures []error
	for range connections {
		failures = append(failures, <-results)
	}
	return errors.Join(failures...)
}
