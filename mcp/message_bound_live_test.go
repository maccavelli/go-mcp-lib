package mcp_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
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

// largeResultsParallel caps how many TestLargeResultsFollowFrame cases run at
// once: the CPU count of the slowest host the race bound is measured on (the
// 4-CPU Linux role, scripts/gate_common.py).
const largeResultsParallel = 4

// largeResultsSlots is how many TestLargeResultsFollowFrame cases run at once
// with procs CPUs available: largeResultsParallel, but never more than the
// CPUs, so GOMAXPROCS=2 does not run four multi-MiB race pipelines on two
// (0029 R18).
func largeResultsSlots(procs int) int {
	return min(largeResultsParallel, max(1, procs))
}

// TestLargeResultsSlots pins the slot cap (0029 R18).
func TestLargeResultsSlots(t *testing.T) {
	for procs, want := range map[int]int{0: 1, 1: 1, 2: 2, 3: 3, 4: 4, 8: 4, 64: 4} {
		if got := largeResultsSlots(procs); got != want {
			t.Errorf("FAIL slots at GOMAXPROCS=%d: %d, want %d", procs, got, want)
		}
	}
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
	type largeCase struct {
		name                       string
		serverLimits, clientLimits *transport.Limits
		httpJSON, httpSSE          bool
		tool, want                 string
		blob                       bool
	}
	// V46: every payload at frames 16 MiB and 64 MiB on stream, HTTP JSON and
	// HTTP SSE (EventBytes raised to its 16 MiB hard cap), plus the 20 MiB
	// image at 64 MiB on stream and HTTP JSON only.
	var cases []largeCase
	for _, frame := range []int{16, 64} {
		transports := []struct {
			name              string
			limits            *transport.Limits
			httpJSON, httpSSE bool
		}{
			{"stream", frameOf(frame << 20), false, false},
			{"http-json", frameOf(frame << 20), true, false},
			{"http-sse", eventOf(frame<<20, 16<<20), false, true},
		}
		for _, tr := range transports {
			suffix := "-" + strconv.Itoa(frame)
			cases = append(cases,
				largeCase{tr.name + "-image" + suffix, tr.limits, tr.limits, tr.httpJSON, tr.httpSSE, "image", strings.Repeat("A", five), false},
				largeCase{tr.name + "-pair" + suffix, tr.limits, tr.limits, tr.httpJSON, tr.httpSSE, "pair", "", false},
				largeCase{tr.name + "-audio" + suffix, tr.limits, tr.limits, tr.httpJSON, tr.httpSSE, "audio", strings.Repeat("A", five), false},
				largeCase{tr.name + "-blob" + suffix, tr.limits, tr.limits, tr.httpJSON, tr.httpSSE, "", "", true},
			)
			if frame == 64 && !tr.httpSSE {
				cases = append(cases, largeCase{tr.name + "-wide" + suffix, tr.limits, tr.limits, tr.httpJSON, tr.httpSSE, "wide", strings.Repeat("A", 20<<20), false})
			}
		}
	}
	// 0024 D6: the cases run in parallel, at most largeResultsParallel at once,
	// so the matrix fits the race budget. Each case has its own session; a
	// slot is released only after the case's sessions and listeners close.
	slots := make(chan struct{}, largeResultsSlots(runtime.GOMAXPROCS(0)))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			t.Cleanup(func() { <-slots })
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
		// The pair: two 3 MiB images, each delivered byte for byte, in order.
		if len(result.Content) != 2 {
			t.Fatalf("FAIL large-results %s: %d blocks", name, len(result.Content))
		}
		for i, sent := range []string{strings.Repeat("A", 3<<20), strings.Repeat("B", 3<<20)} {
			image, err := result.Content[i].AsImageContent()
			if err != nil || image.Data != sent || image.MIMEType != "image/png" {
				t.Errorf("FAIL large-results %s: image %d not delivered byte for byte (%d bytes, %v)", name, i, len(image.Data), err)
			}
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
	text := ""
	if result != nil {
		text = resultText(t, result)
	}
	if err != nil || text != "ok" || !strings.Contains(received, blob) {
		t.Errorf("FAIL large-arguments: err=%v text=%q received=%d", err, text, len(received))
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
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "near"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.TextResult(nearFrame), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	over := imageTool(5 << 20)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "over"},
		func(ctx context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			result, err := over(ctx, request)
			return result, nil, err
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

// nearFrame is V48's 4 MiB − 1 KiB result text: with no Limits it is delivered.
var nearFrame = strings.Repeat("n", 4<<20-1<<10)

// pinDefaultKinds gives each call its own consumerDeadline: a hang guard taken
// from the test binary's deadline, so no wall-clock limit decides a kind.
func pinDefaultKinds(t *testing.T, client *mcp.ClientSession, progressErr *atomic.Value, serverProgress bool) {
	t.Helper()
	near, err := client.CallTool(consumerDeadline(t), "near", nil)
	if err != nil || near == nil || resultText(t, near) != nearFrame {
		t.Errorf("FAIL default-frame result: a 4 MiB - 1 KiB result was not delivered byte for byte: %v", err)
	}
	under, err := client.CallTool(consumerDeadline(t), "small", map[string]any{"blob": strings.Repeat("a", 4<<20-8<<10)})
	if err != nil || resultText(t, under) != "ok" {
		t.Errorf("FAIL default-frame under: %v", err)
	}
	// V48/V54's result kind: a 5 MiB image over the default frame fails only
	// that call, with the transport's -32603 reply, and the session survives.
	_, err = client.CallTool(consumerDeadline(t), "over", nil)
	expectOversizeResult(t, "default-frame over-frame result", err)
	expectSurvives(t, consumerDeadline(t), client)
	big := map[string]any{"blob": strings.Repeat("b", 5<<20)}
	_, err = client.CallTool(consumerDeadline(t), "small", big)
	expectLimit(t, "client-arguments", err)
	expectSurvives(t, consumerDeadline(t), client)
	_, err = client.CallToolWithParams(consumerDeadline(t), &p.CallToolRequestParams{Name: "small", Arguments: p.Present(p.CallToolRequestParamsFieldsArguments{Additional: map[string]jsontext.Value{"blob": jsontext.Value(`"` + strings.Repeat("b", 5<<20) + `"`)}})})
	expectLimit(t, "client-arguments-params", err)
	_, err = client.GetPromptWithParams(consumerDeadline(t), &p.GetPromptRequestParams{Name: "brief", Arguments: p.Present(p.GetPromptRequestParamsFieldsArguments{Additional: map[string]string{"blob": strings.Repeat("b", 5<<20)}})})
	expectLimit(t, "client-prompt", err)
	if serverProgress {
		if _, err = client.CallTool(consumerDeadline(t), "chatty", nil); err != nil {
			t.Errorf("FAIL server-progress call: %v", err)
		}
		box, _ := progressErr.Load().(errorBox)
		expectLimit(t, "server-progress", box.err)
	}
	err = client.NotifyProgress(consumerDeadline(t), &p.ProgressNotificationParams{ProgressToken: "token", Progress: 1, Message: strings.Repeat("m", 5<<20)})
	expectLimit(t, "client-progress", err)
	expectSurvives(t, consumerDeadline(t), client)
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

// waitEnded waits for the client session to end and returns its terminal
// error. Its bound is consumerDeadline, a hang guard from the test binary's
// deadline: a session that ends late still passes, and one that never ends
// fails with the guard's deadline error, never by a wall-clock window.
func waitEnded(t *testing.T, client *mcp.ClientSession) error {
	t.Helper()
	return client.Wait(consumerDeadline(t))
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

// expectOversizeResult pins V54's result kind (FA21): the call fails as
// ErrToolCall carrying the transport's JSON-RPC reply, code -32603 and the
// message "result exceeds the transport frame limit". ErrToolCall alone is not
// enough: a connection that died returns it too.
func expectOversizeResult(t *testing.T, name string, err error) {
	t.Helper()
	const message = "result exceeds the transport frame limit"
	var wire *jsonrpc.Error
	found := errors.As(err, &wire)
	if err == nil || !errors.Is(err, mcp.ErrToolCall) || !found || wire.Code != -32603 || wire.Message != message {
		got := "no JSON-RPC error in the chain"
		if found {
			got = fmt.Sprintf("code %d message %q", wire.Code, wire.Message)
		}
		t.Errorf("FAIL %s: want ErrToolCall with the -32603 reply %q, got %v (%s) chain %v", name, message, err, got, unwrapChain(err))
	}
}

// overCapValues is a JSON object {"values":[0,...]} holding exactly 2,097,153
// JSON values (the object, its member name, the array and 2,097,150 zeros):
// one over V50's cap, in about 4 MiB, far under a 16 MiB frame.
const overCapZeros = 2_097_153 - 3

// V50 outbound: at a 16 MiB frame, a tool result of 2,097,153 values fails that
// call and the next call succeeds; tool arguments of 2,097,153 values fail on
// the client with ErrResourceLimit and the session survives; stream and HTTP
// JSON.
func TestOutboundValueBound(t *testing.T) {
	structured := jsontext.Value(`{"values":[` + strings.Repeat("0,", overCapZeros-1) + `0]}`)
	server := boundServer(t, map[string]func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error){
		"dense": func(context.Context, *mcp.ToolRequest) (*p.CallToolResult, error) {
			return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{}, StructuredContent: p.Present(structured)}, nil
		},
	})
	values := make([]any, overCapZeros)
	for i := range values {
		values[i] = 0
	}
	sixteen := frameOf(16 << 20)
	t.Run("stream", func(t *testing.T) {
		client, serverSession := connectBounded(t, server, sixteen, sixteen)
		outboundValueLegs(t, client, values)
		if err := serverSession.Err(); err != nil {
			t.Errorf("FAIL outbound-value-bound stream: server session ended: %v", err)
		}
	})
	t.Run("http-json", func(t *testing.T) {
		client := httpPair(t, server, &mcp.HTTPServerOptions{JSONResponse: true, Limits: *sixteen}, &transport.HTTPClientOptions{Limits: *sixteen}, nil)
		outboundValueLegs(t, client, values)
	})
}

func outboundValueLegs(t *testing.T, client *mcp.ClientSession, values []any) {
	t.Helper()
	_, err := client.CallTool(consumerDeadline(t), "dense", nil)
	expectOversizeResult(t, "outbound-value-bound result", err)
	expectSurvives(t, consumerDeadline(t), client)
	_, err = client.CallTool(consumerDeadline(t), "small", map[string]any{"values": values})
	expectLimit(t, "outbound-value-bound arguments", err)
	expectSurvives(t, consumerDeadline(t), client)
}
