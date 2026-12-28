package sdkbridge

import (
	"bytes"
	legacyjson "encoding/json"
	"github.com/maccavelli/go-mcp-lib/codec"
	"testing"

	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestInputRequestParamsBoundary(t *testing.T) {
	absent := []byte(`{"roots":{"method":"roots/list"}}`)
	present := []byte(`{"roots":{"method":"roots/list","params":{}}}`)
	for _, raw := range [][]byte{absent, present} {
		var owned p.InputRequests
		if err := codec.Unmarshal(raw, &owned, codec.DefaultBounds()); err != nil {
			t.Errorf("FAIL canonical roots control: %v", err)
		}
	}
	// go-sdk v1.9.1 accepts a roots/list input request with absent params
	// (0032 U20, #1517); earlier releases rejected it. input.go's
	// normalisation stays.
	var direct sdk.InputRequestMap
	if err := legacyjson.Unmarshal(absent, &direct); err != nil {
		t.Errorf("FAIL pinned SDK absent-params premise changed: %v", err)
	}
	if err := legacyjson.Unmarshal(present, &direct); err != nil {
		t.Errorf("FAIL pinned SDK empty-params control: %v", err)
	}
}

func TestInputRequiredRootsAdapter(t *testing.T) {
	for _, params := range []string{"", `,"params":{}`} {
		body := []byte(`{"resultType":"input_required","requestState":"preserved","inputRequests":{"roots":{"method":"roots/list"` + params + `}}}`)
		var owned p.InputRequiredResult
		if err := codec.Unmarshal(body, &owned, codec.DefaultBounds()); err != nil {
			t.Fatal(err)
		}
		before, err := codec.Marshal(&owned, codec.DefaultBounds())
		if err != nil {
			t.Fatal(err)
		}
		result, err := InputRequired[sdk.CallToolResult](&owned)
		if err != nil || result == nil || !result.NeedsInput() || len(result.InputRequests) != 1 || result.RequestState != "preserved" {
			t.Errorf("FAIL valid omitted roots params rejected: %+v %v", result, err)
		}
		after, err := codec.Marshal(&owned, codec.DefaultBounds())
		if err != nil || !bytes.Equal(before, after) {
			t.Error("FAIL roots adaptation mutated canonical input")
		}
	}
	var invalid p.InputRequiredResult
	if err := codec.Unmarshal([]byte(`{"resultType":"input_required","inputRequests":{"roots":{"method":"roots/list","params":null}}}`), &invalid, codec.DefaultBounds()); err == nil {
		t.Error("FAIL null roots params accepted")
	}
}

// TestInputRequiredStateOnlyMarksInput pins the bridge half of a state-only
// result: the pinned SDK marks a result input-required only when its
// InputRequests map is non-nil (mrtr.go handleMultiRoundTripResult), so a
// state-only result must reach it with an empty, non-nil map.
func TestInputRequiredStateOnlyMarksInput(t *testing.T) {
	var owned p.InputRequiredResult
	if err := codec.Unmarshal([]byte(`{"resultType":"input_required","requestState":"opaque"}`), &owned, codec.DefaultBounds()); err != nil {
		t.Fatal(err)
	}
	tool, err := InputRequired[sdk.CallToolResult](&owned)
	if err != nil || tool.InputRequests == nil || len(tool.InputRequests) != 0 || tool.RequestState != "opaque" {
		t.Errorf("FAIL tools/call state-only result: %+v %v", tool, err)
	}
	prompt, err := InputRequired[sdk.GetPromptResult](&owned)
	if err != nil || prompt.InputRequests == nil || len(prompt.InputRequests) != 0 || prompt.RequestState != "opaque" {
		t.Errorf("FAIL prompts/get state-only result: %+v %v", prompt, err)
	}
	resource, err := InputRequired[sdk.ReadResourceResult](&owned)
	if err != nil || resource.InputRequests == nil || len(resource.InputRequests) != 0 || resource.RequestState != "opaque" {
		t.Errorf("FAIL resources/read state-only result: %+v %v", resource, err)
	}
	var both p.InputRequiredResult
	if err := codec.Unmarshal([]byte(`{"resultType":"input_required","inputRequests":{"roots":{"method":"roots/list"}}}`), &both, codec.DefaultBounds()); err != nil {
		t.Fatal(err)
	}
	if result, err := InputRequired[sdk.CallToolResult](&both); err != nil || len(result.InputRequests) != 1 || result.RequestState != "" {
		t.Errorf("FAIL requests-only result changed: %+v %v", result, err)
	}
}

func TestInputCodecDiscriminators(t *testing.T) {
	for _, body := range []string{
		`{"request":{"roots":[{"uri":"file:///actual"}]}}`,
		`{"request":{"role":"assistant","model":"actual","content":{"type":"text","text":"actual"}}}`,
		`{"request":{"action":"accept","content":{"ok":true}}}`,
	} {
		var value p.InputResponses
		if err := codec.Unmarshal([]byte(body), &value, codec.DefaultBounds()); err != nil {
			t.Fatal(err)
		}
		converted, err := ToSDK[sdk.InputResponseMap](&value)
		if err != nil {
			t.Errorf("FAIL public SDK map codec valid control: %v", err)
			continue
		}
		if _, err := FromSDK[p.InputResponses](converted); err != nil {
			t.Errorf("FAIL public SDK discriminator round trip: %v", err)
		}
	}
	for _, body := range []string{`{"request":{}}`, `{"request":{"role":"wrong"}}`, `{"request":{"roots":null}}`, `{"request":{"action":"wrong"}}`} {
		// Start with raw data so the actual SDK codec is exercised even when the
		// canonical type's own unmarshaler would reject it earlier.
		var raw map[string]any
		if err := codec.Unmarshal([]byte(body), &raw, codec.DefaultBounds()); err != nil {
			t.Fatal(err)
		}
		converted, err := ToSDK[sdk.InputResponseMap](&raw)
		if err == nil {
			_, err = FromSDK[p.InputResponses](converted)
		}
		if err == nil {
			t.Errorf("FAIL public SDK discriminator corruption accepted: %s", body)
		}
	}
}
