package mcp

import (
	"context"
	"sort"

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
	for attempt := 0; attempt < 10; attempt++ {
		if ctx.Err() != nil {
			return nil, operationError(ctx, ErrCancelled, "request cancelled", ctx.Err())
		}
		result, err := call(attempt > 0, responses, state)
		if err != nil {
			return nil, operationError(ctx, ErrToolCall, "request failed", err)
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

func (s *ClientSession) callToolRounds(ctx context.Context, params *sdk.CallToolParams) (*sdk.CallToolResult, error) {
	return rounds(ctx, s, params.RequestState, func(retry bool, responses sdk.InputResponseMap, state string) (*sdk.CallToolResult, error) {
		copy := *params
		if retry {
			copy.InputResponses, copy.RequestState = responses, state
		}
		return s.sdk.CallTool(ctx, &copy)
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
