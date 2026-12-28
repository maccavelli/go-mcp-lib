package mcp_test

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// This external consumer imports only the owned packages. Its registry is
// reconciled with actual compiled-source declarations so an unreviewed export
// cannot silently fall outside the transitive signature check.
func TestOwnedPublicAPI(t *testing.T) {
	registry := map[string]reflect.Type{
		"Client": reflect.TypeFor[mcp.Client](), "ClientOptions": reflect.TypeFor[mcp.ClientOptions](),
		"ConnectOptions": reflect.TypeFor[mcp.ConnectOptions](),
		"ClientSession":  reflect.TypeFor[mcp.ClientSession](), "Server": reflect.TypeFor[mcp.Server](),
		"ServerOptions": reflect.TypeFor[mcp.ServerOptions](), "ServerSession": reflect.TypeFor[mcp.ServerSession](),
		"Transport":         reflect.TypeFor[mcp.Transport](),
		"HTTPServerOptions": reflect.TypeFor[mcp.HTTPServerOptions](),
		"ToolRegistration":  reflect.TypeFor[mcp.ToolRegistration](), "PromptRegistration": reflect.TypeFor[mcp.PromptRegistration](),
		"ResourceRegistration": reflect.TypeFor[mcp.ResourceRegistration](), "ResourceTemplateRegistration": reflect.TypeFor[mcp.ResourceTemplateRegistration](),
		"TypedError": reflect.TypeFor[mcp.TypedError](), "PinnedDependencies": reflect.TypeFor[mcp.PinnedDependencies](),
		"Request": reflect.TypeFor[mcp.Request](), "RequestContext": reflect.TypeFor[mcp.RequestContext[p.JSONValue]](),
		"ToolRequest": reflect.TypeFor[mcp.ToolRequest](), "PromptRequest": reflect.TypeFor[mcp.PromptRequest](),
		"ResourceRequest": reflect.TypeFor[mcp.ResourceRequest](), "MethodHandler": reflect.TypeFor[mcp.MethodHandler](),
		"Middleware": reflect.TypeFor[mcp.Middleware](), "ToolHandler": reflect.TypeFor[mcp.ToolHandler[any, any]](),
		"InputHandler":  reflect.TypeFor[mcp.InputHandler](),
		"PromptHandler": reflect.TypeFor[mcp.PromptHandler](), "ResourceHandler": reflect.TypeFor[mcp.ResourceHandler](),
		"NewServer": reflect.TypeOf(mcp.NewServer), "NewClient": reflect.TypeOf(mcp.NewClient),
		"Pins": reflect.TypeOf(mcp.Pins), "InMemoryTransport": reflect.TypeOf(mcp.InMemoryTransport),
		"AddTool": reflect.TypeOf(mcp.AddTool[any, any]), "AddPrompt": reflect.TypeOf(mcp.AddPrompt),
		"AddResource": reflect.TypeOf(mcp.AddResource), "AddResourceTemplate": reflect.TypeOf(mcp.AddResourceTemplate),
		"ErrProtocol": reflect.TypeOf(mcp.ErrProtocol), "ErrRegistration": reflect.TypeOf(mcp.ErrRegistration),
		"ErrToolCall": reflect.TypeOf(mcp.ErrToolCall), "ErrTransport": reflect.TypeOf(mcp.ErrTransport),
		"ErrResourceLimit": reflect.TypeOf(mcp.ErrResourceLimit), "ErrOverload": reflect.TypeOf(mcp.ErrOverload),
		"ErrCancelled":    reflect.TypeOf(mcp.ErrCancelled),
		"ErrInternal":     reflect.TypeOf(mcp.ErrInternal),
		"ErrStateInvalid": reflect.TypeOf(mcp.ErrStateInvalid), "ErrStateMismatch": reflect.TypeOf(mcp.ErrStateMismatch),
		"ErrStateExpired": reflect.TypeOf(mcp.ErrStateExpired), "ErrStateOversized": reflect.TypeOf(mcp.ErrStateOversized),
		"StateSealer": reflect.TypeFor[mcp.StateSealer](), "StateSealerOptions": reflect.TypeFor[mcp.StateSealerOptions](),
		"NewStateSealer": reflect.TypeOf(mcp.NewStateSealer),
		"SealState":      reflect.TypeOf(mcp.SealState[p.CallToolRequestParams]),
		"OpenState":      reflect.TypeOf(mcp.OpenState[p.CallToolRequestParams]),
		"InputRequired":  reflect.TypeOf(mcp.InputRequired),
		// Phase 2: result helpers (FA29) and private diagnostics (FA07, GC01, FA30).
		"TextResult": reflect.TypeOf(mcp.TextResult), "JSONResult": reflect.TypeOf(mcp.JSONResult),
		"ErrorResult": reflect.TypeOf(mcp.ErrorResult),
		"ImageResult": reflect.TypeOf(mcp.ImageResult), "ResourceLinkResult": reflect.TypeOf(mcp.ResourceLinkResult),
		"ResourceError":           reflect.TypeOf(mcp.ResourceError),
		"RedactedMeta":            reflect.TypeOf(mcp.RedactedMeta),
		"Diagnostic":              reflect.TypeFor[mcp.Diagnostic](),
		"DiagnosticToolPanic":     reflect.TypeOf(mcp.DiagnosticToolPanic),
		"DiagnosticHandlerPanic":  reflect.TypeOf(mcp.DiagnosticHandlerPanic),
		"DiagnosticForeignSchema": reflect.TypeOf(mcp.DiagnosticForeignSchema),
		"DiagnosticToolExcluded":  reflect.TypeOf(mcp.DiagnosticToolExcluded),
		// 0032 U21: a failed background subscriptions/listen (ClientOptions.ListenFailed).
		"ListenFailure": reflect.TypeFor[mcp.ListenFailure](),
	}
	actual := publicDeclarations(t)
	for name := range actual {
		if registry[name] == nil {
			t.Errorf("FAIL unreviewed public declaration: %s", name)
		}
	}
	for name := range registry {
		if !actual[name] {
			t.Errorf("FAIL stale public declaration probe: %s", name)
		}
	}
	// The compiler-backed SDK audit separately qualifies these alias closures.
	// Their transitive SDK data types form the allowed SDK subset here.
	aliases := []reflect.Type{
		reflect.TypeFor[p.Annotations](), reflect.TypeFor[p.ElicitResult](), reflect.TypeFor[p.Icon](),
		reflect.TypeFor[p.Implementation](), reflect.TypeFor[p.ProgressNotificationParams](),
		reflect.TypeFor[p.Prompt](), reflect.TypeFor[p.PromptArgument](), reflect.TypeFor[p.Resource](),
		reflect.TypeFor[p.ResourceContents](), reflect.TypeFor[p.ResourceTemplate](),
		reflect.TypeFor[p.ResourceUpdatedNotificationParams](), reflect.TypeFor[p.Role](),
		reflect.TypeFor[p.Tool](), reflect.TypeFor[p.ToolAnnotations](),
	}
	allowed := map[reflect.Type]bool{}
	seen := map[reflect.Type]bool{}
	for _, typ := range aliases {
		walkPublicType(typ, seen, func(value reflect.Type) {
			if strings.HasPrefix(value.PkgPath(), "github.com/modelcontextprotocol/go-sdk/") {
				allowed[value] = true
			}
		})
	}
	for name, typ := range registry {
		walkPublicType(typ, map[reflect.Type]bool{}, func(value reflect.Type) {
			if strings.HasPrefix(value.PkgPath(), "github.com/modelcontextprotocol/go-sdk/") && !allowed[value] {
				t.Errorf("FAIL public SDK reachability: %s reaches %s", name, value)
			}
		})
	}
}

// FA15: liveness is the era-dispatched Probe; no session exposes Ping.
func TestNoPublicPing(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[*mcp.ClientSession](), reflect.TypeFor[*mcp.ServerSession]()} {
		if _, ok := typ.MethodByName("Ping"); ok {
			t.Errorf("FAIL %s exposes Ping", typ)
		}
	}
	if _, ok := reflect.TypeFor[*mcp.ClientSession]().MethodByName("Probe"); !ok {
		t.Error("FAIL ClientSession lacks Probe")
	}
}

func publicDeclarations(t *testing.T) map[string]bool {
	t.Helper()
	selection, err := build.Default.ImportDir(".", build.IgnoreVendor)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]bool{}
	for _, name := range selection.GoFiles {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				if declaration.Recv == nil && declaration.Name.IsExported() {
					result[declaration.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range declaration.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Name.IsExported() {
							result[spec.Name.Name] = true
						}
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							if name.IsExported() {
								result[name.Name] = true
							}
						}
					}
				}
			}
		}
	}
	return result
}

func walkPublicType(typ reflect.Type, seen map[reflect.Type]bool, visit func(reflect.Type)) {
	if typ == nil || seen[typ] {
		return
	}
	seen[typ] = true
	visit(typ)
	path := typ.PkgPath()
	if path != "" && !strings.HasPrefix(path, "github.com/maccavelli/go-mcp-lib") && !strings.HasPrefix(path, "github.com/modelcontextprotocol/go-sdk/") {
		return
	}
	walk := func(value reflect.Type) { walkPublicType(value, seen, visit) }
	for _, receiver := range []reflect.Type{typ, reflect.PointerTo(typ)} {
		for method := range receiver.Methods() {
			method := method
			if method.PkgPath == "" {
				walk(method.Type)
			}
		}
	}
	switch typ.Kind() {
	case reflect.Pointer, reflect.Array, reflect.Slice, reflect.Chan:
		walk(typ.Elem())
	case reflect.Map:
		walk(typ.Key())
		walk(typ.Elem())
	case reflect.Struct:
		for field := range typ.Fields() {
			field := field
			if field.IsExported() {
				walk(field.Type)
			}
		}
	case reflect.Func:
		for in := range typ.Ins() {
			walk(in)
		}
		for out := range typ.Outs() {
			walk(out)
		}
	}
}
