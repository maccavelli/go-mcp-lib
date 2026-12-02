package mcp

import (
	"context"
	"errors"
	"sort"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func clientCapabilities(options ClientOptions) map[string]any {
	result := map[string]any{}
	if options.Sampling != nil {
		result["sampling"] = map[string]any{}
	}
	if options.Roots != nil {
		result["roots"] = map[string]any{}
	}
	if options.Elicitation != nil {
		result["elicitation"] = map[string]any{"form": map[string]any{}, "url": map[string]any{}}
	}
	return result
}

func (s *ClientSession) fulfill(ctx context.Context, requests sdk.InputRequestMap) (sdk.InputResponseMap, error) {
	// The SDK's public map codec constructs sealed input variants inside its own
	// package. No deprecated runtime symbol is named by this wrapper.
	owned, err := sdkbridge.FromSDK[p.InputRequests](&requests)
	if err != nil {
		return nil, typed(ErrProtocol, "input requests rejected", err)
	}
	responses := &p.InputResponses{Additional: map[string]p.InputResponse{}}
	keys := make([]string, 0, len(owned.Additional))
	for key := range owned.Additional {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if ctx.Err() != nil {
			return nil, operationError(ctx, ErrCancelled, "fulfillment cancelled", ctx.Err())
		}
		request := owned.Additional[key]
		var callback InputHandler
		var validate func(*p.InputResponse) error
		switch {
		case inputIsSampling(request):
			callback = s.opts.Sampling
			validate = func(value *p.InputResponse) error { _, err := value.AsCreateMessageResult(); return err }
		case inputIsRoots(request):
			callback = s.opts.Roots
			validate = func(value *p.InputResponse) error { _, err := value.AsListRootsResult(); return err }
		default:
			_, parseErr := request.AsElicitRequest()
			if parseErr != nil {
				return nil, typed(ErrProtocol, "unknown input request", parseErr)
			}
			callback = s.opts.Elicitation
			validate = func(value *p.InputResponse) error { _, err := value.AsElicitResult(); return err }
		}
		if callback == nil {
			return nil, typed(ErrProtocol, "input callback unavailable", nil)
		}
		response, callbackErr := callback(ctx, &request)
		if callbackErr != nil {
			return nil, operationError(ctx, ErrToolCall, "input callback failed", callbackErr)
		}
		if response == nil {
			return nil, typed(ErrProtocol, "input callback returned nil", nil)
		}
		if err := validate(response); err != nil {
			return nil, typed(ErrProtocol, "input response rejected", err)
		}
		responses.Additional[key] = *response
	}
	converted, err := sdkbridge.ToSDK[sdk.InputResponseMap](responses)
	if err != nil {
		return nil, typed(ErrProtocol, "SDK response discriminator rejected", err)
	}
	return *converted, nil
}

func inputIsSampling(request p.InputRequest) bool {
	_, err := request.AsCreateMessageRequest()
	return err == nil
}
func inputIsRoots(request p.InputRequest) bool {
	_, err := request.AsListRootsRequest()
	return err == nil
}

// rounds retries only explicit input-required results. Transport/handler errors
// are terminal. The ten-call and three-empty-result bounds match the pinned SDK.
//
// Each retry carries exactly what the last result asked for: the fulfilled
// responses when it had requests, none otherwise (the 2026-07-28 client MAY
// retry a result without inputRequests at once), and its requestState echoed
// unchanged, or no state when it had none (spec MUST NOT). A round without
// requests is progress only when its state differs from the state the request
// carried; otherwise it counts toward the three-empty bound.
func rounds[R any](ctx context.Context, s *ClientSession, initialState string, call func(bool, sdk.InputResponseMap, string) (*R, error), inspect func(*R) (bool, sdk.InputRequestMap, string)) (*R, error) {
	var responses sdk.InputResponseMap
	state, empty := initialState, 0
	for attempt := range 10 {
		if ctx.Err() != nil {
			return nil, operationError(ctx, ErrCancelled, "request cancelled", ctx.Err())
		}
		result, err := call(attempt > 0, responses, state)
		if err != nil {
			return nil, requestFailure(ctx, ErrToolCall, "request failed", err)
		}
		if result == nil {
			return nil, typed(ErrProtocol, "nil operation result", nil)
		}
		needsInput, requests, nextState := inspect(result)
		if !needsInput {
			return result, nil
		}
		if len(requests) == 0 && (nextState == "" || nextState == state) {
			empty++
		}
		if empty >= 3 || attempt == 9 {
			return nil, typed(ErrResourceLimit, "input-required round limit exceeded", nil)
		}
		responses = nil
		if len(requests) > 0 {
			responses, err = s.fulfill(ctx, requests)
			if err != nil {
				return nil, err
			}
		}
		state = nextState
	}
	return nil, typed(ErrInternal, "unreachable fulfillment state", nil)
}

// requestFailure classifies a failed client request by what the transport
// reported, so callers can tell transport failures from peer errors: a
// request over the frame limit (not sent, FA21) is ErrResourceLimit; a
// request whose own HTTP context ended first, such as by the application
// client's Timeout, is ErrCancelled with that context's error (FA38d); an
// interruption such as an HTTP 5xx answer, a broken connection or a response
// stream cut before its response (FA38a) is ErrTransport; anything else keeps
// the operation's own kind. Every client request is classified here (FA38e).
func requestFailure(ctx context.Context, kind error, message string, err error) error {
	switch {
	case ctx.Err() != nil:
		return operationError(ctx, kind, message, err)
	case errors.Is(err, transporthandle.ErrLimit):
		return typed(ErrResourceLimit, "request exceeds the transport frame limit", err)
	case transporthandle.Cancellation(err) != nil:
		// FA38d: the request's own context ended during its response stream.
		return typed(ErrCancelled, "request cancelled", errors.Join(transporthandle.Cancellation(err), err))
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		// FA38d: the request's own context ended before its response arrived.
		return typed(ErrCancelled, "request cancelled", err)
	case errors.Is(err, transporthandle.ErrInterrupted):
		return typed(ErrTransport, "request interrupted; execution outcome may be unknown", err)
	case transporthandle.Interruption(err) != nil:
		// FA38a: the request's response stream ended before its response.
		return typed(ErrTransport, "request interrupted; execution outcome may be unknown", transporthandle.Interruption(err))
	case missingCapabilityReply(err):
		// FA35: the server refused a request that needs a capability this
		// client did not declare; client and server disagree on protocol terms.
		return typed(ErrProtocol, "server requires a client capability this client does not declare", err)
	}
	return typed(kind, message, err)
}

func (s *ClientSession) callToolRounds(ctx context.Context, params *sdk.CallToolParams) (*sdk.CallToolResult, error) {
	return rounds(ctx, s, params.RequestState, func(retry bool, responses sdk.InputResponseMap, state string) (*sdk.CallToolResult, error) {
		copy := *params
		if retry {
			copy.InputResponses, copy.RequestState = responses, state
		}
		// FA25: keep this round's exact result bytes for structuredContent.
		raw := transporthandle.RawResultsOf(s.handle)
		marker := raw.Expect()
		defer raw.Take(marker)
		copy.Meta = withRawMarker(copy.Meta, marker)
		result, err := s.sdk.CallTool(ctx, &copy)
		if exact, ok := raw.Take(marker); ok && err == nil {
			restoreStructured(result, exact)
		}
		return result, err
	}, func(result *sdk.CallToolResult) (bool, sdk.InputRequestMap, string) {
		return result.NeedsInput(), result.InputRequests, result.RequestState
	})
}

func (s *ClientSession) readResourceRounds(ctx context.Context, params *sdk.ReadResourceParams) (*sdk.ReadResourceResult, error) {
	return rounds(ctx, s, params.RequestState, func(retry bool, responses sdk.InputResponseMap, state string) (*sdk.ReadResourceResult, error) {
		copy := *params
		if retry {
			copy.InputResponses, copy.RequestState = responses, state
		}
		return s.sdk.ReadResource(ctx, &copy)
	}, func(result *sdk.ReadResourceResult) (bool, sdk.InputRequestMap, string) {
		return result.NeedsInput(), result.InputRequests, result.RequestState
	})
}

func (s *ClientSession) getPromptRounds(ctx context.Context, params *sdk.GetPromptParams) (*sdk.GetPromptResult, error) {
	return rounds(ctx, s, params.RequestState, func(retry bool, responses sdk.InputResponseMap, state string) (*sdk.GetPromptResult, error) {
		copy := *params
		if retry {
			copy.InputResponses, copy.RequestState = responses, state
		}
		return s.sdk.GetPrompt(ctx, &copy)
	}, func(result *sdk.GetPromptResult) (bool, sdk.InputRequestMap, string) {
		return result.NeedsInput(), result.InputRequests, result.RequestState
	})
}
