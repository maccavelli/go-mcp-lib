package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// InputHandler fulfills an owned input request with a method-matched response.
// Its envelope signature is independent of removable feature-specific DTOs.
type InputHandler func(context.Context, *mcplib.InputRequest) (*mcplib.InputResponse, error)

// ClientOptions are validated once at construction and immutable
// thereafter. Only modern (non-deprecated) protocol features are
// configurable here; the SDK's deprecated sampling entry points are
// deliberately absent from the owned surface.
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
}

func (o *ClientOptions) validate() error {
	if o == nil || o.Implementation == nil {
		return errors.New("mcp: ClientOptions.Implementation is required")
	}
	if o.Implementation.Name == "" || o.Implementation.Version == "" {
		return typed(ErrRegistration, "implementation name and version are required", nil)
	}
	return nil
}

// Client is an owned MCP client handle wrapping the SDK client.
type Client struct {
	sdk  *sdk.Client
	opts ClientOptions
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
	client.sdk.AddSendingMiddleware(withoutResponseCache)
	return client, nil
}

// Options returns the validated immutable options.
func (c *Client) Options() ClientOptions {
	result := c.opts
	result.Implementation = mustClone(c.opts.Implementation)
	return result
}

// Connect attaches the client to a transport and performs the
// initialization handshake with the caller's deadline.
func (c *Client) Connect(ctx context.Context, t Transport) (*ClientSession, error) {
	if c == nil {
		return nil, typed(ErrTransport, "client is required", nil)
	}
	if ctx.Err() != nil {
		return nil, operationError(ctx, ErrTransport, "connect cancelled", ctx.Err())
	}
	underlying := transporthandle.Claim(t)
	if underlying == nil {
		return nil, typed(ErrTransport, "valid unused transport is required", nil)
	}
	failure := transporthandle.State(t)
	sess, err := c.sdk.Connect(transporthandle.WithFailure(ctx, failure), underlying, nil)
	if err != nil {
		return nil, transportFailure(failure, typed(ErrTransport, "connect", err))
	}
	go func() { failure.Finish(sess.Wait()) }()
	return &ClientSession{sdk: sess, opts: c.opts, failure: failure}, nil
}

// ClientSession is an owned client-side connection handle.
type ClientSession struct {
	sdk     *sdk.ClientSession
	opts    ClientOptions
	failure *transporthandle.Failure
}

// ID returns the connection's stable session identifier.
func (s *ClientSession) ID() string {
	if s == nil || s.sdk == nil {
		return ""
	}
	return s.sdk.ID()
}

// Ping checks liveness with the caller's deadline.
func (s *ClientSession) Ping(ctx context.Context) (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if err := s.sdk.Ping(ctx, nil); err != nil {
		return operationError(ctx, ErrTransport, "ping failed", err)
	}
	return nil
}

// Close tears the connection down. It is safe to call more than once.
func (s *ClientSession) Close() (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return nil
	}
	if err := s.sdk.Close(); err != nil {
		return typed(ErrTransport, "close failed", err)
	}
	return nil
}

// ListTools discovers the server's tools with the caller's deadline.
func (s *ClientSession) ListTools(ctx context.Context, parameters ...*mcplib.PaginatedRequestParams) (returned *mcplib.ListToolsResult, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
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
	result, err := s.sdk.ListTools(ctx, params)
	if err != nil {
		return nil, typed(ErrToolCall, "list tools", err)
	}
	return convertClientResult[mcplib.ListToolsResult]("list tools", result)
}

// ListResources discovers the server's static resources.
func (s *ClientSession) ListResources(ctx context.Context, parameters ...*mcplib.PaginatedRequestParams) (returned *mcplib.ListResourcesResult, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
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
		return nil, typed(ErrToolCall, "list resources", err)
	}
	return convertClientResult[mcplib.ListResourcesResult]("list resources", result)
}

// ReadResource reads one resource by URI.
func (s *ClientSession) ReadResource(ctx context.Context, uri string) (returned *mcplib.ReadResourceResult, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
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
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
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
		return typed(ErrToolCall, "subscribe", err)
	}
	return nil
}

// Unsubscribe stops update notifications for a URI.
func (s *ClientSession) Unsubscribe(ctx context.Context, uri string) (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if uri == "" {
		return errors.New("mcp: resource URI is required")
	}
	err := s.sdk.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: uri})
	if err != nil {
		return typed(ErrToolCall, "unsubscribe", err)
	}
	return nil
}

// CallTool invokes a tool with the caller's deadline.
func (s *ClientSession) CallTool(ctx context.Context, name string, arguments map[string]any) (returned *mcplib.CallToolResult, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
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
	body, err := codec.Marshal(arguments, codec.DefaultBounds())
	if err != nil {
		return nil, typed(ErrProtocol, "tool arguments rejected", err)
	}
	var value mcplib.CallToolRequestParamsFieldsArguments
	if err := codec.Unmarshal(body, &value, codec.DefaultBounds()); err != nil {
		return nil, typed(ErrProtocol, "tool arguments rejected", err)
	}
	return s.CallToolWithParams(ctx, &mcplib.CallToolRequestParams{Name: name, Arguments: mcplib.Present(value)})
}

func convertClientResult[Owned, SDK any](operation string, source *SDK) (*Owned, error) {
	result, err := sdkbridge.FromSDK[Owned](source)
	if err != nil {
		return nil, typed(ErrToolCall, operation, err)
	}
	return result, nil
}
