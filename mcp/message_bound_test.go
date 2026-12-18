package mcp_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
)

// TestMessageBoundSites is the reviewed table for V45. Message-path calls take
// validation.MessageBounds. Library-owned calls and the codec default keep
// codec.DefaultBounds. The session raw check passes the resolved bounds value.
func TestMessageBoundSites(t *testing.T) {
	root := moduleRoot(t)
	got := scanCodecCalls(t, root)
	for key, want := range reviewedBounds {
		if arg, ok := got[key]; !ok {
			t.Errorf("FAIL sites: missing %s", key)
		} else if arg != want {
			t.Errorf("FAIL sites: %s bounds %q, want %q", key, arg, want)
		}
		delete(got, key)
	}
	for key, arg := range got {
		t.Errorf("FAIL sites: unreviewed %s bounds %q", key, arg)
	}
}

func TestMessageCeiling(t *testing.T) {
	under := strings.Repeat("a", 5<<20)
	built, err := mcp.JSONResult(under)
	if err != nil || built == nil {
		t.Errorf("FAIL ceiling-under: a 5 MiB value was not built: %v", err)
	}
	_, err = mcp.ImageResult("image/png", strings.Repeat("A", 64<<20+1))
	var frame *codec.Error
	if err == nil || !errors.As(err, &frame) {
		t.Errorf("FAIL ceiling-over: want the codec frame error in the chain, got %v", err)
	}
}

func TestLargeJSONResultFollowsFrame(t *testing.T) {
	value := strings.Repeat("a", 5<<20)
	result, err := mcp.JSONResult(value)
	if err != nil || result == nil {
		t.Fatalf("FAIL large-json: construction: %v", err)
	}
	text, err := result.Content[0].AsTextContent()
	if err != nil || !strings.Contains(text.Text, value[:16]) {
		t.Errorf("FAIL large-json: text block: %v", err)
	}
}

func scanCodecCalls(t *testing.T, root string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	got := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if name == ".git" || name == ".cache" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("FAIL sites: parse %s: %v", path, err)
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ordinal := map[string]int{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee := callName(call.Fun)
				if callee != "codec.Marshal" && callee != "codec.Unmarshal" && callee != "codec.ValidateRaw" && callee != "codec.DefaultBounds" && callee != "DefaultBounds" {
					return true
				}
				ordinal[callee]++
				arg := ""
				if callee != "codec.DefaultBounds" && callee != "DefaultBounds" && len(call.Args) > 0 {
					arg = sourceExpr(fset, call.Args[len(call.Args)-1])
				}
				key := rel + " " + fn.Name.Name + " " + callee + " #" + strconv.Itoa(ordinal[callee])
				got[key] = arg
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func callName(expr ast.Expr) string {
	switch n := expr.(type) {
	case *ast.SelectorExpr:
		if id, ok := n.X.(*ast.Ident); ok {
			return id.Name + "." + n.Sel.Name
		}
		return n.Sel.Name
	case *ast.Ident:
		return n.Name
	default:
		return ""
	}
}

func sourceExpr(fset *token.FileSet, expr ast.Expr) string {
	start, end := fset.Position(expr.Pos()), fset.Position(expr.End())
	body, err := os.ReadFile(start.Filename)
	if err != nil || start.Offset < 0 || end.Offset > len(body) {
		return "?"
	}
	return strings.TrimSpace(string(body[start.Offset:end.Offset]))
}

// reviewedBounds is the post-lift classification. A message-path call that
// still says codec.DefaultBounds is a failure.
var reviewedBounds = map[string]string{
	"codec/codec.go DuplicateNames DefaultBounds #1":                     "",
	"internal/transporthandle/policy.go raw codec.DefaultBounds #1":      "",
	"internal/transporthandle/policy.go raw codec.ValidateRaw #1":        "bounds",
	"internal/validation/bounds.go MessageBounds codec.DefaultBounds #1": "",
	"internal/validation/exact.go exactUnmarshal codec.Unmarshal #1":     "codec.DefaultBounds()",
	"mcp/client.go NewClient codec.Marshal #1":                           "codec.DefaultBounds()",
	"mcp/client.go Probe codec.Marshal #1":                               "codec.DefaultBounds()",
	"mcp/client.go CallTool codec.Marshal #1":                            "validation.MessageBounds()",
	"mcp/client.go CallTool codec.Unmarshal #1":                          "validation.MessageBounds()",
	"mcp/internal/sdkbridge/codec.go FromSDK codec.Unmarshal #1":         "validation.MessageBounds()",
	"mcp/internal/sdkbridge/codec.go ToSDK codec.Marshal #1":             "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Marshal #1":     "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Unmarshal #1":   "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Marshal #2":     "validation.MessageBounds()",
	"mcp/notifications.go validateProgress codec.Marshal #1":             "validation.MessageBounds()",
	"mcp/operations.go requestMeta codec.Marshal #1":                     "codec.DefaultBounds()",
	"mcp/operations.go requestMeta codec.Unmarshal #1":                   "codec.DefaultBounds()",
	"mcp/output.go decodeExact codec.Marshal #1":                         "validation.MessageBounds()",
	"mcp/output.go decodeExact codec.Unmarshal #1":                       "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Unmarshal #1":                   "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Unmarshal #2":                   "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Unmarshal #3":                   "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Unmarshal #4":                   "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Unmarshal #5":                   "validation.MessageBounds()",
	"mcp/peer_results.go peerTools codec.Marshal #1":                     "validation.MessageBounds()",
	"mcp/requeststate.go SealState codec.Marshal #1":                     "codec.DefaultBounds()",
	"mcp/requeststate.go OpenState codec.Unmarshal #1":                   "codec.DefaultBounds()",
	"mcp/requeststate.go salientDigest codec.Marshal #1":                 "validation.MessageBounds()",
	"mcp/requeststate.go salientDigest codec.Unmarshal #1":               "validation.MessageBounds()",
	"mcp/results.go JSONResult codec.Marshal #1":                         "validation.MessageBounds()",
	"mcp/schema.go normalize codec.Unmarshal #1":                         "validation.MessageBounds()",
	"mcp/schema.go normalize codec.Marshal #1":                           "validation.MessageBounds()",
	"mcp/snapshot.go cloneValue codec.Marshal #1":                        "validation.MessageBounds()",
	"mcp/snapshot.go cloneValue codec.Unmarshal #1":                      "validation.MessageBounds()",
	"mcp/subscriptions.go requestIDKey codec.Marshal #1":                 "codec.DefaultBounds()",
	"mcp/subscriptions.go EndSubscription codec.Marshal #1":              "validation.MessageBounds()",
	"mcp/tools.go AddTool codec.Unmarshal #1":                            "validation.MessageBounds()",
	"mcp/tools.go AddTool codec.Unmarshal #2":                            "validation.MessageBounds()",
	"mcp/tools.go deterministicJSON codec.ValidateRaw #1":                "validation.MessageBounds()",
	"protocol/codecs.go UnmarshalJSONFrom codec.Unmarshal #1":            "validation.MessageBounds()",
	"protocol/codecs.go NewNumber codec.ValidateRaw #1":                  "codec.DefaultBounds()",
	"protocol/codecs.go validateBinding codec.Unmarshal #1":              "codec.DefaultBounds()",
	"protocol/codecs.go validateBinding codec.Unmarshal #2":              "validation.MessageBounds()",
	"protocol/codecs.go marshalOwned codec.Marshal #1":                   "validation.MessageBounds()",
	"protocol/codecs.go unmarshalOwned codec.Unmarshal #1":               "validation.MessageBounds()",
	"protocol/codecs.go decodeVariant codec.Unmarshal #1":                "validation.MessageBounds()",
	"internal/validation/exact.go exactUnmarshal codec.DefaultBounds #1": "",
	"mcp/client.go NewClient codec.DefaultBounds #1":                     "",
	"mcp/client.go Probe codec.DefaultBounds #1":                         "",
	"mcp/operations.go requestMeta codec.DefaultBounds #1":               "",
	"mcp/operations.go requestMeta codec.DefaultBounds #2":               "",
	"mcp/requeststate.go SealState codec.DefaultBounds #1":               "",
	"mcp/requeststate.go OpenState codec.DefaultBounds #1":               "",

	"mcp/subscriptions.go requestIDKey codec.DefaultBounds #1":  "",
	"protocol/codecs.go NewNumber codec.DefaultBounds #1":       "",
	"protocol/codecs.go validateBinding codec.DefaultBounds #1": "",
}
