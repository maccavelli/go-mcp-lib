package mcp

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"runtime/debug"
	"strings"
	"unicode"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ToolRegistration declares a typed tool. Nil schemas use the pinned public
// inference API; Out=any has no inferred output schema. Explicit schemas and
// inferred declarations are validated before SDK registration, without fallback.
// Custom JSON v2 codecs and field encoding options beyond omission need explicit
// schemas: the pinned reflection library cannot infer those wire shapes.
type ToolRegistration struct {
	Name         string
	Title        string
	Description  string
	InputSchema  any
	OutputSchema any
	Annotations  *p.ToolAnnotations
}

func (r *ToolRegistration) validate() error {
	if r == nil || r.Name == "" {
		return typed(ErrRegistration, "tool name is required", nil)
	}
	if len(r.Name) > 128 || strings.IndexFunc(r.Name, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("_.-", c)
	}) >= 0 {
		return typed(ErrRegistration, "invalid tool name", nil)
	}
	return nil
}

// AddTool registers an owned typed adapter through the SDK's public low-level
// registration API. Canonical validation precedes user code and final emission.
//
// Schemas: a nil InputSchema is inferred from In; an inferred struct schema is
// closed (additionalProperties false), so unknown argument members are
// rejected. An explicit InputSchema must declare "type": "object" at its root;
// it is never patched. A concrete Out declares an inferred outputSchema and
// every non-error result's structuredContent is validated against it, after
// all middleware; Out = any declares none and nothing is validated (FA28).
// For raw proxying, use In = jsontext.Value with an explicit InputSchema: the
// handler then receives the argument bytes exactly.
//
// Results: arguments that fail the input schema produce an isError result
// naming the location and keyword, and the handler does not run (FA26). A nil
// result with a nil error is an empty content array (FA08). When the handler
// returns a nil result with a structured Out, the library adds the serialized
// JSON as a text block; an explicit result is emitted as returned, including
// structured-only content (FA06). An isError result carries only the
// structuredContent the handler set and is not validated (FA27). A handler
// panic becomes a sanitized isError result and a ServerOptions.Diagnostics
// event; the panic value never reaches the client (FA07).
func AddTool[In, Out any](s *Server, reg *ToolRegistration, handler ToolHandler[In, Out]) error {
	if s == nil {
		return typed(ErrRegistration, "server is required", nil)
	}
	if err := reg.validate(); err != nil {
		return err
	}
	if handler == nil {
		return typed(ErrRegistration, "tool handler is required", nil)
	}
	inputDoc, _, err := inferredSchema[In](reg.InputSchema, true)
	if err != nil {
		return typed(ErrRegistration, "input inference failed", err)
	}
	input, err := prepareSchema(reg.Name, "input", inputDoc)
	if err != nil {
		return err
	}
	outputDoc, pointerZero, err := inferredSchema[Out](reg.OutputSchema, false)
	if err != nil {
		return typed(ErrRegistration, "output inference failed", err)
	}
	output, err := prepareSchema(reg.Name, "output", outputDoc)
	if err != nil {
		return err
	}
	annotations, err := cloneValue(reg.Annotations)
	if err != nil {
		return typed(ErrRegistration, "invalid tool annotations", err)
	}
	tool := &sdk.Tool{Name: reg.Name, Title: reg.Title, Description: reg.Description, InputSchema: input.document, Annotations: annotations}
	if output != nil {
		tool.OutputSchema = output.document
	}
	name := reg.Name // Do not capture the caller's mutable declaration.
	bridge := func(ctx context.Context, request *sdk.CallToolRequest) (response *sdk.CallToolResult, returned error) {
		// FA07: a handler panic becomes a sanitized isError result; the panic
		// value goes only to the server's private diagnostics.
		defer func() {
			if recovered := recover(); recovered != nil {
				diagnose(ctx, s.opts.Diagnostics, Diagnostic{Event: DiagnosticToolPanic, Tool: name, Detail: "tool handler panicked", Cause: panicCause(recovered)})
				response, returned = toolErrorResult("tool handler panicked; the failure was recorded by the server"), nil
			}
		}()
		raw, err := normalizedToolInput(ctx, name, request.Params.Arguments, input)
		if err != nil {
			// FA26: a middleware-transformed argument set that fails the schema
			// is a tool execution error, like the admitted one.
			return toolErrorResult(argumentViolation(err)), nil
		}
		var in In
		if err := codec.Unmarshal(raw, &in, validation.MessageBounds()); err != nil {
			return nil, typed(ErrProtocol, "typed tool arguments rejected", err)
		}
		params, err := sdkbridge.FromSDK[p.CallToolRequestParams](request.Params)
		if err != nil {
			return nil, typed(ErrProtocol, "tool request rejected", err)
		}
		owned := &ToolRequest{Params: params, session: ownedServerSession(ctx, request.Session), protocolVersion: request.ProtocolVersion(), headers: copiedRequestHeaders(request),
			declared: requestCapabilities(request)}
		result, out, err := handler(ctx, owned, in)
		if err != nil {
			if ctx.Err() != nil {
				return nil, typed(ErrCancelled, "tool cancelled", ctx.Err())
			}
			var classified *TypedError
			if errorsAsProtocol(err, &classified) {
				return nil, err
			}
			failure := &sdk.CallToolResult{}
			failure.SetError(typed(ErrToolCall, "tool handler failed", err))
			return failure, nil
		}
		if ctx.Err() != nil {
			// 0029 R23: a cancelled call stops at this pass boundary, before
			// its result is converted and validated.
			return nil, typed(ErrCancelled, "operation cancelled", ctx.Err())
		}
		if owned.inputRequired != nil {
			return inputRequiredResult[sdk.CallToolResult](request, owned.inputRequired)
		}
		if result == nil {
			response = &sdk.CallToolResult{}
		} else {
			response, err = ownedToolResult(result)
			if err != nil {
				return nil, serverFault("tool result rejected", err)
			}
		}
		var value any = out
		if pointerZero != nil && reflect.ValueOf(out).IsNil() {
			value = pointerZero
		}
		// FA27: an isError result carries only what the handler set; the zero
		// Out of a failed call is not structured output.
		if value != nil && !response.IsError {
			raw, err = deterministicJSON(value)
			if err != nil {
				return nil, typed(ErrToolCall, "tool output encoding failed", err)
			}
			if output != nil {
				// Apply property defaults here; the outer result guard performs the
				// single final schema check after every user transformation.
				var decoded any
				if err = codec.Unmarshal(raw, &decoded, validation.MessageBounds()); err == nil {
					if decoded == nil {
						if object, ok := output.document.(map[string]any); ok && object["type"] == "object" {
							decoded = map[string]any{}
						}
					}
					err = output.defaults.apply(decoded)
					if err == nil {
						raw, err = deterministicJSON(decoded)
					}
				}
				if err != nil {
					return nil, typed(ErrToolCall, "tool output defaults failed", err)
				}
			}
			response.StructuredContent = json.RawMessage(raw)
			// FA06: only a result the library builds itself gains the serialized
			// text block (the specification's SHOULD); a handler's explicit
			// result, including structured-only content, passes unchanged.
			if result == nil {
				response.Content = []sdk.Content{&sdk.TextContent{Text: string(raw)}}
			}
		}
		if response.Content == nil {
			response.Content = []sdk.Content{}
		}
		return response, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := "tool:" + name
	if _, exists := s.registered[key]; exists {
		return typed(ErrRegistration, "tool already registered", nil)
	}
	// The SDK looks the tool up again after admission. A call admitted to an
	// earlier registration under this name, removed and replaced in between,
	// runs that registration's handler: the handler and the output schema
	// check always come from the registration the call was admitted to.
	dispatch := func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		if admitted, ok := ctx.Value(admittedToolKey{}).(admittedTool); ok && admitted.name == name && admitted.call != nil {
			return admitted.call(ctx, request)
		}
		return bridge(ctx, request)
	}
	// All declaration failures are checked above, so the SDK registration
	// cannot panic on them.
	s.sdk.AddTool(tool, dispatch)
	entry := registration{kind: "tool", name: name, input: input, call: bridge, tool: tool, dispatch: dispatch}
	if output != nil {
		entry.output = output.compiled
		s.output.store(name, output.compiled)
	}
	s.registered[key] = entry
	return nil
}

// RemoveTools removes the named tools (FA03). Unknown names are ignored. The
// change reaches modern clients listening through subscriptions/listen and
// legacy sessions as notifications/tools/list_changed. A call admitted before
// the removal completes on its original handler and output schema (FA24),
// even when the name is registered again meanwhile; a call whose tool is gone
// before dispatch reaches it, and every later call, is answered -32602
// Unknown tool. The same name may be registered again afterwards.
//
// The tools capability follows a current registration unless
// ServerOptions.DeclareTools is set: a server whose tool set can become empty
// (a reload) declares it, so tools/list keeps answering, possibly empty
// (FA31).
func (s *Server) RemoveTools(names ...string) {
	if s == nil || len(names) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := make([]string, 0, len(names))
	for _, name := range names {
		if _, exists := s.registered["tool:"+name]; !exists {
			continue
		}
		delete(s.registered, "tool:"+name)
		s.output.remove(name)
		removed = append(removed, name)
	}
	if len(removed) != 0 {
		// The SDK debounces and sends list_changed asynchronously; it never
		// calls back into this server under its own lock.
		s.sdk.RemoveTools(removed...)
	}
}

// NotifyToolsChanged tells clients to re-read the tool list, as AddTool and
// RemoveTools do, without changing it: legacy sessions receive
// notifications/tools/list_changed, and 2026-07-28 clients receive it on each
// open subscriptions/listen that asked for tool changes (a client with no such
// listen receives nothing). The tools capability is unchanged; the
// notification is sent with or without ServerOptions.DeclareTools.
//
// It re-registers one current tool with the SDK unchanged, under the registry
// lock, so the SDK's own fan-out runs; tools/list content and order do not
// change, and no other name is ever listed or admitted. The send is
// asynchronous and reports no delivery: calls close together, and any AddTool
// or RemoveTools among them, produce one notification per session, and a
// session that is closing as it fires is skipped. With no session, or after
// Shutdown, nothing is sent. With no tool registered there is nothing to
// re-read: the call does nothing. A nil server is a no-op.
func (s *Server) NotifyToolsChanged() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var chosen *registration
	for _, entry := range s.registered {
		if entry.kind == "tool" && (chosen == nil || entry.name < chosen.name) {
			chosen = &entry
		}
	}
	if chosen == nil {
		return
	}
	if s.reregistered != nil {
		s.reregistered(chosen.tool.Name)
	}
	// The SDK treats a re-added tool as a change and debounces the send; it
	// never calls back into this server under its own lock.
	s.sdk.AddTool(chosen.tool, chosen.dispatch)
}

// deterministicJSON encodes structured output like codec.Marshal, with map
// members in sorted order: the client delivers the exact bytes (FA25), so the
// server's encoding is stable across calls.
func deterministicJSON(value any) ([]byte, error) {
	body, err := jsonv2.Marshal(value, json.OmitEmptyWithLegacySemantics(true), jsonv2.Deterministic(true))
	if err != nil {
		return nil, err
	}
	if _, err := codec.ValidateRaw(body, validation.MessageBounds()); err != nil {
		return nil, err
	}
	return body, nil
}

// toolErrorResult is a tool execution error with one text block. It is built
// through the owned result so it carries resultType when it short-circuits
// the SDK's own finalization.
func toolErrorResult(message string) *sdk.CallToolResult {
	result, err := ownedToolResult(ErrorResult(message))
	if err != nil {
		panic(err) // unreachable: an ErrorResult always validates
	}
	return result
}

// panicCause keeps a recovered panic value and its stack for operators.
func panicCause(recovered any) error {
	if err, ok := recovered.(error); ok {
		return fmt.Errorf("panic: %w\n%s", err, debug.Stack())
	}
	return fmt.Errorf("panic: %v\n%s", recovered, debug.Stack())
}

// argumentViolation renders an inputSchema failure as a bounded, actionable
// message naming each failing location and keyword (FA26). At most four
// leaves are named and the whole message is at most 512 runes, with control
// characters blanked; a non-schema failure gets a generic message.
func argumentViolation(err error) string {
	const prefix = "invalid arguments: "
	var detail *jsonschema.ValidationError
	if !errors.As(err, &detail) {
		return prefix + "the arguments do not match the tool's input schema"
	}
	var parts []string
	for _, unit := range detail.BasicOutput().Errors {
		if unit.Error == nil || len(parts) == 4 {
			continue
		}
		message := unit.Error.String()
		if strings.HasPrefix(message, "validation failed") {
			continue
		}
		location := unit.InstanceLocation
		if location == "" {
			location = "(root)"
		}
		keyword := unit.KeywordLocation[strings.LastIndex(unit.KeywordLocation, "/")+1:]
		parts = append(parts, location+": "+keyword+": "+message)
	}
	if len(parts) == 0 {
		parts = append(parts, "the arguments do not match the tool's input schema")
	}
	return boundedText(prefix+strings.Join(parts, "; "), 512)
}

// boundedText blanks control and format characters and cuts at limit runes.
func boundedText(message string, limit int) string {
	var result strings.Builder
	count := 0
	for _, char := range message {
		if count == limit-1 {
			result.WriteRune('…')
			break
		}
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || char == ' ' || char == ' ' {
			char = ' '
		}
		result.WriteRune(char)
		count++
	}
	return result.String()
}

func ownedToolResult(source *p.CallToolResult) (*sdk.CallToolResult, error) {
	result, err := sdkbridge.ToSDK[sdk.CallToolResult](source)
	if err == nil && source != nil {
		if raw, ok := source.StructuredContent.Get(); ok {
			result.StructuredContent = json.RawMessage(append([]byte(nil), raw...))
		}
	}
	return result, err
}

// inputProjection avoids validating unchanged canonical arguments twice. A
// middleware transformation must pass the same check again before the handler.
type inputProjection struct {
	name string
	raw  []byte
}
type inputProjectionKey struct{}

func normalizedToolInput(ctx context.Context, name string, raw []byte, schema *declaredSchema) ([]byte, error) {
	if original, ok := ctx.Value(inputProjectionKey{}).(inputProjection); ok && original.name == name && string(raw) == string(original.raw) {
		return raw, nil
	}
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	normalized, err := schema.normalize(raw, false)
	if err != nil {
		return nil, fmt.Errorf("arguments: %w", err)
	}
	return normalized, nil
}
