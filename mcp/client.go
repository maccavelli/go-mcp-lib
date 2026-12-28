package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/internal/validation"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// InputHandler fulfills an owned input request with a method-matched response.
// Its envelope signature is independent of removable feature-specific DTOs.
type InputHandler func(context.Context, *mcplib.InputRequest) (*mcplib.InputResponse, error)

// ClientOptions are validated once at construction and immutable
// thereafter. Only non-deprecated protocol features are configurable here;
// the SDK's deprecated sampling entry points are deliberately absent from
// the owned surface. Both protocol eras are served (see ProtocolVersions).
type ClientOptions struct {
	// SubscriptionsAcknowledged reports establishment of SDK subscription streams.
	// Subscribe starts a stream; this notification confirms the accepted URIs.
	SubscriptionsAcknowledged func(context.Context, *RequestContext[mcplib.SubscriptionsAcknowledgedNotificationParams])
	// Sampling, Roots and Elicitation fulfill modern input-required rounds using
	// owned DTOs. Nil callbacks advertise no corresponding capability.
	Sampling    InputHandler
	Roots       InputHandler
	Elicitation InputHandler
	// ResourceUpdated and Progress receive connection-scoped notifications.
	ResourceUpdated func(context.Context, *mcplib.ResourceUpdatedNotificationParams)
	Progress        func(context.Context, *mcplib.ProgressNotificationParams)
	// List change handlers opt in to the SDK-managed subscription streams.
	ToolsChanged     func(context.Context)
	PromptsChanged   func(context.Context)
	ResourcesChanged func(context.Context)
	// Implementation identifies the client on the wire. Required.
	Implementation *mcplib.Implementation
	// ProtocolVersions narrows, and never widens, the SDK's supported
	// revisions. It must include the pinned modern revision. Nil keeps every
	// SDK revision: the client probes server/discover and falls back to the
	// legacy initialize handshake as the specification defines (EI02, EI07).
	ProtocolVersions []string
	// DiscoverTimeout bounds a stream transport's server/discover probe; a
	// silent peer is then treated as legacy (EI08). Zero selects five seconds.
	// HTTP probes are bounded by the caller's context and HTTP client instead.
	DiscoverTimeout time.Duration
	// Diagnostics receives private local events about what peers send, such
	// as a tool whose schemas do not conform (GC01) or a tool excluded for
	// invalid x-mcp-header annotations (FA30). It must return promptly; nil
	// drops the events.
	Diagnostics func(context.Context, Diagnostic)
	// ListenFailed reports a background subscriptions/listen stream (the
	// list-changed listen Connect opens, or a Subscribe stream) that ended
	// with an error while the session still wanted it. Since go-sdk v1.9,
	// Connect no longer fails when its list-changed listen fails; the
	// stream's notifications stop, and this is how the client learns of it.
	// Close and Unsubscribe are not reported. It must return promptly; nil
	// drops the events.
	ListenFailed func(context.Context, ListenFailure)
}

// ConnectOptions override client options for one Connect (EI15).
type ConnectOptions struct {
	// DiscoverTimeout, when positive, replaces ClientOptions.DiscoverTimeout
	// for this connection, for example a slow-starting child's startup budget.
	// Like ClientOptions.DiscoverTimeout it bounds stream transports only; it
	// does not apply on HTTP, where the context and HTTP client bound the probe.
	DiscoverTimeout time.Duration
}

func (o *ClientOptions) validate() error {
	if o == nil || o.Implementation == nil {
		return errors.New("mcp: ClientOptions.Implementation is required")
	}
	if o.Implementation.Name == "" || o.Implementation.Version == "" {
		return typed(ErrRegistration, "implementation name and version are required", nil)
	}
	if err := transporthandle.ValidateVersions(o.ProtocolVersions); err != nil {
		return typed(ErrRegistration, "client protocol versions rejected", err)
	}
	if o.DiscoverTimeout < 0 {
		return typed(ErrRegistration, "client discover timeout must not be negative", nil)
	}
	return nil
}

// Client is an owned MCP client handle wrapping the SDK client.
type Client struct {
	sdk  *sdk.Client
	opts ClientOptions

	// eras caches the legacy revision negotiated per HTTP origin (EI03).
	erasMu sync.Mutex
	eras   map[string]string
}

// NewClient validates options and constructs the owned handle.
func NewClient(opts *ClientOptions) (*Client, error) {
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
	capabilities := clientCapabilities(owned)
	body, err := codec.Marshal(capabilities, codec.DefaultBounds())
	if err != nil {
		return nil, typed(ErrRegistration, "client capabilities rejected", err)
	}
	var sdkCapabilities sdk.ClientCapabilities
	if err := legacyjson.Unmarshal(body, &sdkCapabilities); err != nil {
		return nil, typed(ErrRegistration, "client capabilities rejected", err)
	}
	sdkOptions := &sdk.ClientOptions{Capabilities: &sdkCapabilities, MultiRoundTrip: &sdk.MultiRoundTripOptions{Disabled: true}}
	if owned.ResourceUpdated != nil {
		sdkOptions.ResourceUpdatedHandler = func(ctx context.Context, req *sdk.ResourceUpdatedNotificationRequest) {
			owned.ResourceUpdated(ctx, mustClone(req.Params))
		}
	}
	if owned.Progress != nil {
		sdkOptions.ProgressNotificationHandler = func(ctx context.Context, req *sdk.ProgressNotificationClientRequest) {
			owned.Progress(ctx, mustClone(req.Params))
		}
	}
	if owned.ToolsChanged != nil {
		sdkOptions.ToolListChangedHandler = func(ctx context.Context, _ *sdk.ToolListChangedRequest) { owned.ToolsChanged(ctx) }
	}
	if owned.PromptsChanged != nil {
		sdkOptions.PromptListChangedHandler = func(ctx context.Context, _ *sdk.PromptListChangedRequest) { owned.PromptsChanged(ctx) }
	}
	if owned.ResourcesChanged != nil {
		sdkOptions.ResourceListChangedHandler = func(ctx context.Context, _ *sdk.ResourceListChangedRequest) { owned.ResourcesChanged(ctx) }
	}
	client := &Client{
		sdk:  sdk.NewClient(impl, sdkOptions),
		opts: owned,
	}
	client.sdk.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if err := validateClientNotification(method, request); err != nil {
				return nil, err
			}
			if method == "notifications/subscriptions/acknowledged" && owned.SubscriptionsAcknowledged != nil {
				view, err := ownedMiddlewareRequest[mcplib.SubscriptionsAcknowledgedNotificationParams](ctx, request)
				if err != nil {
					return nil, err
				}
				notification := view.(*RequestContext[mcplib.SubscriptionsAcknowledgedNotificationParams])
				if session, ok := request.GetSession().(*sdk.ClientSession); ok {
					notification.clientSession = &ClientSession{sdk: session, opts: owned}
				}
				owned.SubscriptionsAcknowledged(ctx, notification)
			}
			return next(ctx, method, request)
		}
	})
	client.sdk.AddSendingMiddleware(withoutResponseCache, omitAbsentToolArguments)
	if owned.ListenFailed != nil {
		client.sdk.AddSendingMiddleware(listenFailureReporter(owned.ListenFailed))
	}
	return client, nil
}

// Options returns the validated immutable options.
func (c *Client) Options() ClientOptions {
	result := c.opts
	result.Implementation = mustClone(c.opts.Implementation)
	result.ProtocolVersions = slices.Clone(c.opts.ProtocolVersions)
	return result
}

// Connect attaches the client to a transport and establishes a session with
// the caller's deadline. It probes server/discover first. The legacy
// initialize handshake follows only when the server answered the probe with a
// JSON-RPC error other than the modern -32020, -32021 and -32022, with a
// -32022 whose supported list names only legacy revisions (initialize is then
// sent at the newest mutual one), with an HTTP 4xx other than 401, 403, 407,
// 408 and 429 that carries no recognized modern error body, or (on stream
// transports) stayed silent past DiscoverTimeout. A -32020 or -32021, and a
// -32022 whose supported list is absent or malformed, end Connect with a
// typed error. After one -32022 retry at a mutual modern revision no outcome
// selects legacy. A transport failure, cancellation, redirect,
// authorization or proxy-authorization refusal, timeout, rate limit or 5xx is
// returned as a typed error and is never cached as an era.
func (c *Client) Connect(ctx context.Context, t Transport) (*ClientSession, error) {
	return c.ConnectWithOptions(ctx, t, nil)
}

// ConnectWithOptions is Connect with per-connection overrides (EI15).
func (c *Client) ConnectWithOptions(ctx context.Context, t Transport, options *ConnectOptions) (*ClientSession, error) {
	if c == nil {
		return nil, typed(ErrTransport, "client is required", nil)
	}
	if options != nil && options.DiscoverTimeout < 0 {
		return nil, typed(ErrRegistration, "connect discover timeout must not be negative", nil)
	}
	if ctx.Err() != nil {
		return nil, operationError(ctx, ErrTransport, "connect cancelled", ctx.Err())
	}
	underlying := transporthandle.Claim(t)
	if underlying == nil {
		return nil, typed(ErrTransport, "valid unused transport is required", nil)
	}
	failure := transporthandle.State(t)
	era := transporthandle.EraOf(t)
	origin := transporthandle.Origin(t)
	timeout := c.opts.DiscoverTimeout
	if options != nil && options.DiscoverTimeout > 0 {
		timeout = options.DiscoverTimeout
	}
	cached := c.cachedEra(origin)
	var sessionOptions *sdk.ClientSessionOptions
	if era != nil {
		era.ConfigureClient(c.opts.ProtocolVersions, timeout, cached)
		if cached != "" {
			// A cached legacy origin skips the probe; one failure evicts the
			// entry so the next Connect probes again, without looping (EI10).
			sessionOptions = &sdk.ClientSessionOptions{ProtocolVersion: cached}
		}
	}
	sess, err := c.sdk.Connect(transporthandle.WithFailure(ctx, failure), transporthandle.ProbeTransport(t, underlying), sessionOptions)
	if err != nil {
		c.forgetEra(origin)
		var returned error
		switch cause := era.VersionFailure(); {
		case ctx.Err() != nil:
			returned = operationError(ctx, ErrTransport, "connect cancelled", err)
		case cause != nil:
			returned = typed(ErrProtocol, "protocol version negotiation failed", errors.Join(cause, err))
		default:
			returned = transportFailure(failure, typed(ErrTransport, "connect", err))
		}
		// The transport was claimed, and a failed Connect (a refused
		// server/discover or initialize) may leave it open. Close it here,
		// after classifying, so a transport.Command child is stopped and reaped.
		// go-sdk v1.9.1 no longer fails Connect for its list-changed
		// subscriptions/listen (ClientOptions.ListenFailed reports that).
		failure.BeginShutdown()
		_ = failure.Fail(returned)
		return nil, returned
	}
	version := sess.InitializeResult().ProtocolVersion
	if c.opts.ProtocolVersions != nil && !slices.Contains(c.opts.ProtocolVersions, version) {
		_ = sess.Close()
		return nil, typed(ErrProtocol, "server negotiated an excluded protocol version", nil)
	}
	if transporthandle.IsModernRevision(version) {
		c.forgetEra(origin)
	} else {
		c.rememberEra(origin, version)
	}
	go func() { failure.Finish(sess.Wait()) }()
	return &ClientSession{sdk: sess, opts: c.opts, failure: failure, handle: t}, nil
}

func (c *Client) cachedEra(origin string) string {
	if origin == "" {
		return ""
	}
	c.erasMu.Lock()
	defer c.erasMu.Unlock()
	return c.eras[origin]
}

func (c *Client) rememberEra(origin, version string) {
	if origin == "" {
		return
	}
	c.erasMu.Lock()
	defer c.erasMu.Unlock()
	if c.eras == nil {
		c.eras = map[string]string{}
	}
	c.eras[origin] = version
}

func (c *Client) forgetEra(origin string) {
	if origin == "" {
		return
	}
	c.erasMu.Lock()
	defer c.erasMu.Unlock()
	delete(c.eras, origin)
}

// ClientSession is an owned client-side connection handle.
type ClientSession struct {
	sdk     *sdk.ClientSession
	opts    ClientOptions
	failure *transporthandle.Failure
	handle  Transport
}

// legacy reports a session that negotiated a pre-2026-07-28 revision.
func (s *ClientSession) legacy() bool {
	return s != nil && s.sdk != nil && s.sdk.InitializeResult() != nil &&
		!transporthandle.IsModernRevision(s.sdk.InitializeResult().ProtocolVersion)
}

// ended reports a session closed locally or already terminated.
func (s *ClientSession) ended() bool {
	if s.failure == nil {
		return false
	}
	if s.failure.LocalClosing() {
		return true
	}
	select {
	case <-s.failure.Done():
		return true
	default:
		return false
	}
}

// ID returns the connection's stable session identifier.
func (s *ClientSession) ID() string {
	if s == nil || s.sdk == nil {
		return ""
	}
	return s.sdk.ID()
}

// Probe checks the peer's liveness with the caller's deadline, in the
// session's era (FA15): server/discover on a modern session, ping on a legacy
// one. 2026-07-28 removed ping, so no public Ping exists.
func (s *ClientSession) Probe(ctx context.Context) (returnedErr error) {
	defer func() { returnedErr = s.operationFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if s.ended() {
		// The library's own probe bypasses the SDK's closed-connection check; a
		// write on the ended carrier would record a spurious interruption.
		return typed(ErrTransport, "session is closed", nil)
	}
	if s.legacy() {
		if err := s.sdk.Ping(ctx, nil); err != nil {
			return requestFailure(ctx, ErrTransport, "probe failed", err)
		}
		return nil
	}
	meta, err := codec.Marshal(map[string]any{"_meta": s.requestMeta(mcplib.RequestMetaObject{})}, codec.DefaultBounds())
	if err != nil {
		return typed(ErrProtocol, "probe parameters rejected", err)
	}
	if err := transporthandle.Discover(ctx, s.handle, meta); err != nil {
		return operationError(ctx, ErrTransport, "probe failed", err)
	}
	return nil
}

// Close tears the connection down. It is safe to call more than once.
func (s *ClientSession) Close() (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return nil
	}
	// FA32: a local close is not a peer interruption; the stream reads that
	// end with the closed pipe must not be recorded as one (as on servers).
	if s.failure != nil {
		s.failure.BeginShutdown()
	}
	if err := s.sdk.Close(); err != nil {
		return typed(ErrTransport, "close failed", err)
	}
	return nil
}

// ListTools discovers the server's tools with the caller's deadline.
func (s *ClientSession) ListTools(ctx context.Context, parameters ...*mcplib.PaginatedRequestParams) (returned *mcplib.ListToolsResult, returnedErr error) {
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if s == nil || s.sdk == nil {
		return nil, errors.New("mcp: session is closed")
	}
	params, err := pagination[sdk.ListToolsParams](s, parameters)
	if err != nil {
		return nil, err
	}
	raw := transporthandle.RawResultsOf(s.handle)
	marker := raw.Expect()
	defer raw.Take(marker)
	params.Meta = withRawMarker(params.Meta, marker)
	result, err := s.sdk.ListTools(ctx, params)
	if err != nil {
		return nil, requestFailure(ctx, ErrToolCall, "list tools", err)
	}
	exact, _ := raw.Take(marker)
	return s.peerTools(ctx, result, exact)
}

// ListResources discovers the server's static resources.
func (s *ClientSession) ListResources(ctx context.Context, parameters ...*mcplib.PaginatedRequestParams) (returned *mcplib.ListResourcesResult, returnedErr error) {
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if s == nil || s.sdk == nil {
		return nil, errors.New("mcp: session is closed")
	}
	params, err := pagination[sdk.ListResourcesParams](s, parameters)
	if err != nil {
		return nil, err
	}
	result, err := s.sdk.ListResources(ctx, params)
	if err != nil {
		return nil, requestFailure(ctx, ErrToolCall, "list resources", err)
	}
	return convertClientResult[mcplib.ListResourcesResult]("list resources", result)
}

// ReadResource reads one resource by URI.
func (s *ClientSession) ReadResource(ctx context.Context, uri string) (returned *mcplib.ReadResourceResult, returnedErr error) {
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if s == nil || s.sdk == nil {
		return nil, errors.New("mcp: session is closed")
	}
	if uri == "" {
		return nil, errors.New("mcp: resource URI is required")
	}
	return s.ReadResourceWithParams(ctx, &mcplib.ReadResourceRequestParams{URI: uri})
}

// Subscribe asks the server to notify this session of resource
// updates for a URI.
func (s *ClientSession) Subscribe(ctx context.Context, uri string) (returnedErr error) {
	defer func() { returnedErr = s.operationFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if uri == "" {
		return errors.New("mcp: resource URI is required")
	}
	if err := validateAbsoluteURI(uri); err != nil {
		return typed(ErrProtocol, "subscription URI rejected", err)
	}
	capabilities, err := s.Capabilities()
	if err != nil {
		return err
	}
	resources, present := capabilities.Resources.Get()
	subscribe, enabled := resources.Subscribe.Get()
	if !present || !enabled || !subscribe {
		return typed(ErrProtocol, "resource subscriptions unavailable", nil)
	}
	err = s.sdk.Subscribe(ctx, &sdk.SubscribeParams{URI: uri})
	if err != nil {
		return requestFailure(ctx, ErrToolCall, "subscribe", err)
	}
	return nil
}

// Unsubscribe stops update notifications for a URI.
func (s *ClientSession) Unsubscribe(ctx context.Context, uri string) (returnedErr error) {
	defer func() { returnedErr = s.operationFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if uri == "" {
		return errors.New("mcp: resource URI is required")
	}
	err := s.sdk.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: uri})
	if err != nil {
		return requestFailure(ctx, ErrToolCall, "unsubscribe", err)
	}
	return nil
}

// CallTool invokes a tool with the caller's deadline.
func (s *ClientSession) CallTool(ctx context.Context, name string, arguments map[string]any) (returned *mcplib.CallToolResult, returnedErr error) {
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if s == nil || s.sdk == nil {
		return nil, errors.New("mcp: session is closed")
	}
	if name == "" {
		return nil, errors.New("mcp: tool name is required")
	}
	if arguments == nil {
		arguments = map[string]any{}
	}
	body, err := codec.Marshal(arguments, validation.MessageBounds())
	if err != nil {
		return nil, typed(ErrProtocol, "tool arguments rejected", err)
	}
	var value mcplib.CallToolRequestParamsFieldsArguments
	if err := codec.Unmarshal(body, &value, validation.MessageBounds()); err != nil {
		return nil, typed(ErrProtocol, "tool arguments rejected", err)
	}
	return s.CallToolWithParams(ctx, &mcplib.CallToolRequestParams{Name: name, Arguments: mcplib.Present(value)})
}

func convertClientResult[Owned, SDK any](operation string, source *SDK) (*Owned, error) {
	projected, err := legacyResult[Owned](source)
	if err != nil {
		return nil, typed(ErrToolCall, operation, err)
	}
	result, err := sdkbridge.FromSDK[Owned](projected)
	if err != nil {
		return nil, typed(ErrToolCall, operation, err)
	}
	return result, nil
}

// legacyResult projects a legacy-era result onto the owned 2026-07-28 shape.
// The guarded transport admits a result without resultType only on a
// connection that negotiated a legacy revision (EI13), so its absence
// identifies one. The schema reads it as complete; a cacheable result also
// gets the library's no-cache defaults (ttlMs 0, private scope).
func legacyResult[Owned, SDK any](source *SDK) (*map[string]legacyjson.RawMessage, error) {
	if source == nil {
		return nil, errors.New("mcp: SDK returned a nil result")
	}
	body, err := legacyjson.Marshal(source)
	if err != nil {
		return nil, err
	}
	var fields map[string]legacyjson.RawMessage
	if err := legacyjson.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	if _, modern := fields["resultType"]; modern || fields == nil {
		return &fields, nil
	}
	fields["resultType"] = legacyjson.RawMessage(`"complete"`)
	switch any(new(Owned)).(type) {
	case *mcplib.ListToolsResult, *mcplib.ListPromptsResult, *mcplib.ListResourcesResult,
		*mcplib.ListResourceTemplatesResult, *mcplib.ReadResourceResult:
		if _, ok := fields["ttlMs"]; !ok {
			fields["ttlMs"] = legacyjson.RawMessage(`0`)
		}
		// The SDK encodes an absent scope as the empty string.
		if scope, ok := fields["cacheScope"]; !ok || string(scope) == `""` {
			fields["cacheScope"] = legacyjson.RawMessage(`"private"`)
		}
	}
	return &fields, nil
}
