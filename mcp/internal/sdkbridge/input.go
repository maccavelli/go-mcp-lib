package sdkbridge

import (
	legacyjson "encoding/json"
	"fmt"

	"github.com/maccavelli/go-mcp-lib/codec"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// InputRequired adapts a canonical result through the SDK's public result/map
// codecs. The SDK requires an object for the optional, argument-free roots
// params. Normalize absence on a detached copy only; null remains invalid.
func InputRequired[SDK any](source *p.InputRequiredResult) (*SDK, error) {
	if source == nil {
		return nil, fmt.Errorf("mcp: missing input-required result")
	}
	body, err := codec.Marshal(source, codec.DefaultBounds())
	if err != nil {
		return nil, err
	}
	var object map[string]any
	if err := codec.Unmarshal(body, &object, codec.DefaultBounds()); err != nil {
		return nil, err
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
	body, err = codec.Marshal(object, codec.DefaultBounds())
	if err != nil {
		return nil, err
	}
	var result SDK
	if err := legacyjson.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("mcp: decode SDK input-required result: %w", err)
	}
	return &result, nil
}
