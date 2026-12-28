package mcp

import (
	"context"
	legacyjson "encoding/json"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"sync"

	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func ownedMiddlewareRequest[P any](ctx context.Context, source sdk.Request) (Request, error) {
	return ownedMiddlewareRequestWith[P](ctx, source, false)
}

// ownedOptionalMiddlewareRequest is ownedMiddlewareRequest for a method whose params the protocol makes
// optional: absent or null params read as the zero value instead of being rejected (0019-MADR, S1 and S2).
func ownedOptionalMiddlewareRequest[P any](ctx context.Context, source sdk.Request) (Request, error) {
	return ownedMiddlewareRequestWith[P](ctx, source, true)
}

func ownedMiddlewareRequestWith[P any](ctx context.Context, source sdk.Request, optional bool) (Request, error) {
	params := source.GetParams()
	var value *P
	if optional && paramsAbsent(params) {
		value = new(P)
	} else {
		var err error
		value, err = sdkbridge.FromSDK[P](&params)
		if err != nil {
			return nil, typed(ErrProtocol, "middleware parameters", err)
		}
	}
	result := &RequestContext[P]{Params: value}
	if session, ok := source.GetSession().(*sdk.ServerSession); ok {
		result.session = ownedServerSession(ctx, session)
	}
	if version, ok := source.(interface{ ProtocolVersion() string }); ok {
		result.protocolVersion = version.ProtocolVersion()
	}
	result.headers = copiedRequestHeaders(source)
	return result, nil
}

// paramsAbsent reports params that carry no value: a nil interface or a typed nil pointer.
func paramsAbsent(params sdk.Params) bool {
	if params == nil {
		return true
	}
	value := reflect.ValueOf(params)
	return value.Kind() == reflect.Pointer && value.IsNil()
}

func copiedRequestHeaders(source sdk.Request) http.Header {
	if extra := source.GetExtra(); extra != nil {
		return extra.Header.Clone()
	}
	return nil
}

func middlewareRequest(ctx context.Context, method string, source sdk.Request) (Request, error) {
	if source == nil || reflect.ValueOf(source).IsNil() {
		return nil, typed(ErrProtocol, "nil middleware request", nil)
	}
	switch method {
	case "tools/call":
		return ownedMiddlewareRequest[p.CallToolRequestParams](ctx, source)
	case "prompts/get":
		return ownedMiddlewareRequest[p.GetPromptRequestParams](ctx, source)
	case "resources/read":
		return ownedMiddlewareRequest[p.ReadResourceRequestParams](ctx, source)
	case "tools/list", "prompts/list", "resources/list", "resources/templates/list":
		return ownedMiddlewareRequest[p.PaginatedRequestParams](ctx, source)
	case "completion/complete":
		return ownedMiddlewareRequest[p.CompleteRequestParams](ctx, source)
	case "server/discover":
		return ownedMiddlewareRequest[p.RequestParams](ctx, source)
	case "subscriptions/listen":
		return ownedMiddlewareRequest[p.SubscriptionsListenRequestParams](ctx, source)
	case "notifications/cancelled":
		return ownedMiddlewareRequest[p.CancelledNotificationParams](ctx, source)
	case "notifications/progress":
		view, err := ownedMiddlewareRequest[p.ProgressNotificationParams](ctx, source)
		if err != nil {
			return nil, err
		}
		if err := validateProgress(view.(*RequestContext[p.ProgressNotificationParams]).Params); err != nil {
			return nil, err
		}
		return view, nil
	case "notifications/message":
		return ownedMiddlewareRequest[p.LoggingMessageNotificationParams](ctx, source)
	case "notifications/resources/updated":
		return ownedMiddlewareRequest[p.ResourceUpdatedNotificationParams](ctx, source)
	case "notifications/subscriptions/acknowledged":
		return ownedMiddlewareRequest[p.SubscriptionsAcknowledgedNotificationParams](ctx, source)
	case "notifications/tools/list_changed", "notifications/prompts/list_changed", "notifications/resources/list_changed":
		return ownedMiddlewareRequest[p.NotificationParams](ctx, source)
	case "elicitation/create":
		return ownedMiddlewareRequest[p.ElicitRequestParams](ctx, source)
	case "sampling/createMessage":
		return ownedMiddlewareRequest[p.CreateMessageRequestParams](ctx, source)
	case "roots/list":
		return ownedMiddlewareRequest[p.ListRootsRequestFieldsParams](ctx, source)
	case "ping":
		// The legacy revisions make ping's params optional (PingRequest requires only "method"), and the stock
		// SDK clients send none. The 2026-07-28 revision removes ping, so this serves legacy sessions only.
		return ownedOptionalMiddlewareRequest[p.JSONValue](ctx, source)
	case "notifications/initialized":
		// Params are optional here too (InitializedNotification requires only "method"; 0019-MADR, L18).
		return ownedOptionalMiddlewareRequest[p.JSONValue](ctx, source)
	case "notifications/roots/list_changed":
		return ownedOptionalMiddlewareRequest[p.JSONValue](ctx, source)
	default:
		// The SDK's auxiliary methods and extension payloads have no canonical
		// parameter binding in this schema. Keep them opaque and SDK-free.
		return ownedMiddlewareRequest[p.JSONValue](ctx, source)
	}
}

func cloneMiddlewareRequest(source sdk.Request, parameters any) (sdk.Request, error) {
	body, err := json.Marshal(parameters)
	if err != nil {
		return nil, err
	}
	original := reflect.ValueOf(source)
	clone := reflect.New(original.Elem().Type())
	clone.Elem().Set(original.Elem())
	field := clone.Elem().FieldByName("Params")
	if !field.IsValid() || !field.CanSet() || field.Kind() != reflect.Pointer {
		return nil, errors.New("mcp: unsupported SDK parameter representation")
	}
	value := reflect.New(field.Type().Elem())
	if err := legacyjson.Unmarshal(body, value.Interface()); err != nil {
		return nil, err
	}
	field.Set(value)
	result, ok := clone.Interface().(sdk.Request)
	if !ok {
		return nil, errors.New("mcp: unsupported SDK request representation")
	}
	return result, nil
}

// zeroJSONValue reports a forwarded view whose parameters are a p.JSONValue holding no value.
func zeroJSONValue(parameters any) bool {
	value, ok := parameters.(*p.JSONValue)
	return ok && value != nil && reflect.ValueOf(value).Elem().IsZero()
}

// copiedMiddlewareRequest returns a shallow copy of source; its Params are left as received.
func copiedMiddlewareRequest(source sdk.Request) sdk.Request {
	original := reflect.ValueOf(source)
	clone := reflect.New(original.Elem().Type())
	clone.Elem().Set(original.Elem())
	return clone.Interface().(sdk.Request)
}

func middlewareResult(method string, source sdk.Result) (any, error) {
	if source == nil {
		return nil, nil
	}
	if value := reflect.ValueOf(source); value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, typed(ErrProtocol, "nil SDK middleware result", nil)
	}
	// go-sdk v1.9.1 labels every modern result after receiving middleware
	// returns (annotateResultType). Project that documented SDK finalization
	// onto a copy for owned validation; this never fills fields on received
	// wire input or on arbitrary results. The three multi-round-trip result
	// types are labelled by middlewareResultFor (modernResult).
	source = projectSDKCompleteResult(source)
	if input, ok := source.(interface{ NeedsInput() bool }); ok && input.NeedsInput() {
		return sdkbridge.FromSDK[p.InputRequiredResult](&source)
	}
	switch method {
	case "tools/call":
		return sdkbridge.FromSDK[p.CallToolResult](&source)
	case "tools/list":
		return sdkbridge.FromSDK[p.ListToolsResult](&source)
	case "prompts/get":
		return sdkbridge.FromSDK[p.GetPromptResult](&source)
	case "prompts/list":
		return sdkbridge.FromSDK[p.ListPromptsResult](&source)
	case "resources/read":
		return sdkbridge.FromSDK[p.ReadResourceResult](&source)
	case "resources/list":
		return sdkbridge.FromSDK[p.ListResourcesResult](&source)
	case "resources/templates/list":
		return sdkbridge.FromSDK[p.ListResourceTemplatesResult](&source)
	case "completion/complete":
		return sdkbridge.FromSDK[p.CompleteResult](&source)
	case "server/discover":
		return sdkbridge.FromSDK[p.DiscoverResult](&source)
	case "subscriptions/listen":
		return sdkbridge.FromSDK[p.SubscriptionsListenResult](&source)
	default:
		return sdkbridge.FromSDK[p.JSONValue](&source)
	}
}

// middlewareResultFor is middlewareResult for the session that received
// request. go-sdk v1.9.1 sets resultType only on modern requests, after
// receiving middleware returns (annotateResultType, mcp/protocol.go); a result
// on a legacy-negotiated session reads as complete (schema MUST, EI13), and a
// tools/call, prompts/get or resources/read result on a modern session is
// labelled by go-sdk's own rule (modernResult, 0032 U6). This one projection
// serves both the final result check and application middleware.
func middlewareResultFor(method string, request sdk.Request, source sdk.Result) (any, error) {
	if source == nil || request == nil {
		return middlewareResult(method, source)
	}
	if value := reflect.ValueOf(source); value.Kind() == reflect.Pointer && value.IsNil() {
		return middlewareResult(method, source)
	}
	if !legacySession(request) {
		switch method {
		case "tools/call":
			return modernResult[p.CallToolResult](source)
		case "prompts/get":
			return modernResult[p.GetPromptResult](source)
		case "resources/read":
			return modernResult[p.ReadResourceResult](source)
		default:
			return middlewareResult(method, source)
		}
	}
	switch method {
	case "tools/call":
		return ownedLegacyResult[p.CallToolResult](source)
	case "prompts/get":
		return ownedLegacyResult[p.GetPromptResult](source)
	case "resources/read":
		return ownedLegacyResult[p.ReadResourceResult](source)
	default:
		return middlewareResult(method, source)
	}
}

// modernResult decodes a tools/call, prompts/get or resources/read result on
// a modern session into its owned type. go-sdk v1.9.1 labels these results
// only after receiving middleware returns (annotateResultType), and their
// resultType field is unexported, so the label is set on a JSON copy, as
// legacyResult does: input_required when the handler asked for input (a
// non-nil inputRequests or a requestState, go-sdk's asksForInput), else
// complete. The label is set unconditionally, as annotateResultType does: a
// resultType the result already carries is replaced. The wire result is
// go-sdk's, unchanged.
func modernResult[Owned any](source sdk.Result) (any, error) {
	body, err := legacyjson.Marshal(source)
	if err != nil {
		return nil, err
	}
	var fields map[string]legacyjson.RawMessage
	if err := legacyjson.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return sdkbridge.FromSDK[Owned](&fields)
	}
	fields["resultType"] = legacyjson.RawMessage(`"complete"`)
	if asksForInput(fields) {
		fields["resultType"] = legacyjson.RawMessage(`"input_required"`)
	}
	var label string
	if legacyjson.Unmarshal(fields["resultType"], &label) == nil && label == "input_required" {
		return sdkbridge.FromSDK[p.InputRequiredResult](&fields)
	}
	return sdkbridge.FromSDK[Owned](&fields)
}

// asksForInput is go-sdk v1.9.1's rule (mcp/mrtr.go asksForInput) read from
// the encoded result: go-sdk encodes inputRequests exactly when the map is
// non-nil, and requestState when it is non-empty.
func asksForInput(fields map[string]legacyjson.RawMessage) bool {
	if requests, ok := fields["inputRequests"]; ok && string(requests) != "null" {
		return true
	}
	var state string
	return legacyjson.Unmarshal(fields["requestState"], &state) == nil && state != ""
}

func ownedLegacyResult[Owned any](result sdk.Result) (*Owned, error) {
	projected, err := legacyResult[Owned](&result)
	if err != nil {
		return nil, err
	}
	return sdkbridge.FromSDK[Owned](projected)
}

func projectSDKCompleteResult(source sdk.Result) sdk.Result {
	switch value := source.(type) {
	case *sdk.DiscoverResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.CompleteResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.ListToolsResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.ListPromptsResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.ListResourcesResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.ListResourceTemplatesResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	case *sdk.SubscriptionsListenResult:
		copy := *value
		copy.ResultType = "complete"
		return &copy
	default:
		return source
	}
}

func restoreMiddlewareResult(method string, request sdk.Request, source any, prototype reflect.Type) (sdk.Result, error) {
	if source == nil {
		return nil, nil
	}
	if value := reflect.ValueOf(source); value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, typed(ErrProtocol, "nil middleware result value", nil)
	}
	// Validate the concrete owned result against the method, including the
	// distinct input-required shape, before constructing a sealed SDK result.
	var expected any
	switch method {
	case "tools/call":
		expected = (*p.CallToolResult)(nil)
		if _, ok := source.(*p.InputRequiredResult); ok {
			expected = (*p.InputRequiredResult)(nil)
		}
		if reflect.TypeOf(source) != reflect.TypeOf(expected) {
			return nil, typed(ErrProtocol, "wrong tools/call result type", nil)
		}
		if result, ok := source.(*p.CallToolResult); ok {
			return ownedToolResult(result)
		}
		if input, ok := source.(*p.InputRequiredResult); ok {
			return inputRequiredResult[sdk.CallToolResult](request, input)
		}
		return sdkbridge.ToSDK[sdk.CallToolResult](&source)
	case "prompts/get":
		expected = (*p.GetPromptResult)(nil)
	case "resources/read":
		expected = (*p.ReadResourceResult)(nil)
	case "tools/list":
		expected = (*p.ListToolsResult)(nil)
	case "prompts/list":
		expected = (*p.ListPromptsResult)(nil)
	case "resources/list":
		expected = (*p.ListResourcesResult)(nil)
	case "resources/templates/list":
		expected = (*p.ListResourceTemplatesResult)(nil)
	case "completion/complete":
		expected = (*p.CompleteResult)(nil)
	case "server/discover":
		expected = (*p.DiscoverResult)(nil)
	case "subscriptions/listen":
		expected = (*p.SubscriptionsListenResult)(nil)
	default:
		expected = (*p.JSONValue)(nil)
	}
	if method == "prompts/get" || method == "resources/read" {
		if _, ok := source.(*p.InputRequiredResult); ok {
			expected = (*p.InputRequiredResult)(nil)
		}
	}
	if reflect.TypeOf(source) != reflect.TypeOf(expected) {
		return nil, typed(ErrProtocol, "wrong middleware result type", nil)
	}
	// Standard short-circuits have a known SDK representation. Opaque extension
	// results can only transform the sealed representation returned by dispatch.
	switch method {
	case "prompts/get":
		if input, ok := source.(*p.InputRequiredResult); ok {
			return inputRequiredResult[sdk.GetPromptResult](request, input)
		}
		return sdkbridge.ToSDK[sdk.GetPromptResult](&source)
	case "resources/read":
		if input, ok := source.(*p.InputRequiredResult); ok {
			return inputRequiredResult[sdk.ReadResourceResult](request, input)
		}
		return sdkbridge.ToSDK[sdk.ReadResourceResult](&source)
	case "tools/list":
		return sdkbridge.ToSDK[sdk.ListToolsResult](&source)
	case "prompts/list":
		return sdkbridge.ToSDK[sdk.ListPromptsResult](&source)
	case "resources/list":
		return sdkbridge.ToSDK[sdk.ListResourcesResult](&source)
	case "resources/templates/list":
		return sdkbridge.ToSDK[sdk.ListResourceTemplatesResult](&source)
	case "completion/complete":
		return sdkbridge.ToSDK[sdk.CompleteResult](&source)
	case "server/discover":
		return sdkbridge.ToSDK[sdk.DiscoverResult](&source)
	case "subscriptions/listen":
		return sdkbridge.ToSDK[sdk.SubscriptionsListenResult](&source)
	}
	if prototype == nil || prototype.Kind() != reflect.Pointer {
		return nil, typed(ErrProtocol, "opaque result needs a dispatched SDK representation", nil)
	}
	body, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	value := reflect.New(prototype.Elem())
	if err := legacyjson.Unmarshal(body, value.Interface()); err != nil {
		return nil, err
	}
	result, ok := value.Interface().(sdk.Result)
	if !ok {
		return nil, typed(ErrProtocol, "unsupported SDK result representation", nil)
	}
	return result, nil
}

func receivingMiddleware(link Middleware) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, source sdk.Request) (sdk.Result, error) {
			request, err := middlewareRequest(ctx, method, source)
			if err != nil {
				return nil, err
			}
			parameterType := reflect.TypeOf(request.Parameters())
			var mu sync.Mutex
			var prototype reflect.Type
			ownedNext := func(ctx context.Context, forwarded string, request Request) (any, error) {
				if forwarded != method || request == nil || reflect.TypeOf(request.Parameters()) != parameterType {
					return nil, typed(ErrProtocol, "middleware changed request method or parameter type", nil)
				}
				var translated sdk.Request
				if zeroJSONValue(request.Parameters()) && paramsAbsent(source.GetParams()) {
					// A zero p.JSONValue has no encoding, so cloning it can only fail: when the params were
					// received absent, forward the request with them as received, absent staying absent. Populated
					// params that a link zeroed still fail closed below (0019-MADR, L1 and its 2026-12-20 amendment).
					translated = copiedMiddlewareRequest(source)
				} else {
					var cloneErr error
					translated, cloneErr = cloneMiddlewareRequest(source, request.Parameters())
					if cloneErr != nil {
						return nil, typed(ErrProtocol, "middleware parameters", cloneErr)
					}
				}
				result, err := next(ctx, method, translated)
				if err != nil {
					return nil, err
				}
				mu.Lock()
				prototype = reflect.TypeOf(result)
				mu.Unlock()
				return middlewareResultFor(method, source, result)
			}
			wrapped := link(ownedNext)
			if wrapped == nil {
				return nil, typed(ErrProtocol, "middleware returned a nil handler", nil)
			}
			result, err := wrapped(ctx, method, request)
			if err != nil {
				return nil, err
			}
			mu.Lock()
			template := prototype
			mu.Unlock()
			return restoreMiddlewareResult(method, source, result, template)
		}
	}
}

func observationMiddleware(link Middleware) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		ordinary := receivingMiddleware(link)(next)
		return func(ctx context.Context, method string, source sdk.Request) (sdk.Result, error) {
			if _, err := middlewareRequest(ctx, method, source); err != nil {
				cause := mandatoryGate(ctx, method, source)
				if cause == nil {
					cause = err
				}
				rejection := typed(ErrProtocol, "rejected before user middleware", cause)
				// Observation is trusted and must see rejected operations too. The
				// invalid payload is represented by an empty owned view, never sent
				// through dispatch or offered to application middleware.
				handler := link(func(context.Context, string, Request) (any, error) { return nil, rejection })
				if handler == nil {
					return nil, typed(ErrProtocol, "observation returned nil handler", nil)
				}
				_, observed := handler(ctx, method, &RequestContext[p.JSONValue]{})
				if observed != nil {
					return nil, observed
				}
				return nil, rejection
			}
			return ordinary(ctx, method, source)
		}
	}
}
