package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
	bridge := func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		raw, err := normalizedToolInput(ctx, name, request.Params.Arguments, input)
		if err != nil {
			return nil, typed(ErrProtocol, "tool arguments rejected", err)
		}
		var in In
		if err := codec.Unmarshal(raw, &in, codec.DefaultBounds()); err != nil {
			return nil, typed(ErrProtocol, "typed tool arguments rejected", err)
		}
		params, err := sdkbridge.FromSDK[p.CallToolRequestParams](request.Params)
		if err != nil {
			return nil, typed(ErrProtocol, "tool request rejected", err)
		}
		owned := &ToolRequest{Params: params, session: ownedServerSession(ctx, request.Session), protocolVersion: request.ProtocolVersion(), headers: copiedRequestHeaders(request)}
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
		if owned.inputRequired != nil {
			return inputRequiredResult[sdk.CallToolResult](request, owned.inputRequired)
		}
		var response *sdk.CallToolResult
		if result == nil {
			response = &sdk.CallToolResult{}
		} else {
			response, err = ownedToolResult(result)
			if err != nil {
				return nil, typed(ErrProtocol, "tool result rejected", err)
			}
		}
		var value any = out
		if pointerZero != nil && reflect.ValueOf(out).IsNil() {
			value = pointerZero
		}
		if value != nil {
			raw, err = codec.Marshal(value, codec.DefaultBounds())
			if err != nil {
				return nil, typed(ErrToolCall, "tool output encoding failed", err)
			}
			if output != nil {
				// Apply property defaults here; the outer result guard performs the
				// single final schema check after every user transformation.
				var decoded any
				if err = codec.Unmarshal(raw, &decoded, codec.DefaultBounds()); err == nil {
					if decoded == nil {
						if object, ok := output.document.(map[string]any); ok && object["type"] == "object" {
							decoded = map[string]any{}
						}
					}
					err = output.defaults.apply(decoded)
					if err == nil {
						raw, err = codec.Marshal(decoded, codec.DefaultBounds())
					}
				}
				if err != nil {
					return nil, typed(ErrToolCall, "tool output defaults failed", err)
				}
			}
			response.StructuredContent = json.RawMessage(raw)
			if response.Content == nil {
				response.Content = []sdk.Content{&sdk.TextContent{Text: string(raw)}}
			} else if len(raw) > 0 && raw[0] != '{' {
				response.Content = append(response.Content, &sdk.TextContent{Text: string(raw)})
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
	// All declaration failures are checked above. No panic recovery is installed:
	// unexpected SDK/programmer faults propagate with their original identity.
	s.sdk.AddTool(tool, bridge)
	s.registered[key] = registration{kind: "tool", name: name, input: input}
	if output != nil {
		s.output.store(name, output.compiled)
	}
	return nil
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
