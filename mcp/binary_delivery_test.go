package mcp_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"go/build"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// phase8Blob is a JPEG-prefixed payload whose base64 form exceeds the
// oversize test's frame and whose halves do not.
func phase8Blob(t *testing.T) []byte {
	t.Helper()
	raw := bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0x00}, 5<<10)
	for i := 3; i < len(raw); i++ {
		raw[i] = byte(i)
	}
	raw[0], raw[1], raw[2] = 0xFF, 0xD8, 0xFF
	if len(raw) != 20<<10 || bytes.Equal(raw[:len(raw)/2], raw[len(raw)/2:]) {
		t.Fatalf("FAIL jpeg fixture: %d bytes", len(raw))
	}
	return raw
}

func blobResult(t *testing.T, uri string, raw []byte) *p.ReadResourceResult {
	t.Helper()
	item, err := p.ReadResourceResultFieldsContentsItemFromBlobResourceContents(p.BlobResourceContents{
		URI: uri, Blob: base64.StdEncoding.EncodeToString(raw), MIMEType: p.Present("image/jpeg"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &p.ReadResourceResult{
		Contents: []p.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete",
	}
}

func addBlobResource(t *testing.T, server *mcp.Server, name, uri string, raw []byte) {
	t.Helper()
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: name, URI: uri, MIMEType: "image/jpeg"},
		func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return blobResult(t, uri, raw), nil
		}); err != nil {
		t.Fatal(err)
	}
}

func addSmallTool(t *testing.T, server *mcp.Server) {
	t.Helper()
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "small"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.TextResult("ok"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
}

func decodedBlob(t *testing.T, read *p.ReadResourceResult, uri string, raw []byte) {
	t.Helper()
	if read == nil || len(read.Contents) != 1 {
		t.Fatalf("FAIL blob read contents: %+v", read)
	}
	if _, err := read.Contents[0].AsTextResourceContents(); err == nil {
		t.Fatal("FAIL jpeg returned as text")
	}
	blob, err := read.Contents[0].AsBlobResourceContents()
	if err != nil {
		t.Fatalf("FAIL blob contents: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(blob.Blob)
	if err != nil || !bytes.Equal(decoded, raw) {
		t.Fatalf("FAIL blob bytes: %v len %d", err, len(decoded))
	}
	mime, ok := blob.MIMEType.Get()
	if blob.URI != uri || !ok || mime != "image/jpeg" {
		t.Fatalf("FAIL blob identity: uri %q mime %q ok %v", blob.URI, mime, ok)
	}
}

// FA41: AddResource returns the JPEG blob, not text.
func TestBlobResourceRoundTrip(t *testing.T) {
	const uri = "file:///fixture/still.jpg"
	raw := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	server := consumerServer(t, nil)
	addBlobResource(t, server, "still", uri, raw)
	client, _ := consumerPair(t, server, nil)
	read, err := client.ReadResource(consumerDeadline(t), uri)
	if err != nil {
		t.Fatalf("FAIL read blob: %v", err)
	}
	decodedBlob(t, read, uri, raw)
}

// FA41: AddResourceTemplate returns the JPEG blob, not text.
func TestBlobResourceTemplateRoundTrip(t *testing.T) {
	const uri = "file:///fixture/photo.jpg"
	raw := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	server := consumerServer(t, nil)
	if err := mcp.AddResourceTemplate(server, &mcp.ResourceTemplateRegistration{
		Name: "photo", URITemplate: "file:///fixture/{name}", MIMEType: "image/jpeg",
	}, func(_ context.Context, request *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
		if request.Params.URI != uri {
			t.Errorf("FAIL template URI: %s", request.Params.URI)
		}
		return blobResult(t, request.Params.URI, raw), nil
	}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	read, err := client.ReadResource(consumerDeadline(t), uri)
	if err != nil {
		t.Fatalf("FAIL template blob read: %v", err)
	}
	decodedBlob(t, read, uri, raw)
}

// FA42: one blob read over the test frame fails that request and the session survives.
func TestBlobReadOversizePerRequest(t *testing.T) {
	raw := phase8Blob(t)
	const uri = "file:///fixture/large.jpg"
	const smallURI = "file:///fixture/small.jpg"
	body, err := codec.Marshal(blobResult(t, uri, raw), codec.DefaultBounds())
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= oversizeLimit {
		t.Fatalf("FAIL fixture fits the test frame: %d <= %d", len(body), oversizeLimit)
	}
	serve := func(t *testing.T) *mcp.Server {
		t.Helper()
		server := consumerServer(t, nil)
		addSmallTool(t, server)
		addBlobResource(t, server, "large", uri, raw)
		addBlobResource(t, server, "small", smallURI, []byte{0xFF, 0xD8, 0xFF})
		return server
	}
	assertRead := func(t *testing.T, client *mcp.ClientSession) {
		t.Helper()
		ctx := consumerDeadline(t)
		if _, err := client.ReadResource(ctx, uri); err == nil {
			t.Fatal("FAIL oversized blob read delivered")
		}
		expectSurvives(t, ctx, client)
		read, err := client.ReadResource(ctx, smallURI)
		if err != nil {
			t.Fatalf("FAIL session after oversized blob read: %v", err)
		}
		decodedBlob(t, read, smallURI, []byte{0xFF, 0xD8, 0xFF})
	}
	t.Run("stream", func(t *testing.T) {
		serverEnd, clientEnd := streamEnds(t, limited(), nil)
		client, serverSession := connectEnds(t, serve(t), nil, serverEnd, clientEnd)
		assertRead(t, client)
		if err := serverSession.Err(); err != nil {
			t.Errorf("FAIL server session ended: %v", err)
		}
	})
	t.Run("http", func(t *testing.T) {
		client := httpPair(t, serve(t), &mcp.HTTPServerOptions{JSONResponse: true, Limits: *limited()}, nil, nil)
		assertRead(t, client)
	})
}

// FA42: the test registers the same bytes as two part resources. No split helper.
func TestBlobPartReadsConcatenate(t *testing.T) {
	raw := phase8Blob(t)
	mid := len(raw) / 2
	parts := []struct {
		name, uri string
		raw       []byte
	}{
		{"part-1", "file:///fixture/part/1", raw[:mid]},
		{"part-2", "file:///fixture/part/2", raw[mid:]},
	}
	server := consumerServer(t, nil)
	for _, part := range parts {
		addBlobResource(t, server, part.name, part.uri, part.raw)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	var got []byte
	for _, part := range parts {
		read, err := client.ReadResource(ctx, part.uri)
		if err != nil {
			t.Fatalf("FAIL part %s: %v", part.uri, err)
		}
		decodedBlob(t, read, part.uri, part.raw)
		chunk, err := base64.StdEncoding.DecodeString(mustBlob(t, read))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, chunk...)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("FAIL parts concatenated to %d bytes, want %d", len(got), len(raw))
	}
}

func mustBlob(t *testing.T, read *p.ReadResourceResult) string {
	t.Helper()
	blob, err := read.Contents[0].AsBlobResourceContents()
	if err != nil {
		t.Fatal(err)
	}
	return blob.Blob
}

// FA43: the server API has no logging sender.
func TestNoLoggingSender(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[*mcp.ServerSession](), reflect.TypeFor[*mcp.Server](),
		reflect.TypeFor[*mcp.ClientSession](), reflect.TypeFor[*mcp.Client](),
	} {
		if _, ok := typ.MethodByName("Log"); ok {
			t.Errorf("FAIL %s exposes Log", typ)
		}
	}
	hits := sourceHits(t, "mcp", func(name, text string) bool {
		return !strings.HasSuffix(name, "_test.go") && strings.Contains(text, ".Log(")
	})
	if len(hits) != 0 {
		t.Errorf("FAIL logging sender call: %v", hits)
	}
	messages := sourceHits(t, "mcp", func(name, text string) bool {
		return !strings.HasSuffix(name, "_test.go") && strings.Contains(text, "notifications/message")
	})
	if len(messages) != 1 || !strings.HasSuffix(messages[0], "middleware_bridge.go") {
		t.Errorf("FAIL notifications/message sender inventory: %v", messages)
	}
}

// FA44: ClientOptions has no legacy log option and no HFSC reassembly handler.
func TestNoLegacyLogOption(t *testing.T) {
	if _, ok := reflect.TypeFor[mcp.ClientOptions]().FieldByName("LegacyLog"); ok {
		t.Fatal("FAIL ClientOptions.LegacyLog")
	}
	for _, name := range []string{"Reassemble", "HFSC", "FinalizeFrame"} {
		if _, ok := reflect.TypeFor[mcp.ClientOptions]().FieldByName(name); ok {
			t.Errorf("FAIL ClientOptions.%s", name)
		}
		if _, ok := reflect.TypeFor[*mcp.ClientSession]().MethodByName(name); ok {
			t.Errorf("FAIL ClientSession.%s", name)
		}
	}
}

// FA14: the public API has no log-notification handler.
func TestNoLogHandlerAPI(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[*mcp.ServerSession](), reflect.TypeFor[*mcp.ClientSession](), reflect.TypeFor[*mcp.Client]()} {
		for method := range typ.Methods() {
			if method.Name == "Log" || strings.Contains(method.Name, "Logging") || strings.Contains(method.Name, "LogHandler") {
				t.Errorf("FAIL %s.%s", typ, method.Name)
			}
		}
	}
	for field := range reflect.TypeFor[mcp.ClientOptions]().Fields() {
		if field.Name == "LoggingMessageHandler" || field.Name == "LogHandler" || strings.Contains(field.Name, "LogHandler") {
			t.Errorf("FAIL ClientOptions.%s", field.Name)
		}
	}
	hits := sourceHits(t, "mcp", func(name, text string) bool {
		return !strings.HasSuffix(name, "_test.go") && strings.Contains(text, "LoggingMessageHandler")
	})
	if len(hits) != 0 {
		t.Errorf("FAIL log handler in production: %v", hits)
	}
}

// FA45: the module does not import the forbidden reassembly package.
func TestNoHFSCDependency(t *testing.T) {
	needle := strings.Join([]string{"h", "f", "s", "c"}, "")
	var hits []string
	root := moduleRoot(t)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		base := entry.Name()
		if entry.IsDir() {
			if base == ".git" || base == "vendor" || base == ".cache" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if base != "go.mod" && !strings.HasSuffix(base, ".go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(body), needle) {
			hits = append(hits, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Errorf("FAIL %s dependency: %v", needle, hits)
	}
	selection, err := build.Default.ImportDir(".", build.IgnoreVendor)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(append([]string{}, selection.GoFiles...), selection.TestGoFiles...) {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "LegacyLog") && !strings.HasSuffix(name, "_test.go") {
			t.Errorf("FAIL LegacyLog in %s", name)
		}
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	return root
}

func sourceHits(t *testing.T, dir string, match func(name, text string) bool) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		// Tests run with the package directory as the working directory.
		entries, err = os.ReadDir(".")
		dir = "."
	}
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if match(entry.Name(), string(body)) {
			hits = append(hits, entry.Name())
		}
	}
	return hits
}
