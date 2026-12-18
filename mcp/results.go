package mcp

import (
	"encoding/json/jsontext"
	"mime"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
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
	body, err := codec.Marshal(value, validation.MessageBounds())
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

// ImageResult returns a complete tool result holding one image block.
// mimeType is the image media type and data is the base64 payload. The helper
// builds that block only: it does not read FrameBytes and it does not truncate
// data. An error here is construction of the block failing, not a frame-limit
// rejection. A result that does not fit the call's frame is rejected per request
// when it is sent.
func ImageResult(mimeType, data string) (*p.CallToolResult, error) {
	if data == "" {
		return nil, typed(ErrProtocol, "empty image data", nil)
	}
	media, _, err := mime.ParseMediaType(mimeType)
	if err != nil || !strings.HasPrefix(media, "image/") {
		return nil, typed(ErrProtocol, "image mimeType rejected", nil)
	}
	block, err := p.ContentBlockFromImageContent(p.ImageContent{Type: "image", MIMEType: mimeType, Data: data})
	if err != nil {
		return nil, typed(ErrProtocol, "image content rejected", err)
	}
	return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{block}}, nil
}

// ResourceLinkResult returns a complete tool result holding one resource_link
// block and a short text summary. URI, name, media type, size and _meta stay
// the caller's, including a digest kept in the link's _meta. The summary is
// used as the text block and is not given that digest or any file bytes.
func ResourceLinkResult(link p.ResourceLink, summary string) (*p.CallToolResult, error) {
	if mimeType, ok := link.MIMEType.Get(); ok {
		media, _, err := mime.ParseMediaType(mimeType)
		if err != nil || !strings.Contains(media, "/") {
			return nil, typed(ErrProtocol, "resource link mimeType rejected", nil)
		}
	}
	link.Type = "resource_link"
	block, err := p.ContentBlockFromResourceLink(link)
	if err != nil {
		return nil, typed(ErrProtocol, "resource link rejected", err)
	}
	summaryBlock, err := textBlockResult(summary)
	if err != nil {
		return nil, typed(ErrProtocol, "resource link rejected", err)
	}
	return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{block, summaryBlock}}, nil
}

// textBlock builds a text content block. Invalid UTF-8 is replaced with
// U+FFFD, so construction cannot fail for any string.
func textBlock(text string) p.ContentBlock {
	block, err := textBlockResult(text)
	if err != nil {
		panic(err) // TextResult and ErrorResult keep this panic; a handler recovers it
	}
	return block
}

func textBlockResult(text string) (p.ContentBlock, error) {
	return p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: strings.ToValidUTF8(text, "�")})
}
