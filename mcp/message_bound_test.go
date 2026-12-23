package mcp_test

import (
	"context"
	"encoding/json"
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
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// TestMessageBoundSites is the reviewed table for V45. Message-path calls take
// validation.MessageBounds. Library-owned calls and the codec default keep
// codec.DefaultBounds. The session raw check passes the resolved bounds value.
func TestMessageBoundSites(t *testing.T) {
	t.Run("receiver-key", func(t *testing.T) {
		// Two methods of one name on different receivers, and a function of
		// that name, in one file: each keeps its own key (V45).
		dir := t.TempDir()
		fixture := "package fixture\n\n" +
			"type A struct{}\n\ntype B[T any] struct{}\n\n" +
			"func (A) Encode(v any) { _, _ = codec.Marshal(v, codec.DefaultBounds()) }\n\n" +
			"func (*B[T]) Encode(v any) { _, _ = codec.Marshal(v, validation.MessageBounds()) }\n\n" +
			"func Encode(v any) { _, _ = codec.Marshal(v, bounds) }\n"
		if err := os.WriteFile(filepath.Join(dir, "fixture.go"), []byte(fixture), 0o600); err != nil {
			t.Fatal(err)
		}
		compareSites(t, scanCodecCalls(t, dir), map[string]string{
			"fixture.go A.Encode codec.Marshal #1":       "codec.DefaultBounds()",
			"fixture.go A.Encode codec.DefaultBounds #1": "",
			"fixture.go (*B).Encode codec.Marshal #1":    "validation.MessageBounds()",
			"fixture.go Encode codec.Marshal #1":         "bounds",
		})
	})
	t.Run("reviewed", func(t *testing.T) {
		compareSites(t, scanCodecCalls(t, moduleRoot(t)), reviewedBounds)
	})
}

// compareSites reports, one FAIL line per key, a reviewed call that is
// missing, a bounds argument that differs, and a call nobody reviewed.
func compareSites(t *testing.T, got, reviewed map[string]string) {
	t.Helper()
	for key, want := range reviewed {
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

// funcKey names a function as a method expression does: (*T).M for a pointer
// receiver, T.M for a value receiver, M for a plain function. Type parameters
// are dropped.
func funcKey(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	receiver := receiverName(fn.Recv.List[0].Type)
	if strings.HasPrefix(receiver, "*") {
		return "(" + receiver + ")." + fn.Name.Name
	}
	return receiver + "." + fn.Name.Name
}

func receiverName(expr ast.Expr) string {
	switch n := expr.(type) {
	case *ast.StarExpr:
		return "*" + receiverName(n.X)
	case *ast.ParenExpr:
		return receiverName(n.X)
	case *ast.IndexExpr:
		return receiverName(n.X)
	case *ast.IndexListExpr:
		return receiverName(n.X)
	case *ast.Ident:
		return n.Name
	default:
		return "?"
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

type largeOut struct {
	Blob string `json:"blob"`
}

// V45: a 5 MiB JSONResult and a 5 MiB typed Out are built and delivered at a
// 16 MiB frame.
func TestLargeJSONResultFollowsFrame(t *testing.T) {
	value := strings.Repeat("a", 5<<20)
	t.Run("in-process", func(t *testing.T) {
		result, err := mcp.JSONResult(value)
		if err != nil || result == nil {
			t.Fatalf("FAIL large-json: construction: %v", err)
		}
		text, err := result.Content[0].AsTextContent()
		if err != nil || text.Text != `"`+value+`"` {
			t.Errorf("FAIL large-json: text block: %d bytes, %v", len(text.Text), err)
		}
	})
	server := consumerServer(t, nil)
	addSmallTool(t, server)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "json"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.JSONResult(largeOut{Blob: value})
			return result, nil, err
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "typed"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, largeOut, error) {
			return nil, largeOut{Blob: value}, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := connectBounded(t, server, frameOf(16<<20), frameOf(16<<20))
	for _, tool := range []string{"json", "typed"} {
		t.Run("stream-16/"+tool, func(t *testing.T) {
			result, err := client.CallTool(consumerDeadline(t), tool, nil)
			if err != nil || result == nil {
				t.Fatalf("FAIL large-json %s: not delivered: %v", tool, err)
			}
			structured, ok := result.StructuredContent.Get()
			var got largeOut
			if !ok || json.Unmarshal(structured, &got) != nil || got.Blob != value {
				t.Errorf("FAIL large-json %s: structuredContent %d bytes, blob %d bytes, want %d", tool, len(structured), len(got.Blob), len(value))
			}
			if text := resultText(t, result); !strings.Contains(text, value) {
				t.Errorf("FAIL large-json %s: text block %d bytes does not carry the value", tool, len(text))
			}
		})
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
		rel = filepath.ToSlash(rel)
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
				key := rel + " " + funcKey(fn) + " " + callee + " #" + strconv.Itoa(ordinal[callee])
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
	"codec/codec.go DuplicateNames DefaultBounds #1":                         "",
	"internal/transporthandle/policy.go limits.raw codec.DefaultBounds #1":   "",
	"internal/transporthandle/policy.go limits.raw codec.ValidateRaw #1":     "bounds",
	"internal/validation/bounds.go MessageBounds codec.DefaultBounds #1":     "",
	"internal/validation/exact.go exactUnmarshal codec.Unmarshal #1":         "codec.DefaultBounds()",
	"mcp/client.go NewClient codec.Marshal #1":                               "codec.DefaultBounds()",
	"mcp/client.go (*ClientSession).Probe codec.Marshal #1":                  "codec.DefaultBounds()",
	"mcp/client.go (*ClientSession).CallTool codec.Marshal #1":               "validation.MessageBounds()",
	"mcp/client.go (*ClientSession).CallTool codec.Unmarshal #1":             "validation.MessageBounds()",
	"mcp/internal/sdkbridge/codec.go FromSDK codec.Unmarshal #1":             "validation.MessageBounds()",
	"mcp/internal/sdkbridge/codec.go ToSDK codec.Marshal #1":                 "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Marshal #1":         "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Unmarshal #1":       "validation.MessageBounds()",
	"mcp/internal/sdkbridge/input.go InputRequired codec.Marshal #2":         "validation.MessageBounds()",
	"mcp/notifications.go validateProgress codec.Marshal #1":                 "validation.MessageBounds()",
	"mcp/operations.go (*ClientSession).requestMeta codec.Marshal #1":        "codec.DefaultBounds()",
	"mcp/operations.go (*ClientSession).requestMeta codec.Unmarshal #1":      "codec.DefaultBounds()",
	"mcp/output.go decodeExact codec.Marshal #1":                             "validation.MessageBounds()",
	"mcp/output.go decodeExact codec.Unmarshal #1":                           "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Unmarshal #1":      "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Unmarshal #2":      "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Unmarshal #3":      "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Unmarshal #4":      "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Unmarshal #5":      "validation.MessageBounds()",
	"mcp/peer_results.go (*ClientSession).peerTools codec.Marshal #1":        "validation.MessageBounds()",
	"mcp/requeststate.go SealState codec.Marshal #1":                         "codec.DefaultBounds()",
	"mcp/requeststate.go OpenState codec.Unmarshal #1":                       "codec.DefaultBounds()",
	"mcp/requeststate.go salientDigest codec.Marshal #1":                     "validation.MessageBounds()",
	"mcp/requeststate.go salientDigest codec.Unmarshal #1":                   "validation.MessageBounds()",
	"mcp/results.go JSONResult codec.Marshal #1":                             "validation.MessageBounds()",
	"mcp/schema.go (*declaredSchema).normalize codec.Unmarshal #1":           "validation.MessageBounds()",
	"mcp/schema.go (*declaredSchema).normalize codec.Marshal #1":             "validation.MessageBounds()",
	"mcp/snapshot.go cloneValue codec.Marshal #1":                            "validation.MessageBounds()",
	"mcp/snapshot.go cloneValue codec.Unmarshal #1":                          "validation.MessageBounds()",
	"mcp/subscriptions.go requestIDKey codec.Marshal #1":                     "codec.DefaultBounds()",
	"mcp/subscriptions.go (*ServerSession).EndSubscription codec.Marshal #1": "validation.MessageBounds()",
	"mcp/tools.go AddTool codec.Unmarshal #1":                                "validation.MessageBounds()",
	"mcp/tools.go AddTool codec.Unmarshal #2":                                "validation.MessageBounds()",
	"mcp/tools.go deterministicJSON codec.ValidateRaw #1":                    "validation.MessageBounds()",
	"protocol/codecs.go (*Field).UnmarshalJSONFrom codec.Unmarshal #1":       "validation.MessageBounds()",
	"protocol/codecs.go NewNumber codec.ValidateRaw #1":                      "codec.DefaultBounds()",
	"protocol/codecs.go newProtocolAdapter codec.Unmarshal #1":               "codec.DefaultBounds()",
	"protocol/codecs.go (*bindingMemo).validate codec.Unmarshal #1":          "validation.MessageBounds()",
	"protocol/codecs.go marshalOwned codec.Marshal #1":                       "validation.MessageBounds()",
	"protocol/codecs.go unmarshalOwned codec.Unmarshal #1":                   "validation.MessageBounds()",
	"protocol/codecs.go decodeVariant codec.Unmarshal #1":                    "validation.MessageBounds()",
	"internal/validation/exact.go exactUnmarshal codec.DefaultBounds #1":     "",
	"mcp/client.go NewClient codec.DefaultBounds #1":                         "",
	"mcp/client.go (*ClientSession).Probe codec.DefaultBounds #1":            "",
	"mcp/operations.go (*ClientSession).requestMeta codec.DefaultBounds #1":  "",
	"mcp/operations.go (*ClientSession).requestMeta codec.DefaultBounds #2":  "",
	"mcp/requeststate.go SealState codec.DefaultBounds #1":                   "",
	"mcp/requeststate.go OpenState codec.DefaultBounds #1":                   "",

	"mcp/subscriptions.go requestIDKey codec.DefaultBounds #1":     "",
	"protocol/codecs.go NewNumber codec.DefaultBounds #1":          "",
	"protocol/codecs.go newProtocolAdapter codec.DefaultBounds #1": "",
}
