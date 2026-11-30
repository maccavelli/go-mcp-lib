// Package orchestrator detects orchestrator-owned processes and attaches the
// orchestrator signal to tool results.
//
// mcplib appended the signal to a result's content as an extra text block,
// where every client and model saw it as tool output. Under 0016 FA17 the
// signal travels only in the result's _meta, under the prefixed key MetaKey,
// so the orchestrator reads it from metadata and the content stays the tool's
// own.
package orchestrator

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"maps"
	"os"
	"strings"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// EnvOwned is set to "true" by the orchestrator on every server it spawns.
const EnvOwned = "MCP_ORCHESTRATOR_OWNED"

// MetaKey is the result _meta key that carries the Signal (FA17).
const MetaKey = "io.github.maccavelli/orchestratorSignal"

// Owned reports whether the orchestrator spawned this process: EnvOwned is
// exactly "true". The variable is read on every call; nothing is cached.
func Owned() bool {
	return os.Getenv(EnvOwned) == "true"
}

// Signal is the telemetry the orchestrator correlates with each tool call.
// Its wire members match mcplib's OrchestratorSignal.
type Signal struct {
	Success       bool    `json:"success"`
	Confidence    float64 `json:"confidence"`
	IntentContext string  `json:"intent_context"`
	Category      string  `json:"category"`
}

// failurePhrases are the text markers mcplib's ClassifySuccess treated as a
// soft failure.
var failurePhrases = [...]string{"no matches found", "target not identified", "could not find"}

// Classify estimates whether a tool result succeeded. An isError result is a
// certain failure (false, 1). Text content containing one of mcplib's failure
// phrases is a probable failure (false, 0.5). Anything else is a success
// (true, 1). A nil result is (false, 0).
func Classify(result *p.CallToolResult) (success bool, confidence float64) {
	if result == nil {
		return false, 0
	}
	if failed, _ := result.IsError.Get(); failed {
		return false, 1
	}
	for _, block := range result.Content {
		text, err := block.AsTextContent()
		if err != nil {
			continue
		}
		lower := strings.ToLower(text.Text)
		for _, phrase := range failurePhrases {
			if strings.Contains(lower, phrase) {
				return false, 0.5
			}
		}
	}
	return true, 1
}

// Inject stores signal in result's _meta under MetaKey, replacing an earlier
// signal and keeping every other _meta member. Content is never changed.
func Inject(result *p.CallToolResult, signal Signal) error {
	if result == nil {
		return errors.New("orchestrator: result is required")
	}
	body, err := json.Marshal(signal)
	if err != nil {
		return err
	}
	meta, _ := result.Meta.Get()
	additional := maps.Clone(meta.Additional)
	if additional == nil {
		additional = map[string]jsontext.Value{}
	}
	additional[MetaKey] = jsontext.Value(body)
	meta.Additional = additional
	result.Meta = p.Present(meta)
	return nil
}

// Middleware attaches a Signal to every tools/call result the server returns,
// with the called tool's name as intent and category, as mcplib did. Results
// that ask for input, and every other method, pass through unchanged. Install
// it only on an orchestrator-owned process:
//
//	if orchestrator.Owned() {
//		err = server.UseMiddleware(orchestrator.Middleware())
//	}
func Middleware() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			result, err := next(ctx, method, request)
			if err != nil || method != "tools/call" {
				return result, err
			}
			toolResult, ok := result.(*p.CallToolResult)
			if !ok || toolResult == nil {
				return result, err
			}
			name := ""
			if params, ok := request.Parameters().(*p.CallToolRequestParams); ok && params != nil {
				name = params.Name
			}
			success, confidence := Classify(toolResult)
			if err := Inject(toolResult, Signal{Success: success, Confidence: confidence, IntentContext: name, Category: name}); err != nil {
				return nil, err
			}
			return toolResult, nil
		}
	}
}
