package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"maps"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// withRawMarker asks the guarded transport to keep this request's exact
// result bytes (FA25). The transport strips the key before the frame leaves.
func withRawMarker(meta sdk.Meta, marker string) sdk.Meta {
	if marker == "" {
		return meta
	}
	result := maps.Clone(meta)
	if result == nil {
		result = sdk.Meta{}
	}
	result[transporthandle.RawResultMeta] = marker
	return result
}

// restoreStructured replaces the SDK-decoded structuredContent, whose numbers
// went through float64, with the exact bytes the peer sent (FA25).
func restoreStructured(result *sdk.CallToolResult, exact []byte) {
	if result == nil || exact == nil {
		return
	}
	var fields map[string]legacyjson.RawMessage
	if legacyjson.Unmarshal(exact, &fields) != nil {
		return
	}
	if structured, ok := fields["structuredContent"]; ok && string(structured) != "null" {
		result.StructuredContent = structured
	}
}

// peerTools builds the owned tools/list result from the exact bytes the peer
// sent, when the transport kept them (GC01). The envelope is checked
// strictly: well-formed JSON, exact numbers and the ListToolsResult shape,
// with each tool's name, annotations and other members validated. Each tool's
// inputSchema and outputSchema are delivered exactly as sent; a tool whose
// schemas do not conform is reported once through ClientOptions.Diagnostics.
// A tool the SDK excluded for invalid x-mcp-header annotations stays excluded
// and is reported too (FA30).
func (s *ClientSession) peerTools(ctx context.Context, result *sdk.ListToolsResult, exact []byte) (*mcplib.ListToolsResult, error) {
	kept := map[string]int{}
	for _, tool := range result.Tools {
		if tool != nil {
			kept[tool.Name]++
		}
	}
	if exact == nil {
		var err error
		if exact, err = legacyjson.Marshal(result); err != nil {
			return nil, typed(ErrToolCall, "list tools", err)
		}
	}
	var fields map[string]legacyjson.RawMessage
	if err := codec.Unmarshal(exact, &fields, validation.MessageBounds()); err != nil {
		return nil, typed(ErrToolCall, "list tools", err)
	}
	var tools []legacyjson.RawMessage
	if err := codec.Unmarshal(fields["tools"], &tools, validation.MessageBounds()); err != nil {
		return nil, typed(ErrToolCall, "list tools", err)
	}
	stubs := make([]map[string]legacyjson.RawMessage, 0, len(tools))
	delivered := make([]mcplib.Tool, 0, len(tools))
	for _, body := range tools {
		var members map[string]legacyjson.RawMessage
		if err := codec.Unmarshal(body, &members, validation.MessageBounds()); err != nil {
			return nil, typed(ErrToolCall, "list tools", err)
		}
		var name string
		if err := codec.Unmarshal(members["name"], &name, validation.MessageBounds()); err != nil {
			return nil, typed(ErrToolCall, "list tools: tool without a name", err)
		}
		if kept[name] == 0 {
			diagnose(ctx, s.opts.Diagnostics, Diagnostic{Event: DiagnosticToolExcluded, Tool: name, Detail: "tool excluded: invalid x-mcp-header annotations"})
			continue
		}
		kept[name]--
		// The envelope check sees every member except the schemas, which are
		// the caller's to normalize.
		stub := maps.Clone(members)
		stub["inputSchema"] = legacyjson.RawMessage(`{"type":"object"}`)
		delete(stub, "outputSchema")
		stubs = append(stubs, stub)
		var tool mcplib.Tool
		if err := codec.Unmarshal(body, &tool, validation.MessageBounds()); err != nil {
			return nil, typed(ErrToolCall, "list tools", err)
		}
		if err := conformingTool(fields, body); err != nil {
			diagnose(ctx, s.opts.Diagnostics, Diagnostic{Event: DiagnosticForeignSchema, Tool: name, Detail: "tool schema does not conform: " + err.Error(), Cause: err})
		}
		delivered = append(delivered, tool)
	}
	stubbed, err := codec.Marshal(stubs, validation.MessageBounds())
	if err != nil {
		return nil, typed(ErrToolCall, "list tools", err)
	}
	fields["tools"] = stubbed
	envelope, err := convertClientResult[mcplib.ListToolsResult]("list tools", &fields)
	if err != nil {
		return nil, err
	}
	envelope.Tools = delivered
	return envelope, nil
}

// conformingTool validates one tool, schemas included, against the protocol
// schema by placing it alone in the received envelope.
func conformingTool(fields map[string]legacyjson.RawMessage, tool legacyjson.RawMessage) error {
	single := maps.Clone(fields)
	single["tools"] = legacyjson.RawMessage(append(append([]byte("["), tool...), ']'))
	_, err := convertClientResult[mcplib.ListToolsResult]("tool", &single)
	var classified *TypedError
	if errors.As(err, &classified) && classified.Cause != nil {
		return classified.Cause
	}
	return err
}
