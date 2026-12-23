package protocol

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

// 0028 K19: validation error text is part of the library's observable behaviour. This test records the text
// of every error class once, at the behaviour before the cache-key change, and compares later builds byte for
// byte. The golden file is written only by -update-golden and is never rewritten after its Phase 1 capture.
var updateGolden = flag.Bool("update-golden", false, "write internal/testdata/validation-errors.golden")

const validationGoldenPath = "../internal/testdata/validation-errors.golden"

type validationGoldenCase struct {
	name    string
	pointer string
	body    string
}

// validationGoldenCases holds at least one case per error class; every body fails its binding. Each body breaks
// exactly one place in the instance: the validator lists sibling failures in map order, which varies between
// runs (a case with two failing siblings, "nested-error" with a bad code and a bad message, differed between
// two runs of the unchanged tree and was replaced before the capture). No protocol binding refuses an unknown
// member (the schema sets no additionalProperties false at any binding's top level), so no case has one.
var validationGoldenCases = []validationGoldenCase{
	{"wrong-type", "#/$defs/TextContent", `{"type":"text","text":5}`},
	{"missing-required", "#/$defs/TextContent", `{"type":"text"}`},
	{"const-mismatch", "#/$defs/TextContent", `{"type":"image","text":"x"}`},
	{"missing-required-members", "#/$defs/CallToolRequestParams", `{"_meta":{},"name":"x"}`},
	{"missing-required-name", "#/$defs/CallToolRequestParams", `{"_meta":{"io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/protocolVersion":"x"}}`},
	{"enum-mismatch", "#/$defs/ListToolsResult", `{"cacheScope":"bogus","resultType":"complete","tools":[],"ttlMs":0}`},
	{"minimum", "#/$defs/ListToolsResult", `{"cacheScope":"public","resultType":"complete","tools":[],"ttlMs":-1}`},
	{"allof-code", "#/$defs/UnsupportedProtocolVersionError", `{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"m","data":{"requested":"x","supported":["y"]}}}`},
	{"allof-data", "#/$defs/UnsupportedProtocolVersionError", `{"jsonrpc":"2.0","id":1,"error":{"code":-32022,"message":"m","data":{"requested":"x","supported":[5]}}}`},
	{"oneof-items", "#/$defs/TitledSingleSelectEnumSchema", `{"type":"string","oneOf":[{"const":"a"}]}`},
	{"format-uri", "#/$defs/ResourceLink", `{"type":"resource_link","name":"n","uri":"not a uri"}`},
	{"format-byte", "#/$defs/ImageContent", `{"type":"image","mimeType":"image/png","data":"not base64!"}`},
	{"nested-content", "#/$defs/CallToolResult", `{"resultType":"complete","content":[{"type":"text","text":3}]}`},
	{"nested-resource", "#/$defs/EmbeddedResource", `{"type":"resource","resource":{"uri":1,"text":"t"}}`},
	{"nested-error", "#/$defs/JSONRPCErrorResponse", `{"jsonrpc":"2.0","error":{"code":"x","message":"m"}}`},
	{"malformed-json", "#/$defs/TextContent", `{"type":`},
}

// renderValidationGolden validates every case twice and returns the golden text.
func renderValidationGolden(t *testing.T, validate func(pointer string, body []byte) error) string {
	t.Helper()
	var out strings.Builder
	for _, c := range validationGoldenCases {
		for call := 1; call <= 2; call++ {
			err := validate(c.pointer, []byte(c.body))
			if err == nil {
				t.Errorf("FAIL %s call %d: the body validated; every golden case must fail", c.name, call)
				continue
			}
			fmt.Fprintf(&out, "%s %s %d %q\n", c.name, c.pointer, call, err.Error())
		}
	}
	return out.String()
}

// goldenDiff returns one message per difference between got and want; none means the two are byte for byte equal
// (K19). The line loop only names the case that differs; the closing byte comparison catches what a line
// comparison cannot see, such as a missing final newline or extra blank lines at the end.
func goldenDiff(got, want string) []string {
	if got == want {
		return nil
	}
	var out []string
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < max(len(gotLines), len(wantLines)); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			name, _, _ := strings.Cut(w, " ")
			if name == "" {
				name, _, _ = strings.Cut(g, " ")
			}
			out = append(out, fmt.Sprintf("FAIL %s: golden line %d differs\n got: %s\nwant: %s", name, i+1, g, w))
		}
	}
	return append(out, fmt.Sprintf("FAIL golden bytes differ: got %d bytes, want %d bytes", len(got), len(want)))
}

func compareValidationGolden(t *testing.T, got string) {
	t.Helper()
	want, err := os.ReadFile(validationGoldenPath)
	if err != nil {
		t.Fatalf("FAIL read golden: %v", err)
	}
	for _, msg := range goldenDiff(got, string(want)) {
		t.Error(msg)
	}
}

// TestGoldenDiffIsByteExact pins the comparison itself: a lost final newline and trailing blank lines are
// differences, and an equal text is none.
func TestGoldenDiffIsByteExact(t *testing.T) {
	base := "a x 1 \"e\"\nb y 1 \"f\"\n"
	cases := []struct {
		name string
		got  string
		diff bool
	}{
		{"equal", base, false},
		{"lost-final-newline", strings.TrimSuffix(base, "\n"), true},
		{"trailing-blank-line", base + "\n", true},
		{"trailing-blank-lines", base + "\n\n", true},
		{"changed-line", strings.Replace(base, "\"f\"", "\"g\"", 1), true},
	}
	for _, c := range cases {
		if got := len(goldenDiff(c.got, base)) > 0; got != c.diff {
			t.Errorf("FAIL %s: reported a difference = %v, want %v", c.name, got, c.diff)
		}
		if got := len(goldenDiff(base, c.got)) > 0; got != c.diff {
			t.Errorf("FAIL %s (reversed): reported a difference = %v, want %v", c.name, got, c.diff)
		}
	}
}

func TestValidationErrorsGolden(t *testing.T) {
	got := renderValidationGolden(t, validateBinding)
	if t.Failed() {
		return
	}
	if *updateGolden {
		if err := os.WriteFile(validationGoldenPath, []byte(got), 0o644); err != nil {
			t.Fatalf("FAIL write golden: %v", err)
		}
		return
	}
	compareValidationGolden(t, got)

	// 0028 Phase 3, K13 and K19: the same cases against a fresh adapter and an empty memo, so call 1 of each case
	// is a true miss whatever other tests did to the shared state, and call 2 is a memo hit. Both legs compare
	// against the unchanged golden.
	adapter, err := newProtocolAdapter()
	if err != nil {
		t.Fatalf("FAIL newProtocolAdapter: %v", err)
	}
	var memo bindingMemo
	fresh := renderValidationGolden(t, func(pointer string, body []byte) error {
		return memo.validate(adapter, pointer, body)
	})
	if t.Failed() {
		return
	}
	compareValidationGolden(t, fresh)
}
