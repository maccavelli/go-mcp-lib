package mcp_test

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// Rows V02 to V18 and V56 of
// 0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md.
// Failure lines start with FAIL and name the case. A panic the row treats as
// a failure is recovered so the rest of the test still runs.

func markerName() string { return strings.Join([]string{"h", "f", "s", "c"}, "") }

func partURI() string { return "mcp://magictools/" + markerName() + "/part-1" }

func grantKey() string { return "io.github.maccavelli/" + markerName() + "Grant" }

func nestedMetaKey() string { return "io.github.maccavelli/" + markerName() }

func manifestMIME() string {
	return "application/vnd.maccavelli." + markerName() + ".manifest+json"
}

func failCase(t *testing.T, name, format string, args ...any) {
	t.Helper()
	t.Errorf("FAIL "+name+": "+format, args...)
}

func protocolRejection(t *testing.T, name string, result *p.CallToolResult, err error, named string) {
	t.Helper()
	if result != nil || err == nil || !errors.Is(err, mcp.ErrProtocol) || errors.Is(err, mcp.ErrResourceLimit) {
		failCase(t, name, "want nil and ErrProtocol, not ErrResourceLimit; result=%v err=%v", result, err)
		return
	}
	if named != "" && !strings.Contains(err.Error(), named) {
		failCase(t, name, "ErrProtocol message %q does not name %s", err.Error(), named)
	}
}

func linkFixture(uri string) p.ResourceLink {
	return p.ResourceLink{Name: "photo", URI: uri}
}

func textOfEncodedSize(t *testing.T, size int) string {
	t.Helper()
	bounds := codec.DefaultBounds()
	bounds.MaxFrameBytes = 64 << 20
	const sample = "a"
	body, err := codec.Marshal(p.TextContent{Type: "text", Text: sample}, bounds)
	if err != nil {
		t.Fatalf("FAIL encoded-size: probe: %v", err)
	}
	overhead := len(body) - len(sample)
	if overhead < 1 || overhead >= size {
		t.Fatalf("FAIL encoded-size: overhead %d for target %d", overhead, size)
	}
	return strings.Repeat("a", size-overhead)
}

func TestImageResultShape(t *testing.T) {
	data := strings.Repeat("A", 1024)
	result, err := mcp.ImageResult("image/png", data)
	if err != nil {
		failCase(t, "shape", "ImageResult: %v", err)
		return
	}
	if result == nil || result.ResultType != "complete" || len(result.Content) != 1 {
		failCase(t, "shape", "want resultType complete and one block, got %+v", result)
		return
	}
	if isError(result) {
		failCase(t, "shape", "isError is set")
	}
	if _, ok := result.StructuredContent.Get(); ok {
		failCase(t, "shape", "structuredContent is set")
	}
	if _, ok := result.Meta.Get(); ok {
		failCase(t, "shape", "result _meta is set")
	}
	image, err := result.Content[0].AsImageContent()
	if err != nil || image.Type != "image" || image.MIMEType != "image/png" || image.Data != data {
		failCase(t, "shape", "image block %+v %v", image, err)
	}
	if _, ok := image.Annotations.Get(); ok {
		failCase(t, "shape", "block annotations are set")
	}
	if _, ok := image.Meta.Get(); ok {
		failCase(t, "shape", "block _meta is set")
	}
	encoded := wire(t, result)
	if strings.Contains(encoded, "annotations") || strings.Contains(encoded, "_meta") || strings.Contains(encoded, "isError") {
		failCase(t, "shape", "wire carries annotations, _meta or isError: %s", encoded)
	}
}

func TestImageResultRejectsNonCanonicalBase64(t *testing.T) {
	cases := map[string]string{
		"missing-padding": "QQ",
		"line-wrapped":    "QQ==\nQQ==",
		"data-url":        "data:image/png;base64,QQ==",
		"url-safe":        "-_==",
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := mcp.ImageResult("image/png", data)
			protocolRejection(t, name, result, err, "")
		})
	}
}

func TestImageResultEmptyData(t *testing.T) {
	result, err := mcp.ImageResult("image/png", "")
	protocolRejection(t, "empty-data", result, err, "data")
}

func TestImageResultMIMEType(t *testing.T) {
	const data = "QQ=="
	rejected := []string{"", "image/", "image/\xff", "png", "text/plain"}
	for _, mime := range rejected {
		name := mime
		if mime == "image/\xff" {
			name = "invalid-utf8"
		}
		if mime == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			result, err := mcp.ImageResult(mime, data)
			protocolRejection(t, name, result, err, "mimeType")
		})
	}
	accepted := []string{"image/png", "image/svg+xml", "image/*", "Image/PNG", " image/png", "image/png; q=1"}
	for _, mime := range accepted {
		t.Run(mime, func(t *testing.T) {
			result, err := mcp.ImageResult(mime, data)
			if err != nil || result == nil || len(result.Content) != 1 {
				failCase(t, mime, "accepted spelling rejected: %v", err)
				return
			}
			image, err := result.Content[0].AsImageContent()
			if err != nil || image.MIMEType != mime || image.Data != data {
				failCase(t, mime, "spelling not kept: got %q want %q (%v)", image.MIMEType, mime, err)
			}
		})
	}
}

func richLink() p.ResourceLink {
	size, err := p.NewNumber("8")
	if err != nil {
		panic(err)
	}
	return p.ResourceLink{
		Name:        "photo",
		URI:         partURI(),
		Title:       p.Present("Photo"),
		Description: p.Present("a fixture"),
		MIMEType:    p.Present("image/jpeg"),
		Size:        p.Present(size),
		Icons:       p.Present([]p.Icon{{Source: "https://example.test/icon.png"}}),
		Annotations: p.Present(p.Annotations{Audience: []p.Role{"user"}, LastModified: "2026-12-15T10:00:00Z", Priority: 1}),
		Meta: p.Present(p.MetaObject{Additional: map[string]jsontext.Value{
			nestedMetaKey(): jsontext.Value(`{"id":"abc"}`),
		}}),
		Additional: map[string]jsontext.Value{"x-extra": jsontext.Value(`"kept"`)},
	}
}

func assertLinkFields(t *testing.T, name string, got p.ResourceLink, want p.ResourceLink, additional bool) {
	t.Helper()
	if got.Type != "resource_link" || got.URI != want.URI || got.Name != want.Name {
		failCase(t, name, "type/uri/name: %+v", got)
	}
	title, titleOK := got.Title.Get()
	wantTitle, _ := want.Title.Get()
	description, descriptionOK := got.Description.Get()
	wantDescription, _ := want.Description.Get()
	mime, mimeOK := got.MIMEType.Get()
	wantMIME, _ := want.MIMEType.Get()
	gotSize, sizeOK := got.Size.Get()
	wantSize, _ := want.Size.Get()
	if !titleOK || title != wantTitle || !descriptionOK || description != wantDescription || !mimeOK || mime != wantMIME || !sizeOK || string(gotSize) != string(wantSize) {
		failCase(t, name, "fields title=%q desc=%q mime=%q size=%q", title, description, mime, gotSize)
	}
	icons, iconsOK := got.Icons.Get()
	if !iconsOK || len(icons) != 1 || icons[0].Source != "https://example.test/icon.png" {
		failCase(t, name, "icons: %+v", icons)
	}
	notes, notesOK := got.Annotations.Get()
	if !notesOK || len(notes.Audience) != 1 || string(notes.Audience[0]) != "user" || notes.LastModified != "2026-12-15T10:00:00Z" || notes.Priority != 1 {
		failCase(t, name, "annotations: %+v", notes)
	}
	meta, metaOK := got.Meta.Get()
	if !metaOK || string(meta.Additional[nestedMetaKey()]) != `{"id":"abc"}` {
		failCase(t, name, "meta: %+v", meta.Additional)
	}
	if additional && string(got.Additional["x-extra"]) != `"kept"` {
		failCase(t, name, "additional: %+v", got.Additional)
	}
}

func TestResourceLinkResultKeepsEveryField(t *testing.T) {
	want := richLink()
	result, err := mcp.ResourceLinkResult(want, "summary")
	if err != nil || result == nil || len(result.Content) != 2 {
		failCase(t, "every-field", "build: %v %+v", err, result)
		return
	}
	got, err := result.Content[0].AsResourceLink()
	if err != nil {
		failCase(t, "every-field", "decode: %v", err)
		return
	}
	assertLinkFields(t, "every-field", got, want, true)

	t.Run("invalid-utf8-name", func(t *testing.T) {
		link := linkFixture(partURI())
		link.Name = "bad\xffname"
		result, err := mcp.ResourceLinkResult(link, "summary")
		protocolRejection(t, "invalid-utf8-name", result, err, "")
	})
	t.Run("empty-name", func(t *testing.T) {
		link := linkFixture(partURI())
		link.Name = ""
		result, err := mcp.ResourceLinkResult(link, "summary")
		if err != nil || result == nil {
			failCase(t, "empty-name", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		if err != nil || got.Name != "" || got.URI != link.URI {
			failCase(t, "empty-name", "got %+v %v", got, err)
		}
	})
	t.Run("additional", func(t *testing.T) {
		link := linkFixture(partURI())
		link.Additional = map[string]jsontext.Value{"x-extra": jsontext.Value(`"kept"`)}
		result, err := mcp.ResourceLinkResult(link, "summary")
		if err != nil || result == nil {
			failCase(t, "additional", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		if err != nil || string(got.Additional["x-extra"]) != `"kept"` {
			failCase(t, "additional", "got %+v %v", got.Additional, err)
		}
	})

	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "link"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.ResourceLinkResult(want, "summary")
			return result, nil, err
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	live, err := client.CallTool(consumerDeadline(t), "link", nil)
	if err != nil || live == nil || len(live.Content) != 2 {
		failCase(t, "every-field-live", "call: %v %+v", err, live)
		return
	}
	got, err = live.Content[0].AsResourceLink()
	if err != nil {
		failCase(t, "every-field-live", "decode: %v", err)
		return
	}
	assertLinkFields(t, "every-field-live", got, want, false)
	if string(got.Additional["x-extra"]) != `"kept"` {
		t.Logf("every-field-live: additional not on the received link: %+v", got.Additional)
	}
}

func TestResourceLinkResultSetsType(t *testing.T) {
	for _, set := range []string{"", "blob"} {
		name := "empty"
		if set != "" {
			name = "other"
		}
		t.Run(name, func(t *testing.T) {
			link := linkFixture(partURI())
			link.Type = set
			result, err := mcp.ResourceLinkResult(link, "summary")
			if err != nil || result == nil {
				failCase(t, name, "rejected: %v", err)
				return
			}
			got, err := result.Content[0].AsResourceLink()
			if err != nil || got.Type != "resource_link" {
				failCase(t, name, "type %q %v", got.Type, err)
			}
		})
	}
}

func TestResourceLinkResultRejectsBadURI(t *testing.T) {
	rejected := map[string]string{
		"empty":    "",
		"relative": "photo.jpg",
		"space":    "http://example.test/a b",
		"invalid":  "http://example.test/\x7f",
	}
	for name, uri := range rejected {
		t.Run(name, func(t *testing.T) {
			result, err := mcp.ResourceLinkResult(linkFixture(uri), "summary")
			protocolRejection(t, name, result, err, "")
		})
	}
	t.Run("mcp-scheme", func(t *testing.T) {
		uri := partURI()
		result, err := mcp.ResourceLinkResult(linkFixture(uri), "summary")
		if err != nil || result == nil {
			failCase(t, "mcp-scheme", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		if err != nil || got.URI != uri {
			failCase(t, "mcp-scheme", "uri %q %v", got.URI, err)
		}
	})
}

func TestResourceLinkResultMIMEType(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "summary")
		if err != nil || result == nil {
			failCase(t, "absent", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		if err != nil {
			failCase(t, "absent", "decode: %v", err)
			return
		}
		if _, ok := got.MIMEType.Get(); ok {
			failCase(t, "absent", "mimeType present: %v", got.MIMEType)
		}
		if strings.Contains(wire(t, result.Content[0]), "mimeType") {
			failCase(t, "absent", "mimeType on the wire")
		}
	})
	rejected := map[string]string{
		"empty":       "",
		"unparseable": "image/",
		"bare":        "png",
	}
	for name, mime := range rejected {
		t.Run(name, func(t *testing.T) {
			link := linkFixture(partURI())
			link.MIMEType = p.Present(mime)
			result, err := mcp.ResourceLinkResult(link, "summary")
			protocolRejection(t, name, result, err, "mimeType")
		})
	}
	accepted := []string{
		manifestMIME(),
		"application/octet-stream",
		"Text/Plain",
	}
	for _, mime := range accepted {
		t.Run(mime, func(t *testing.T) {
			link := linkFixture(partURI())
			link.MIMEType = p.Present(mime)
			result, err := mcp.ResourceLinkResult(link, "summary")
			if err != nil || result == nil {
				failCase(t, mime, "rejected: %v", err)
				return
			}
			got, err := result.Content[0].AsResourceLink()
			value, ok := got.MIMEType.Get()
			if err != nil || !ok || value != mime {
				failCase(t, mime, "spelling %q %v", value, err)
			}
		})
	}
}

func TestResourceLinkResultSize(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "summary")
		if err != nil || result == nil {
			failCase(t, "absent", "rejected: %v", err)
			return
		}
		if strings.Contains(wire(t, result.Content[0]), `"size"`) {
			failCase(t, "absent", "size on the wire")
		}
	})
	t.Run("integer", func(t *testing.T) {
		size, err := p.NewNumber("8")
		if err != nil {
			t.Fatal(err)
		}
		link := linkFixture(partURI())
		link.Size = p.Present(size)
		result, err := mcp.ResourceLinkResult(link, "summary")
		if err != nil || result == nil {
			failCase(t, "integer", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		value, ok := got.Size.Get()
		if err != nil || !ok || string(value) != "8" {
			failCase(t, "integer", "spelling %q %v", value, err)
		}
	})
	t.Run("non-integer", func(t *testing.T) {
		size, err := p.NewNumber("8.5")
		if err != nil {
			failCase(t, "non-integer", "NewNumber: %v", err)
			return
		}
		link := linkFixture(partURI())
		link.Size = p.Present(size)
		result, err := mcp.ResourceLinkResult(link, "summary")
		protocolRejection(t, "non-integer", result, err, "")
	})
	t.Run("negative", func(t *testing.T) {
		size, err := p.NewNumber("-1")
		if err != nil {
			t.Fatal(err)
		}
		link := linkFixture(partURI())
		link.Size = p.Present(size)
		result, err := mcp.ResourceLinkResult(link, "summary")
		if err != nil || result == nil {
			failCase(t, "negative", "rejected: %v", err)
			return
		}
		got, err := result.Content[0].AsResourceLink()
		value, ok := got.Size.Get()
		if err != nil || !ok || string(value) != "-1" {
			failCase(t, "negative", "spelling %q %v", value, err)
		}
	})
}

func TestResourceLinkResultSummary(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "")
		if err != nil || result == nil || len(result.Content) != 2 {
			failCase(t, "empty", "want two blocks: %v %+v", err, result)
			return
		}
		text, err := result.Content[1].AsTextContent()
		if err != nil || text.Text != "" {
			failCase(t, "empty", "text %q %v", text.Text, err)
		}
	})
	t.Run("invalid-utf8", func(t *testing.T) {
		result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "bad\xff")
		if err != nil || result == nil {
			failCase(t, "invalid-utf8", "failed: %v", err)
			return
		}
		text, err := result.Content[1].AsTextContent()
		if err != nil || text.Text != "bad\uFFFD" {
			failCase(t, "invalid-utf8", "text %q %v", text.Text, err)
		}
	})
	t.Run("digest", func(t *testing.T) {
		const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "digest "+digest)
		if err != nil || result == nil {
			failCase(t, "digest", "failed: %v", err)
			return
		}
		text, err := result.Content[1].AsTextContent()
		if err != nil || text.Text != "digest "+digest {
			failCase(t, "digest", "summary rewritten: %q %v", text.Text, err)
		}
	})
}

func TestResultHelpersCallerMetaSurvives(t *testing.T) {
	signal := p.ResultMetaObject{Additional: map[string]jsontext.Value{"signal": jsontext.Value(`"go"`)}}
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "image"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.ImageResult("image/png", "QQ==")
			if err != nil {
				return nil, nil, err
			}
			result.Meta = p.Present(signal)
			return result, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "link"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.ResourceLinkResult(linkFixture(partURI()), "summary")
			if err != nil {
				return nil, nil, err
			}
			result.Meta = p.Present(signal)
			return result, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	for _, name := range []string{"image", "link"} {
		t.Run(name, func(t *testing.T) {
			live, err := client.CallTool(ctx, name, nil)
			if err != nil || live == nil {
				failCase(t, name, "call: %v", err)
				return
			}
			meta, ok := live.Meta.Get()
			if !ok || string(meta.Additional["signal"]) != `"go"` {
				failCase(t, name, "caller meta: %+v", meta.Additional)
			}
		})
	}
}

func TestResourceLinkResultSummaryOverBound(t *testing.T) {
	summary := textOfEncodedSize(t, 64<<20+1)
	var result *p.CallToolResult
	var err error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				failCase(t, "summary-over-bound", "recovered panic: %v", recovered)
			}
		}()
		result, err = mcp.ResourceLinkResult(linkFixture(partURI()), summary)
	}()
	if result != nil || !errors.Is(err, mcp.ErrProtocol) {
		failCase(t, "summary-over-bound", "want nil and ErrProtocol, result=%v err=%v", result, err)
	}
	built, err := mcp.ResourceLinkResult(linkFixture(partURI()), strings.Repeat("a", 1<<20))
	if err != nil || built == nil || len(built.Content) != 2 {
		failCase(t, "summary-1mib", "1 MiB summary not built: %v", err)
	}
}

func TestTextResultOverBoundPanics(t *testing.T) {
	text := textOfEncodedSize(t, 64<<20+1)
	t.Run("direct", func(t *testing.T) {
		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			_ = mcp.TextResult(text)
		}()
		if !panicked {
			failCase(t, "direct", "TextResult did not panic")
		}
		panicked = false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			_ = mcp.ErrorResult(text)
		}()
		if !panicked {
			failCase(t, "direct", "ErrorResult did not panic")
		}
	})
	t.Run("handler", func(t *testing.T) {
		seen := &diagnostics{}
		server := consumerServer(t, &mcp.ServerOptions{Diagnostics: seen.record})
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "huge"},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				return mcp.TextResult(text), nil, nil
			}); err != nil {
			t.Fatal(err)
		}
		noopTool(t, server, "after")
		client, _ := consumerPair(t, server, nil)
		ctx := consumerDeadline(t)
		result, err := client.CallTool(ctx, "huge", nil)
		if err != nil || result == nil || !isError(result) || resultText(t, result) != "tool handler panicked; the failure was recorded by the server" {
			failCase(t, "handler", "client result: %v %q", err, resultText(t, result))
		}
		events := seen.snapshot()
		if len(events) != 1 || events[0].Event != mcp.DiagnosticToolPanic {
			failCase(t, "handler", "diagnostic: %+v", events)
		}
		if again, err := client.CallTool(ctx, "after", nil); err != nil || resultText(t, again) != "after" {
			failCase(t, "handler", "next call: %v %v", again, err)
		}
	})
}
