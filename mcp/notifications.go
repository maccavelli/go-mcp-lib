package mcp

import (
	"context"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func validateClientNotification(method string, request sdk.Request) error {
	if !strings.HasPrefix(method, "notifications/") {
		return nil
	}
	envelope := map[string]any{"jsonrpc": "2.0", "method": method, "params": request.GetParams()}
	if _, err := sdkbridge.FromSDK[p.ServerNotification](&envelope); err != nil {
		return typed(ErrProtocol, "client notification rejected", err)
	}
	return nil
}

func validateProgress(parameters *p.ProgressNotificationParams) error {
	if parameters == nil {
		return typed(ErrProtocol, "progress parameters are required", nil)
	}
	_, err := codec.Marshal(&p.ProgressNotification{JSONRPC: "2.0", Method: "notifications/progress", Params: *parameters}, validation.MessageBounds())
	if err != nil {
		return typed(ErrProtocol, "progress parameters rejected", err)
	}
	return nil
}

func withoutResponseCache(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		result, err := next(ctx, method, request)
		if err != nil {
			return result, err
		}
		// Clear TTL before SDK convenience methods can retain a response. No
		// application response cache is enabled, including for foreign peers.
		switch value := result.(type) {
		case *sdk.DiscoverResult:
			value.TTLMs = 0
		case *sdk.ListToolsResult:
			value.TTLMs = 0
		case *sdk.ListPromptsResult:
			value.TTLMs = 0
		case *sdk.ListResourcesResult:
			value.TTLMs = 0
		case *sdk.ListResourceTemplatesResult:
			value.TTLMs = 0
		case *sdk.ReadResourceResult:
			value.TTLMs = 0
		}
		return result, nil
	}
}
