package emit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/load"
	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/model"
	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/sdkmap"
)

// supportTopLevelNames returns every package-level name the codec support template declares: types, functions
// (not methods), variables and constants.
func supportTopLevelNames(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "codecs.go", supportSource, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("FAIL parse support template: %v", err)
	}
	var names []string
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				names = append(names, decl.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, spec.Name.Name)
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						if name.Name != "_" {
							names = append(names, name.Name)
						}
					}
				}
			}
		}
	}
	return names
}

// TestSupportNamesReserved (0028 Q8): every package-level name of the support template, the memo's
// newProtocolAdapter, bindingMemo and memoAfterGenerationRead included, is reserved, so a schema definition whose
// Go name matches one of them, case folded, is refused rather than colliding in the generated package.
func TestSupportNamesReserved(t *testing.T) {
	names := supportTopLevelNames(t)
	for _, want := range []string{"newProtocolAdapter", "bindingMemo", "memoAfterGenerationRead"} {
		found := false
		for _, name := range names {
			found = found || name == want
		}
		if !found {
			t.Errorf("FAIL support template declares no %s", want)
		}
	}
	for _, name := range names {
		first, size := utf8.DecodeRuneInString(name)
		definition := string(unicode.ToUpper(first)) + name[size:]
		t.Run(name, func(t *testing.T) {
			doc, err := load.New().LoadBytes("fixture", []byte(`{"$defs":{"`+definition+`":{"type":"string"}}}`))
			if err != nil {
				t.Fatal(err)
			}
			m, err := model.Build(doc)
			if err != nil {
				t.Fatal(err)
			}
			dispositions := &sdkmap.Result{Dispositions: map[string]string{definition: "owned"}}
			files, manifest, err := Render(Options{Revision: "fixture", Model: m, Dispositions: dispositions, PackagePath: "example.invalid/protocol"})
			if err == nil || !strings.Contains(err.Error(), "identifier collision") || files != nil || manifest != nil {
				t.Errorf("FAIL definition %s (support name %s) was not refused: output=%d manifest=%v error=%v", definition, name, len(files), manifest, err)
			}
		})
	}
}
