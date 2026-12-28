package mcp

import (
	"context"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ListenFailure reports a background subscriptions/listen stream that ended
// with an error while the client still wanted it. See
// ClientOptions.ListenFailed.
type ListenFailure struct {
	// Err is the failure, classified as an operation's error is; a JSON-RPC
	// error reply from the server stays reachable through errors.As.
	Err error
	// Resources holds the resource URIs the stream carried. It is empty for
	// the list-changed listen that Connect opens.
	Resources []string
}

// listenFailureReporter is the sending middleware NewClient registers when
// ClientOptions.ListenFailed is set (0032 U21). go-sdk v1.9.1 runs every
// background subscriptions/listen (Connect's list-changed listen and each
// Subscribe) through sending middleware and ignores its error. The callback
// runs once for a listen that returns an error while its context is still
// live. ClientSession.Close and Unsubscribe cancel that context before the
// stream ends, and a graceful listen result is no error, so neither is
// reported.
func listenFailureReporter(report func(context.Context, ListenFailure)) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			result, err := next(ctx, method, request)
			if method != "subscriptions/listen" || err == nil || ctx.Err() != nil {
				return result, err
			}
			var resources []string
			if params, ok := request.GetParams().(*sdk.SubscriptionsListenParams); ok && params != nil && params.Notifications != nil {
				resources = slices.Clone(params.Notifications.ResourceSubscriptions)
			}
			report(ctx, ListenFailure{Err: requestFailure(ctx, ErrToolCall, "subscriptions/listen failed", err), Resources: resources})
			return result, err
		}
	}
}
