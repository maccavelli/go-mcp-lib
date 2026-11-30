package recall

import (
	"encoding/json/jsontext"
	"testing"

	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// The data member is returned as the exact bytes received: no re-decoding,
// member order, spacing and number spelling kept.
func TestExtractKeepsDataBytes(t *testing.T) {
	for raw, want := range map[string]string{
		`{"summary":"s","data":{"b":1, "a":9007199254740993.000}}`: `{"b":1, "a":9007199254740993.000}`,
		`{"z":1, "a":12345678901234567890}`:                        `{"z":1, "a":12345678901234567890}`,
		`{"data":1,"data":2}`:                                      `{"data":1,"data":2}`,
	} {
		result := &p.CallToolResult{ResultType: "complete", StructuredContent: p.Present(jsontext.Value(raw))}
		body, err := extract("get", result)
		if err != nil || string(body) != want {
			t.Errorf("FAIL %s: %s %v, want %s", raw, body, err, want)
		}
	}
}
