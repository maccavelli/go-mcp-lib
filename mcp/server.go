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
	"slices"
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
	s := &Server{
		sdk:        sdk.NewServer(impl, sdkOpts),
		opts:       owned,
		registered: make(map[string]registration),
		output:     newOutputValidator(),
	}
	s.sdk.AddReceivingMiddleware(s.liveReceiving())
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
	return s.connectionForLocked(session, failure).view(), nil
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
