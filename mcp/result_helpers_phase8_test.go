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

// FA39: ImageResult builds one image block and does not truncate or apply a frame limit.
func TestImageResultOneBlock(t *testing.T) {
	data := strings.Repeat("A", 1024)
	result, err := mcp.ImageResult("image/png", data)
	if err != nil {
		t.Fatalf("FAIL ImageResult: %v", err)
	}
	if result == nil || len(result.Content) != 1 {
		t.Fatalf("FAIL want one block, got %+v", result)
	}
	image, err := result.Content[0].AsImageContent()
	if err != nil || image.Type != "image" || image.MIMEType != "image/png" || image.Data != data {
		t.Fatalf("FAIL image block: %+v %v", image, err)
	}
	if _, err := result.Content[0].AsTextContent(); err == nil {
		t.Fatal("FAIL image result included text")
	}
	if _, err := mcp.ImageResult("", "QQ=="); err != nil && errors.Is(err, mcp.ErrResourceLimit) {
		t.Fatal("FAIL ImageResult rejected a frame limit")
	}
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "image"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.ImageResult("image/jpeg", "/9j/")
			return result, nil, err
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	live, err := client.CallTool(consumerDeadline(t), "image", nil)
	if err != nil || len(live.Content) != 1 {
		t.Fatalf("FAIL live image: %v %+v", err, live)
	}
	got, err := live.Content[0].AsImageContent()
	if err != nil || got.Data != "/9j/" || got.MIMEType != "image/jpeg" || got.Type != "image" {
		t.Fatalf("FAIL live image block: %+v %v", got, err)
	}
}

// FA39: an image result over the call's frame is a per-request error and the session survives.
func TestImageResultOversizePerRequest(t *testing.T) {
	data := strings.Repeat("A", 4*oversizeLimit)
	built, err := mcp.ImageResult("image/png", data)
	if err != nil {
		t.Fatalf("FAIL helper rejected a long image: %v", err)
	}
	image, err := built.Content[0].AsImageContent()
	if err != nil || image.Data != data || len(built.Content) != 1 {
		t.Fatalf("FAIL helper truncated or split the image: %d %v", len(image.Data), err)
	}
	body, err := codec.Marshal(built, codec.DefaultBounds())
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= oversizeLimit {
		t.Fatalf("FAIL image fixture fits the test frame: %d <= %d", len(body), oversizeLimit)
	}
	serve := func(t *testing.T) *mcp.Server {
		t.Helper()
		server := consumerServer(t, nil)
		addSmallTool(t, server)
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "image"},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				result, err := mcp.ImageResult("image/png", data)
				return result, nil, err
			}); err != nil {
			t.Fatal(err)
		}
		return server
	}
	assertCall := func(t *testing.T, client *mcp.ClientSession) {
		t.Helper()
		ctx := consumerDeadline(t)
		if result, err := client.CallTool(ctx, "image", nil); err == nil {
			t.Errorf("FAIL oversized image delivered: %d blocks", len(result.Content))
		}
		expectSurvives(t, ctx, client)
	}
	t.Run("stream", func(t *testing.T) {
		serverEnd, clientEnd := streamEnds(t, limited(), nil)
		client, serverSession := connectEnds(t, serve(t), nil, serverEnd, clientEnd)
		assertCall(t, client)
		if err := serverSession.Err(); err != nil {
			t.Errorf("FAIL server session ended: %v", err)
		}
	})
	t.Run("http", func(t *testing.T) {
		client := httpPair(t, serve(t), &mcp.HTTPServerOptions{JSONResponse: true, Limits: *limited()}, nil, nil)
		assertCall(t, client)
	})
}

// FA40: one resource_link plus a summary, with the digest only in the link meta.
func TestResourceLinkResult(t *testing.T) {
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const uri = "file:///fixture/photo.jpg"
	size, err := p.NewNumber("8")
	if err != nil {
		t.Fatal(err)
	}
	link := p.ResourceLink{
		Name: "photo", URI: uri, MIMEType: p.Present("image/jpeg"), Size: p.Present(size),
		Meta: p.Present(p.MetaObject{Additional: map[string]jsontext.Value{"sha256": jsontext.Value(`"` + digest + `"`)}}),
	}
	summary := "photo at " + uri
	result, err := mcp.ResourceLinkResult(link, summary)
	if err != nil {
		t.Fatalf("FAIL ResourceLinkResult: %v", err)
	}
	if result == nil || len(result.Content) != 2 {
		t.Fatalf("FAIL want link plus text, got %+v", result)
	}
	got, err := result.Content[0].AsResourceLink()
	if err != nil || got.Type != "resource_link" || got.URI != uri || got.Name != "photo" {
		t.Fatalf("FAIL link block: %+v %v", got, err)
	}
	mime, ok := got.MIMEType.Get()
	gotSize, sizeOK := got.Size.Get()
	if !ok || mime != "image/jpeg" || !sizeOK || string(gotSize) != "8" {
		t.Fatalf("FAIL link fields: mime %q size %q", mime, gotSize)
	}
	meta, ok := got.Meta.Get()
	if !ok || string(meta.Additional["sha256"]) != `"`+digest+`"` {
		t.Fatalf("FAIL digest missing from link meta: %+v", meta.Additional)
	}
	text, err := result.Content[1].AsTextContent()
	if err != nil || text.Type != "text" || text.Text != summary {
		t.Fatalf("FAIL summary: %+v %v", text, err)
	}
	if strings.Contains(text.Text, digest) {
		t.Fatal("FAIL digest pasted into the text")
	}
	wire := wire(t, result)
	if strings.Contains(wire, digest) && !strings.Contains(wire, `"sha256"`) {
		t.Fatal("FAIL digest is not in link meta")
	}
	if strings.Contains(wire, "/9j/") || strings.Contains(text.Text, "blob") {
		t.Fatal("FAIL result contains file bytes")
	}
}
