package mcp

import (
	"encoding/json/jsontext"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// TextResult returns a complete tool result holding one text block.
func TextResult(text string) *p.CallToolResult {
	return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{textBlock(text)}}
}

// JSONResult returns a complete tool result whose structuredContent is value,
// with the same JSON serialized in a text block for clients that read only
// content (the specification's SHOULD). value is encoded like a typed tool's
// Out (see ToolHandler); a json.Number or jsontext.Value keeps its exact
// spelling. A value that does not encode is an ErrProtocol error.
func JSONResult(value any) (*p.CallToolResult, error) {
	body, err := codec.Marshal(value, codec.DefaultBounds())
	if err != nil {
		return nil, typed(ErrProtocol, "JSON result value rejected", err)
	}
	return &p.CallToolResult{
		ResultType:        "complete",
		Content:           []p.ContentBlock{textBlock(string(body))},
		StructuredContent: p.Present(jsontext.Value(body)),
	}, nil
}

// ErrorResult returns a tool execution error: isError with one text block.
// The message is shown to the model; keep secrets and internals out of it.
func ErrorResult(message string) *p.CallToolResult {
	return &p.CallToolResult{ResultType: "complete", IsError: p.Present(true), Content: []p.ContentBlock{textBlock(message)}}
}

// textBlock builds a text content block. Invalid UTF-8 is replaced with
// U+FFFD, so construction cannot fail for any string.
func textBlock(text string) p.ContentBlock {
	block, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: strings.ToValidUTF8(text, "�")})
	if err != nil {
		panic(err) // unreachable: every string is valid text content
	}
	return block
}
