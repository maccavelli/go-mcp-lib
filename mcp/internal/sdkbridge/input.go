package sdkbridge

import (
	legacyjson "encoding/json"
	"fmt"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// InputRequired adapts a canonical result through the SDK's public result/map
// codecs. The SDK requires an object for the optional, argument-free roots
// params. Normalize absence on a detached copy only; null remains invalid.
//
// A state-only result (requestState without inputRequests) is valid MRTR.
// Earlier go-sdk releases marked a result input-required only when its
// InputRequests map was non-nil; go-sdk v1.9.1 also marks one with a
// requestState (mrtr.go asksForInput, #1365), so the workaround is no longer
// needed and is kept as harmless (0032 U22; its removal is follow-up F3).
// Such a result reaches the SDK with an empty, non-nil map, which it encodes
// as "inputRequests":{} beside the state.
func InputRequired[SDK any](source *p.InputRequiredResult) (*SDK, error) {
	if source == nil {
		return nil, fmt.Errorf("mcp: missing input-required result")
	}
	body, err := codec.Marshal(source, validation.MessageBounds())
	if err != nil {
		return nil, err
	}
	var object map[string]any
	if err := codec.Unmarshal(body, &object, validation.MessageBounds()); err != nil {
		return nil, err
	}
	if state, _ := object["requestState"].(string); state != "" && object["inputRequests"] == nil {
		object["inputRequests"] = map[string]any{}
	}
	requests, _ := object["inputRequests"].(map[string]any)
	for _, value := range requests {
		request, ok := value.(map[string]any)
		if !ok || request["method"] != "roots/list" {
			continue
		}
		if _, present := request["params"]; !present {
			request["params"] = map[string]any{}
		}
	}
	body, err = codec.Marshal(object, validation.MessageBounds())
	if err != nil {
		return nil, err
	}
	var result SDK
	if err := legacyjson.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("mcp: decode SDK input-required result: %w", err)
	}
	return &result, nil
}
