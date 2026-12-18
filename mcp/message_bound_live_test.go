package mcp_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func frameOf(size int) *transport.Limits {
	return &transport.Limits{FrameBytes: &size, AllowLargeFrames: size > 16<<20}
}

func eventOf(frame, event int) *transport.Limits {
	limits := frameOf(frame)
	limits.EventBytes = &event
	limits.AllowLargeEvents = event > 8<<20
	return limits
}

func boundServer(t *testing.T, tools map[string]func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error)) *mcp.Server {
	t.Helper()
	server := consumerServer(t, nil)
	addSmallTool(t, server)
	for name, handler := range tools {
		tool := handler
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name},
			func(ctx context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
				result, err := tool(ctx, request)
				return result, nil, err
			}); err != nil {
			t.Fatal(err)
		}
	}
	return server
}

func imageTool(size int) func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
	payload := strings.Repeat("A", size)
	return func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
		return mcp.ImageResult("image/png", payload)
	}
}

func connectBounded(t *testing.T, server *mcp.Server, serverLimits, clientLimits *transport.Limits) (*mcp.ClientSession, *mcp.ServerSession) {
	t.Helper()
	serverEnd, clientEnd := streamEnds(t, serverLimits, clientLimits)
	return connectEnds(t, server, nil, serverEnd, clientEnd)
}

func TestLargeResultsFollowFrame(t *testing.T) {
	five := 5 << 20
	server := boundServer(t, map[string]func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error){
		"image": imageTool(five),
		"pair": func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			first, err := mcp.ImageResult("image/png", strings.Repeat("A", 3<<20))
			if err != nil {
				return nil, err
			}
			second, err := mcp.ImageResult("image/png", strings.Repeat("B", 3<<20))
			if err != nil {
				return nil, err
			}
			return &p.CallToolResult{ResultType: "complete", Content: append(first.Content, second.Content...)}, nil
		},
		"audio": func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			block, err := p.ContentBlockFromAudioContent(p.AudioContent{Type: "audio", MIMEType: "audio/wav", Data: strings.Repeat("A", five)})
			if err != nil {
				return nil, err
			}
			return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{block}}, nil
		},
		"wide": imageTool(20 << 20),
	})
	raw := []byte(strings.Repeat("C", five))
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "blob", URI: "file:///blob", MIMEType: "image/jpeg"},
		func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			item, err := p.ReadResourceResultFieldsContentsItemFromBlobResourceContents(p.BlobResourceContents{
				URI: "file:///blob", Blob: base64.StdEncoding.EncodeToString(raw), MIMEType: p.Present("image/jpeg"),
			})
			if err != nil {
				return nil, err
			}
			return &p.ReadResourceResult{Contents: []p.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
		}); err != nil {
		t.Fatal(err)
	}
	sixteen := frameOf(16 << 20)
	sixtyFour := frameOf(64 << 20)
	sse := eventOf(16<<20, 16<<20)
	cases := []struct {
		name                       string
		serverLimits, clientLimits *transport.Limits
		httpJSON, httpSSE          bool
		tool, want                 string
		blob                       bool
	}{
		{"stream-image-16", sixteen, sixteen, false, false, "image", strings.Repeat("A", five), false},
		{"stream-pair-16", sixteen, sixteen, false, false, "pair", "", false},
		{"stream-audio-16", sixteen, sixteen, false, false, "audio", strings.Repeat("A", five), false},
		{"stream-blob-16", sixteen, sixteen, false, false, "", "", true},
		{"stream-image-64", sixtyFour, sixtyFour, false, false, "image", strings.Repeat("A", five), false},
		{"stream-wide-64", sixtyFour, sixtyFour, false, false, "wide", strings.Repeat("A", 20<<20), false},
		{"http-json-image-16", sixteen, sixteen, true, false, "image", strings.Repeat("A", five), false},
		{"http-json-wide-64", sixtyFour, sixtyFour, true, false, "wide", strings.Repeat("A", 20<<20), false},
		{"http-sse-image-16", sse, sse, false, true, "image", strings.Repeat("A", five), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := consumerDeadline(t)
			if tc.httpJSON || tc.httpSSE {
				options := &mcp.HTTPServerOptions{JSONResponse: tc.httpJSON, Limits: *tc.serverLimits}
				client := httpPair(t, server, options, &transport.HTTPClientOptions{Limits: *tc.clientLimits}, nil)
				if tc.blob {
					read, err := client.ReadResource(ctx, "file:///blob")
					if err != nil {
						t.Fatalf("FAIL large-results %s: %v", tc.name, err)
					}
					decodedBlob(t, read, "file:///blob", []byte(strings.Repeat("C", five)))
					return
				}
				result, err := client.CallTool(ctx, tc.tool, nil)
				if err != nil || result == nil {
					t.Fatalf("FAIL large-results %s: %v", tc.name, err)
				}
				assertDelivered(t, tc.name, result, tc.want)
				return
			}
			client, _ := connectBounded(t, server, tc.serverLimits, tc.clientLimits)
			if tc.blob {
				read, err := client.ReadResource(ctx, "file:///blob")
				if err != nil {
					t.Fatalf("FAIL large-results %s: %v", tc.name, err)
				}
				decodedBlob(t, read, "file:///blob", []byte(strings.Repeat("C", five)))
				return
			}
			result, err := client.CallTool(ctx, tc.tool, nil)
			if err != nil || result == nil {
				t.Fatalf("FAIL large-results %s: %v", tc.name, err)
			}
			assertDelivered(t, tc.name, result, tc.want)
		})
	}
}

func assertDelivered(t *testing.T, name string, result *p.CallToolResult, want string) {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatalf("FAIL large-results %s: empty content", name)
	}
	if want == "" {
		if len(result.Content) != 2 {
			t.Errorf("FAIL large-results %s: %d blocks", name, len(result.Content))
		}
		return
	}
	for _, block := range result.Content {
		if image, err := block.AsImageContent(); err == nil && image.Data == want {
			return
		}
		if audio, err := block.AsAudioContent(); err == nil && audio.Data == want {
			return
		}
	}
	t.Errorf("FAIL large-results %s: payload not delivered byte for byte", name)
}

func TestOverFrameResultFailsRequest(t *testing.T) {
	server := boundServer(t, map[string]func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error){
		"over":  imageTool(5 << 20),
		"wider": imageTool(20 << 20),
	})
	sixteen := frameOf(16 << 20)
	t.Run("default-5", func(t *testing.T) {
		overFrameThenSmall(t, server, nil, nil, "over", false, false)
	})
	t.Run("frame-16-payload-20", func(t *testing.T) {
		overFrameThenSmall(t, server, sixteen, sixteen, "wider", false, false)
	})
	t.Run("sse-default-event", func(t *testing.T) {
		overFrameThenSmall(t, server, sixteen, sixteen, "over", false, true)
	})
}

func overFrameThenSmall(t *testing.T, server *mcp.Server, serverLimits, clientLimits *transport.Limits, tool string, httpJSON, httpSSE bool) {
	t.Helper()
	ctx := consumerDeadline(t)
	var client *mcp.ClientSession
	if httpJSON || httpSSE {
		options := &mcp.HTTPServerOptions{JSONResponse: httpJSON}
		if serverLimits != nil {
			options.Limits = *serverLimits
		}
		var clientOptions *transport.HTTPClientOptions
		if clientLimits != nil {
			clientOptions = &transport.HTTPClientOptions{Limits: *clientLimits}
		}
		client = httpPair(t, server, options, clientOptions, nil)
	} else {
		client, _ = connectBounded(t, server, serverLimits, clientLimits)
	}
	if _, err := client.CallTool(ctx, tool, nil); err == nil {
		t.Fatal("FAIL over-frame: result delivered")
	}
	expectSurvives(t, ctx, client)
}

func TestLargeArgumentsFollowFrame(t *testing.T) {
	var got atomic.Value
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, _ *mcp.ToolRequest, arguments jsontext.Value) (*p.CallToolResult, any, error) {
			got.Store(string(arguments))
			return mcp.TextResult("ok"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	sixteen := frameOf(16 << 20)
	client, _ := connectBounded(t, server, sixteen, sixteen)
	blob := strings.Repeat("a", 5<<20)
	result, err := client.CallTool(consumerDeadline(t), "echo", map[string]any{"blob": blob})
	received, _ := got.Load().(string)
	if err != nil || resultText(t, result) != "ok" || !strings.Contains(received, blob) {
		t.Errorf("FAIL large-arguments: err=%v text=%q received=%d", err, resultText(t, result), len(received))
	}
}

func TestReceiverOverFrameEndsSession(t *testing.T) {
	server := boundServer(t, map[string]func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error){
		"big": imageTool(5 << 20),
	})
	sixteen := frameOf(16 << 20)
	t.Run("stream", func(t *testing.T) {
		client, _ := connectBounded(t, server, sixteen, nil)
		ctx := consumerDeadline(t)
		if _, err := client.CallTool(ctx, "big", nil); err == nil {
			t.Fatal("FAIL receiver-over-frame: delivered to a default-frame client")
		}
		err := waitEnded(t, client)
		if err == nil || !errors.Is(err, mcp.ErrResourceLimit) {
			t.Errorf("FAIL receiver-over-frame: client %v", err)
		}
	})
	t.Run("http", func(t *testing.T) {
		client := httpPair(t, server, &mcp.HTTPServerOptions{JSONResponse: true, Limits: *sixteen}, nil, nil)
		ctx := consumerDeadline(t)
		if _, err := client.CallTool(ctx, "big", nil); err == nil {
			t.Fatal("FAIL receiver-over-frame: delivered to a default-frame client")
		}
		if err := waitEnded(t, client); err == nil || !errors.Is(err, mcp.ErrResourceLimit) {
			t.Errorf("FAIL receiver-over-frame: client %v", err)
		}
	})
}

func TestDefaultFrameErrorKinds(t *testing.T) {
	progressErr := &atomic.Value{}
	server := consumerServer(t, nil)
	addSmallTool(t, server)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "chatty"},
		func(ctx context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			err := request.Session().NotifyProgress(ctx, "token", 1, strings.Repeat("p", 5<<20))
			progressErr.Store(errorBox{err})
			return mcp.TextResult("done"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "brief"},
		func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) {
			return &p.GetPromptResult{Description: p.Present("brief"), ResultType: "complete"}, nil
		}); err != nil {
		t.Fatal(err)
	}
	t.Run("stream", func(t *testing.T) {
		serverEnd, clientEnd := streamEnds(t, nil, nil)
		client, _ := connectEnds(t, server, nil, serverEnd, clientEnd)
		pinDefaultKinds(t, client, progressErr, true)
	})
	t.Run("http-json", func(t *testing.T) {
		client := httpPair(t, server, &mcp.HTTPServerOptions{JSONResponse: true}, nil, nil)
		pinDefaultKinds(t, client, progressErr, false)
	})
}

func pinDefaultKinds(t *testing.T, client *mcp.ClientSession, progressErr *atomic.Value, serverProgress bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	under, err := client.CallTool(ctx, "small", map[string]any{"blob": strings.Repeat("a", 4<<20-8<<10)})
	if err != nil || resultText(t, under) != "ok" {
		t.Errorf("FAIL default-frame under: %v", err)
	}
	big := map[string]any{"blob": strings.Repeat("b", 5<<20)}
	_, err = client.CallTool(ctx, "small", big)
	expectLimit(t, "client-arguments", err)
	expectSurvives(t, ctx, client)
	_, err = client.CallToolWithParams(ctx, &p.CallToolRequestParams{Name: "small", Arguments: p.Present(p.CallToolRequestParamsFieldsArguments{Additional: map[string]jsontext.Value{"blob": jsontext.Value(`"` + strings.Repeat("b", 5<<20) + `"`)}})})
	expectLimit(t, "client-arguments-params", err)
	_, err = client.GetPromptWithParams(ctx, &p.GetPromptRequestParams{Name: "brief", Arguments: p.Present(p.GetPromptRequestParamsFieldsArguments{Additional: map[string]string{"blob": strings.Repeat("b", 5<<20)}})})
	expectLimit(t, "client-prompt", err)
	if serverProgress {
		if _, err = client.CallTool(ctx, "chatty", nil); err != nil {
			t.Errorf("FAIL server-progress call: %v", err)
		}
		box, _ := progressErr.Load().(errorBox)
		expectLimit(t, "server-progress", box.err)
	}
	err = client.NotifyProgress(ctx, &p.ProgressNotificationParams{ProgressToken: "token", Progress: 1, Message: strings.Repeat("m", 5<<20)})
	expectLimit(t, "client-progress", err)
	expectSurvives(t, ctx, client)
}

func TestElicitOverFrame(t *testing.T) {
	server := consumerServer(t, nil)
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	handle, err := transport.IO(serverReader, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	type served struct {
		session *mcp.ServerSession
		err     error
	}
	ready := make(chan served, 1)
	go func() {
		session, err := server.Connect(context.Background(), handle)
		ready <- served{session, err}
	}()
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{"elicitation":{}},"clientInfo":{"name":"legacy","version":"1"}}}` + "\n"
	if _, err := io.WriteString(clientWriter, initialize); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(clientReader)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	if !scanner.Scan() {
		t.Fatalf("FAIL server-elicit: no initialize result: %v", scanner.Err())
	}
	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(scanner.Bytes(), &reply); err != nil || len(reply.Result) == 0 || len(reply.Error) != 0 {
		t.Fatalf("FAIL server-elicit: initialize: %s %v", scanner.Bytes(), err)
	}
	if _, err := io.WriteString(clientWriter, "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"); err != nil {
		t.Fatal(err)
	}
	result := <-ready
	if result.err != nil || result.session == nil {
		t.Fatalf("FAIL server-elicit: connect: %v", result.err)
	}
	t.Cleanup(func() { _ = clientWriter.Close(); _ = result.session.Close() })
	_, err = result.session.Elicit(consumerDeadline(t), strings.Repeat("e", 5<<20), map[string]any{"type": "object"})
	expectLimit(t, "server-elicit", err)
	if err := result.session.Err(); err != nil {
		t.Errorf("FAIL server-elicit: session ended: %v", err)
	}
}

func waitEnded(t *testing.T, client *mcp.ClientSession) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := client.Wait(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	return err
}

func unwrapChain(err error) []string {
	var chain []string
	for err != nil && len(chain) < 6 {
		chain = append(chain, err.Error())
		err = errors.Unwrap(err)
	}
	return chain
}

func expectLimit(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil || !errors.Is(err, mcp.ErrResourceLimit) || !errors.Is(err, transport.ErrLimit) || !strings.Contains(err.Error(), "request exceeds the transport frame limit") {
		t.Errorf("FAIL %s: want ErrResourceLimit and transport.ErrLimit, got %v chain %v", name, err, unwrapChain(err))
	}
	var codecErr *codec.Error
	if errors.As(err, &codecErr) {
		t.Errorf("FAIL %s: codec error still in the chain: %v", name, err)
	}
}

func TestOutboundValueBound(t *testing.T) {
	server := boundServer(t, nil)
	sixteen := frameOf(16 << 20)
	client, serverSession := connectBounded(t, server, sixteen, sixteen)
	ctx := consumerDeadline(t)
	values := make([]any, 2_097_153)
	for i := range values {
		values[i] = 0
	}
	_, err := client.CallTool(ctx, "small", map[string]any{"values": values})
	expectLimit(t, "outbound-value-bound", err)
	expectSurvives(t, ctx, client)
	if err := serverSession.Err(); err != nil {
		t.Errorf("FAIL outbound-value-bound: receiver session ended: %v", err)
	}
}
