package mcp

import (
	"encoding/json/jsontext"
	"mime"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// TextResult returns a complete tool result holding one text block. Invalid
// UTF-8 becomes U+FFFD. It returns no error, so a text whose block encodes
// beyond the in-process codec bound (64 MiB) panics when called directly.
// Inside a tool handler the panic is recovered: the client receives an isError
// result, the server's Diagnostics receives a tool-panic event, and the
// session survives. A text over the call's FrameBytes but under that bound is
// built, and sending it fails that request only.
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
// Invalid UTF-8 becomes U+FFFD. Like TextResult it returns no error: a message
// whose block encodes beyond the in-process codec bound (64 MiB) panics when
// called directly, and a tool handler's panic is recovered as TextResult
// describes.
func ErrorResult(message string) *p.CallToolResult {
	return &p.CallToolResult{ResultType: "complete", IsError: p.Present(true), Content: []p.ContentBlock{textBlock(message)}}
}

// ImageResult returns a complete tool result holding one image block.
// mimeType is the image media type and data is the base64 payload, which must
// be canonical standard base64. Empty data is rejected, and so is a mimeType
// that does not parse with mime.ParseMediaType or whose media type does not
// begin "image/"; the caller's spelling of an accepted mimeType is kept. Each
// rejection returns a nil result and an ErrProtocol error. The helper builds
// that block only: it does not read FrameBytes and it does not truncate data,
// so a block over 4 MiB is built, and a block over the 64 MiB in-process codec
// bound fails construction with ErrProtocol. A result that does not fit the
// call's frame is rejected per request when it is sent, and the session
// survives.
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
// used as the text block and is not given that digest or any file bytes; invalid
// UTF-8 in it becomes U+FFFD, and an empty summary still yields two blocks. A
// link whose URI is not absolute, whose mimeType does not parse as type/subtype
// or whose size is not an integer is rejected with ErrProtocol, as is a summary
// whose block encodes beyond the in-process codec bound (64 MiB); a rejection
// returns a nil result and never panics. The helper leaves the result's _meta
// absent.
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
// U+FFFD. Construction fails only for a block that encodes beyond the
// in-process codec bound (64 MiB), which panics here.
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
