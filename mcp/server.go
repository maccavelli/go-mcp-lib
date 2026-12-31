// Package mcp is the owned runtime API of go-mcp-lib: server, client,
// and connection handles that preserve SDK execution behind a
// validating bridge.
//
// The owned surface never exposes deprecated SDK symbols. Handles
// wrap the pinned upstream SDK; options are validated once at
// construction and immutable thereafter; every blocking operation
// takes a context first.
package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// ServerOptions are validated once at construction and immutable
// thereafter. Zero fields mean SDK defaults; the framework never
// silently re-fills them.
type ServerOptions struct {
	// SubscriptionReady runs after a listen acknowledgment has been written.
	// It may synchronously call EndSubscription; it must return promptly.
	SubscriptionReady func(context.Context, *ServerSession, mcplib.RequestID)
	// ResourceSubscriptions enables SDK-managed resource update subscriptions.
	// Application authorization still runs on the subscriptions/listen request.
	ResourceSubscriptions bool
	// Completion serves configured prompt/resource argument completion.
	Completion func(context.Context, *RequestContext[mcplib.CompleteRequestParams]) (*mcplib.CompleteResult, error)
	// Progress receives peer progress notifications, scoped to their connection.
	Progress func(context.Context, *mcplib.ProgressNotificationParams)
	// Implementation identifies the server on the wire. Required.
	Implementation *mcplib.Implementation

	// Instructions are optional server instructions for clients.
	Instructions string

	// PageSize caps single-page list results; zero means the SDK
	// default.
	PageSize int

	// KeepAlive, when non-zero, enables the ping interval.
	KeepAlive time.Duration

	// KeepAliveFailureThreshold: consecutive ping failures tolerated
	// before close (values < 2 behave as 1).
	KeepAliveFailureThreshold int

	// ProtocolVersions narrows, and never widens, the SDK's supported
	// revisions and must include the pinned modern revision. Nil serves both
	// eras (EI05, EI06). A modern-only server answers initialize with
	// UnsupportedProtocolVersion naming its versions (EI07).
	ProtocolVersions []string

	// DeclareTools, DeclarePrompts and DeclareResources declare that
	// capability (with listChanged) before anything of that kind is
	// registered, for servers whose sets change at runtime (FA31). A kind
	// with at least one registration is declared regardless. A declared
	// capability's list method answers the current set, possibly empty; an
	// undeclared one answers -32601 Method not found.
	DeclareTools, DeclarePrompts, DeclareResources bool

	// Diagnostics receives private local events, such as a recovered handler
	// panic (FA07). It runs on the request's goroutine and must return
	// promptly; nil drops the events. Nothing it receives reaches the client.
	Diagnostics func(context.Context, Diagnostic)

	// Initialized runs once per session when the client has finished the
	// handshake, for per-session setup such as caches or a deferred boot.
	//
	// On a 2025-11-25-or-earlier session (stream or HTTP) it runs when
	// notifications/initialized is accepted: after the session is marked
	// initialized, never for a duplicate or for one that arrives before
	// initialize, and never for a request on that session whose _meta declares
	// 2026-07-28. A 2026-07-28 session sends no such notification: on a stream
	// connection (Connect over a stream transport) it runs once, before the
	// connection's first request is dispatched, and concurrent first requests
	// wait until it returns. The stateless 2026-07-28 HTTP handler has no
	// session and never calls it.
	//
	// It runs on the session's receive path: messages read after the
	// notification (or the held first requests) are not dispatched until it
	// returns, while other sessions are unaffected. A call a client sends
	// between the initialize reply and notifications/initialized may run
	// before or during it. Return promptly and start long work, such as a
	// boot, in a goroutine. It must not call Wait, Close or Shutdown on its own
	// session synchronously; it may start them in a goroutine.
	//
	// A panic is recovered: a DiagnosticHandlerPanic event reaches
	// Diagnostics, the session stays initialized and serves later requests,
	// and the hook is not called again for it. ctx carries the triggering
	// message's values and is not for work that outlives the hook. Nil sets no
	// hook.
	Initialized func(context.Context, *ServerSession)
}

// validate rejects impossible configurations at construction, before
// any session exists.
func (o *ServerOptions) validate() error {
	if o == nil || o.Implementation == nil {
		return errors.New("mcp: ServerOptions.Implementation is required")
	}
	if o.Implementation.Name == "" || o.Implementation.Version == "" {
		return typed(ErrRegistration, "implementation name and version are required", nil)
	}
	if o.PageSize < 0 {
		return errors.New("mcp: ServerOptions.PageSize must not be negative")
	}
	if o.KeepAlive < 0 {
		return errors.New("mcp: ServerOptions.KeepAlive must not be negative")
	}
	if o.KeepAlive == 0 && o.KeepAliveFailureThreshold != 0 {
		return errors.New(
			"mcp: ServerOptions.KeepAliveFailureThreshold has no effect without KeepAlive",
		)
	}
	if err := transporthandle.ValidateVersions(o.ProtocolVersions); err != nil {
		return fmt.Errorf("mcp: ServerOptions.ProtocolVersions: %w", err)
	}
	return nil
}

// versions returns the served revisions, newest first.
func (s *Server) versions() []string {
	if s.opts.ProtocolVersions == nil {
		return sdk.SupportedProtocolVersions()
	}
	return slices.Clone(s.opts.ProtocolVersions)
}

// modernOnlyInitialize answers a legacy initialize on a server narrowed to
// modern revisions with an error naming its versions (EI07, spec SHOULD),
// instead of the SDK's default legacy negotiation.
func (s *Server) modernOnlyInitialize() sdk.Middleware {
	versions := s.versions()
	legacy := slices.ContainsFunc(versions, func(v string) bool { return !transporthandle.IsModernRevision(v) })
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if method != "initialize" || legacy {
				return next(ctx, method, request)
			}
			requested := ""
			if params, ok := request.GetParams().(*sdk.InitializeParams); ok && params != nil {
				requested = params.ProtocolVersion
			}
			data, err := legacyjson.Marshal(map[string]any{"supported": versions, "requested": requested})
			if err != nil {
				return nil, err
			}
			return nil, &jsonrpc.Error{Code: transporthandle.CodeUnsupportedVersion, Message: "Unsupported protocol version", Data: data}
		}
	}
}

// Server is an owned MCP server handle. The SDK server it wraps is
// private; all interaction goes through the owned API.
type Server struct {
	sdk *sdk.Server

	opts ServerOptions

	// registered guards duplicate registration checks; admission is
	// instance-scoped (G13).
	registered map[string]registration

	// owned middleware chain state; see middleware.go for ordering.
	userChain    []Middleware
	observeChain Middleware
	authChain    Middleware
	admitChain   Middleware

	// redactKeys are the _meta keys RedactMeta registered, removed before every
	// layer and read per message under mu (redact_meta.go).
	redactKeys []string

	// output owns declared-output validation before emission (S6.4).
	output *outputValidator

	mu          sync.Mutex
	lifecycleMu sync.Mutex
	connections map[*sdk.ServerSession]*serverConnection
	closing     bool

	// reregistered, when set by a test, is told the name of each tool
	// NotifyToolsChanged registers with go-sdk (0036 NT0).
	reregistered func(name string)
}

type registration struct {
	kind  string // "tool", "prompt", "resource", "resource-template"
	name  string
	input *declaredSchema
	// output is a tool's compiled output schema, nil when none is declared.
	output   *validation.Compiled
	required []string
	// call is a tool's owned handler. A call runs the handler of the
	// registration it was admitted to, with that registration's output
	// schema, whatever the SDK finds under the name later.
	call sdk.ToolHandler
	// tool and dispatch are a tool's SDK registration, kept so
	// NotifyToolsChanged can re-register it unchanged (0036 NT2).
	tool     *sdk.Tool
	dispatch sdk.ToolHandler
}

// NewServer validates options and constructs the owned handle. It
// returns a construction error, never a half-built server.
func NewServer(opts *ServerOptions) (*Server, error) {
	if err := opts.validate(); err != nil {
		return nil, typed(ErrRegistration, err.Error(), err)
	}
	owned := *opts
	impl, err := cloneValue(opts.Implementation)
	if err != nil {
		return nil, typed(ErrRegistration, "implementation rejected", err)
	}
	owned.Implementation = impl
	owned.ProtocolVersions = slices.Clone(opts.ProtocolVersions)
	capabilities := &sdk.ServerCapabilities{}
	if owned.DeclareTools {
		capabilities.Tools = &sdk.ToolCapabilities{ListChanged: true}
	}
	if owned.DeclarePrompts {
		capabilities.Prompts = &sdk.PromptCapabilities{ListChanged: true}
	}
	if owned.DeclareResources {
		capabilities.Resources = &sdk.ResourceCapabilities{ListChanged: true, Subscribe: owned.ResourceSubscriptions}
	}
	sdkOpts := &sdk.ServerOptions{
		SetCacheable: func(_ context.Context, _ sdk.Request, value *sdk.Cacheable) {
			value.TTLMs = 0
			value.CacheScope = "private"
		},
		Capabilities:              capabilities,
		SupportedProtocolVersions: owned.ProtocolVersions,
		Instructions:              opts.Instructions,
		PageSize:                  opts.PageSize,
		KeepAlive:                 opts.KeepAlive,
		KeepAliveFailureThreshold: opts.KeepAliveFailureThreshold,
	}
	if owned.Completion != nil {
		sdkOpts.CompletionHandler = func(ctx context.Context, request *sdk.CompleteRequest) (*sdk.CompleteResult, error) {
			view, err := ownedMiddlewareRequest[mcplib.CompleteRequestParams](ctx, request)
			if err != nil {
				return nil, err
			}
			result, err := owned.Completion(ctx, view.(*RequestContext[mcplib.CompleteRequestParams]))
			if err != nil {
				return nil, typed(ErrToolCall, "completion failed", err)
			}
			return sdkbridge.ToSDK[sdk.CompleteResult](result)
		}
	}
	if owned.Progress != nil {
		sdkOpts.ProgressNotificationHandler = func(ctx context.Context, request *sdk.ProgressNotificationServerRequest) {
			owned.Progress(ctx, request.Params)
		}
	}
	if owned.ResourceSubscriptions {
		sdkOpts.SubscribeHandler = func(_ context.Context, request *sdk.SubscribeRequest) error {
			if err := validateAbsoluteURI(request.Params.URI); err != nil {
				return typed(ErrProtocol, "subscription URI rejected", err)
			}
			return nil
		}
		sdkOpts.UnsubscribeHandler = func(context.Context, *sdk.UnsubscribeRequest) error { return nil }
	}
	var s *Server
	if owned.Initialized != nil {
		// IH1, IH3: go-sdk calls this once per legacy session, after marking
		// it initialized, and never for a duplicate or premature notification.
		sdkOpts.InitializedHandler = func(ctx context.Context, request *sdk.InitializedRequest) {
			if request == nil || request.Session == nil {
				return
			}
			s.runInitialized(ctx, s.connectionFor(request.Session, transporthandle.FromContext(ctx)))
		}
	}
	s = &Server{
		sdk:        sdk.NewServer(impl, sdkOpts),
		opts:       owned,
		registered: make(map[string]registration),
		output:     newOutputValidator(),
	}
	s.sdk.AddReceivingMiddleware(s.liveReceiving())
	if owned.Initialized != nil {
		// Outside liveReceiving, so the hook runs before a held first request
		// reaches any layer (IH8).
		s.sdk.AddReceivingMiddleware(s.initializedGate())
	}
	// Added last, so it is outermost: the version error reaches the wire
	// unwrapped, with its data.
	s.sdk.AddReceivingMiddleware(s.modernOnlyInitialize())
	s.sdk.AddSendingMiddleware(s.subscriptionSending())
	return s, nil
}

// Options returns the validated immutable options.
func (s *Server) Options() ServerOptions {
	result := s.opts
	result.Implementation = mustClone(s.opts.Implementation)
	result.ProtocolVersions = slices.Clone(s.opts.ProtocolVersions)
	return result
}

// Connect attaches a server to one opaque transport, preserving the SDK session.
func (s *Server) Connect(ctx context.Context, transport Transport) (*ServerSession, error) {
	if s == nil {
		return nil, typed(ErrTransport, "server is required", nil)
	}
	if ctx.Err() != nil {
		return nil, operationError(ctx, ErrTransport, "connect cancelled", ctx.Err())
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closing {
		return nil, typed(ErrTransport, "server is shutting down", nil)
	}
	underlying := transporthandle.Claim(transport)
	if s == nil || underlying == nil {
		return nil, typed(ErrTransport, "valid server and transport required", nil)
	}
	failure := transporthandle.State(transport)
	// A server carrier begins a reply entry for each call its reader admits,
	// and the mark is in place before go-sdk's read goroutine starts (0029
	// R49).
	failure.TrackReplies()
	if era := transporthandle.EraOf(transport); era != nil {
		era.ConfigureServer(s.opts.ProtocolVersions)
	}
	session, err := s.sdk.Connect(transporthandle.WithFailure(ctx, failure), underlying, nil)
	if err != nil {
		return nil, transportFailure(failure, operationError(ctx, ErrTransport, "server connect failed", err))
	}
	// A request reaches the receiving path through connectionFor, which waits
	// for lifecycleMu: the mark is in place before any request sees it.
	connection := s.connectionForLocked(session, failure)
	connection.stream = true
	return connection.view(), nil
}

// runInitialized calls ServerOptions.Initialized at most once per connection;
// a concurrent caller waits until that call returns. A panic is recovered
// into a DiagnosticHandlerPanic event (IH6).
func (s *Server) runInitialized(ctx context.Context, connection *serverConnection) {
	connection.mu.Lock()
	if started := connection.initialized; started != nil {
		connection.mu.Unlock()
		<-started
		return
	}
	done := make(chan struct{})
	connection.initialized = done
	connection.mu.Unlock()
	defer close(done)
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnose(ctx, s.opts.Diagnostics, Diagnostic{Event: DiagnosticHandlerPanic, Detail: "initialized hook panicked", Cause: panicCause(recovered)})
		}
	}()
	s.opts.Initialized(ctx, connection.view())
}

// initializedGate runs the hook before the first 2026-07-28 request of a
// stream connection is dispatched (IH8, owner 2026-12-30: "Fire on the first
// request"). Such a session sends no notifications/initialized. A stateless
// modern HTTP request has no stream connection and passes untouched. A
// connection whose initialize negotiated an older revision is decided by that
// revision, not by a request's _meta: its hook waits for
// notifications/initialized (IH3; owner 2026-12-30: "Pass 4: gate on session
// version (Recommended)").
func (s *Server) initializedGate() sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if method == "initialize" {
				result, err := next(ctx, method, request)
				s.recordNegotiated(request, result, err)
				return result, err
			}
			if session, ok := modernCall(method, request); ok {
				s.lifecycleMu.Lock()
				connection := s.connections[session]
				s.lifecycleMu.Unlock()
				if connection != nil && connection.stream {
					connection.mu.Lock()
					legacy := connection.legacy
					connection.mu.Unlock()
					if !legacy {
						s.runInitialized(ctx, connection)
					}
				}
			}
			return next(ctx, method, request)
		}
	}
}

// recordNegotiated marks the connection of an initialize that negotiated a
// 2025-11-25-or-earlier revision. go-sdk handles initialize before it reads
// the connection's next message, so the mark precedes every later request.
// The negotiated revision is the result's, not the one the client requested.
func (s *Server) recordNegotiated(request sdk.Request, result sdk.Result, err error) {
	initialized, ok := result.(*sdk.InitializeResult)
	if err != nil || !ok || initialized == nil || transporthandle.IsModernRevision(initialized.ProtocolVersion) {
		return
	}
	session, ok := request.GetSession().(*sdk.ServerSession)
	if !ok || session == nil {
		return
	}
	s.lifecycleMu.Lock()
	connection := s.connections[session]
	s.lifecycleMu.Unlock()
	if connection == nil {
		return
	}
	connection.mu.Lock()
	connection.legacy = true
	connection.mu.Unlock()
}

// modernCall reports a call that declares a 2026-07-28 or later revision
// in its _meta, and its go-sdk session. Notifications never select the new
// protocol.
func modernCall(method string, request sdk.Request) (*sdk.ServerSession, bool) {
	if request == nil || strings.HasPrefix(method, "notifications/") {
		return nil, false
	}
	session, ok := request.GetSession().(*sdk.ServerSession)
	if !ok || session == nil {
		return nil, false
	}
	// go-sdk decodes every params value as a pointer, but Params is also
	// satisfied by a value type that embeds *sdk.ParamsBase; IsNil panics on
	// a non-pointer, and this runs outside liveReceiving's recover.
	params := request.GetParams()
	if params == nil {
		return nil, false
	}
	if value := reflect.ValueOf(params); value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, false
	}
	version, _ := params.GetMeta()[metaProtocolVersion].(string)
	return session, transporthandle.IsModernRevision(version)
}

// Run serves one connection until it closes or the caller cancels it.
func (s *Server) Run(ctx context.Context, transport Transport) error {
	if s == nil {
		return typed(ErrTransport, "server is required", nil)
	}
	if ctx.Err() != nil {
		return operationError(ctx, ErrTransport, "run cancelled", ctx.Err())
	}
	// Preserve request values while retaining a live carrier for graceful
	// cancellation emission when the caller asks Run to stop.
	session, err := s.Connect(context.WithoutCancel(ctx), transport)
	if err != nil {
		return err
	}
	select {
	case <-session.connection.done:
		return session.Err()
	case <-ctx.Done():
		return operationError(ctx, ErrTransport, "server run stopped", session.Shutdown(context.Background()))
	}
}

// ResourceUpdated notifies the SDK-managed subscribers without caching responses.
func (s *Server) ResourceUpdated(ctx context.Context, params *mcplib.ResourceUpdatedNotificationParams) error {
	if s == nil || params == nil {
		return typed(ErrProtocol, "resource update parameters required", nil)
	}
	if err := validateAbsoluteURI(params.URI); err != nil {
		return typed(ErrProtocol, "resource update URI rejected", err)
	}
	if err := s.sdk.ResourceUpdated(ctx, params); err != nil {
		return operationError(ctx, ErrTransport, "resource update failed", err)
	}
	return nil
}
