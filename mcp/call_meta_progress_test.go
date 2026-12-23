package mcp_test

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"sync"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// Row V21 of
// 0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md.
// A red result stops Phase 1: the fix is amended before any production code.

func TestCallToolParamsMetaRoundTrip(t *testing.T) {
	const grant = `{"grantId":"00112233445566778899aabbccddeeff"}`
	var seen string
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "grant"},
		func(_ context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			if request == nil || request.Params == nil || request.Params.Meta.Additional == nil {
				seen = ""
			} else {
				seen = string(request.Params.Meta.Additional[grantKey()])
			}
			return mcp.TextResult("ok"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	params := &p.CallToolRequestParams{
		Name: "grant",
		Meta: p.RequestMetaObject{Additional: map[string]jsontext.Value{grantKey(): jsontext.Value(grant)}},
	}
	if _, err := client.CallToolWithParams(consumerDeadline(t), params); err != nil {
		t.Fatalf("FAIL meta-round-trip: call: %v", err)
	}
	if seen != grant {
		t.Errorf("FAIL meta-round-trip: handler read %q, want %q", seen, grant)
	}
}

func TestToolWrapperHidesMetaKey(t *testing.T) {
	const grant = `{"grantId":"aabb"}`
	var (
		wrapperSaw [2]string
		innerSaw   [2]string
		middleware [2]string
		callIndex  int
	)
	inner := func(_ context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
		innerSaw[callIndex] = grantValue(request)
		return mcp.TextResult("ok"), nil, nil
	}
	server := consumerServer(t, nil)
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "grant" {
				if raw, ok := call.Meta.Additional[grantKey()]; ok {
					middleware[callIndex] = string(raw)
				} else {
					middleware[callIndex] = "absent"
				}
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "grant"},
		func(ctx context.Context, request *mcp.ToolRequest, in map[string]any) (*p.CallToolResult, any, error) {
			wrapperSaw[callIndex] = grantValue(request)
			if request != nil && request.Params != nil && request.Params.Meta.Additional != nil {
				delete(request.Params.Meta.Additional, grantKey())
			}
			return inner(ctx, request, in)
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	params := &p.CallToolRequestParams{
		Name: "grant",
		Meta: p.RequestMetaObject{Additional: map[string]jsontext.Value{grantKey(): jsontext.Value(grant)}},
	}
	for callIndex = 0; callIndex < 2; callIndex++ {
		if _, err := client.CallToolWithParams(ctx, params); err != nil {
			t.Fatalf("FAIL wrapper-hides-key: call %d: %v", callIndex, err)
		}
	}
	t.Logf("middleware Parameters() view: call0=%q call1=%q", middleware[0], middleware[1])
	if wrapperSaw[0] != grant || innerSaw[0] != "" {
		t.Errorf("FAIL wrapper-hides-key: first call wrapper=%q inner=%q", wrapperSaw[0], innerSaw[0])
	}
	if wrapperSaw[1] != grant || innerSaw[1] != "" {
		t.Errorf("FAIL wrapper-hides-key: second call wrapper=%q inner=%q", wrapperSaw[1], innerSaw[1])
	}
}

func grantValue(request *mcp.ToolRequest) string {
	if request == nil || request.Params == nil || request.Params.Meta.Additional == nil {
		return ""
	}
	return string(request.Params.Meta.Additional[grantKey()])
}

func TestToolProgressReachesClient(t *testing.T) {
	// The SDK delivers a call's response and its progress notification on
	// different goroutines, so the notification may arrive after the call
	// returns, and a late one must not reach the next subtest. Each subtest
	// registers its own channel under its token; the callback routes by token
	// and ignores tokens nobody registered.
	var routes sync.Map // token text -> chan *p.ProgressNotificationParams
	server := consumerServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "progress"},
		func(ctx context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			token, ok := request.Params.Meta.ProgressToken.Get()
			if !ok {
				return nil, nil, fmt.Errorf("no progress token")
			}
			if text, err := token.AsString(); err == nil {
				if err := request.Session().NotifyProgressWithParams(ctx, &p.ProgressNotificationParams{ProgressToken: text, Progress: 1}); err != nil {
					return nil, nil, err
				}
			} else if number, err := token.AsInteger(); err == nil {
				if err := request.Session().NotifyProgressWithParams(ctx, &p.ProgressNotificationParams{ProgressToken: number, Progress: 2}); err != nil {
					return nil, nil, err
				}
			} else {
				return nil, nil, fmt.Errorf("unreadable progress token")
			}
			return mcp.TextResult("ok"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, &mcp.ClientOptions{Progress: func(_ context.Context, params *p.ProgressNotificationParams) {
		if params == nil {
			return
		}
		if route, ok := routes.Load(fmt.Sprint(params.ProgressToken)); ok {
			route.(chan *p.ProgressNotificationParams) <- params
		}
	}})
	ctx := consumerDeadline(t)
	stringToken, err := p.ProgressTokenFromString("step")
	if err != nil {
		t.Fatal(err)
	}
	integer, err := p.NewNumber("7")
	if err != nil {
		t.Fatal(err)
	}
	integerToken, err := p.ProgressTokenFromInteger(integer)
	if err != nil {
		t.Fatal(err)
	}
	calls := []struct {
		name  string
		token p.ProgressToken
		want  string
		value string
	}{
		{"string", stringToken, "step", "1"},
		{"integer", integerToken, "7", "2"},
	}
	for _, call := range calls {
		t.Run(call.name, func(t *testing.T) {
			received := make(chan *p.ProgressNotificationParams, 4)
			routes.Store(call.want, received)
			t.Cleanup(func() { routes.Delete(call.want) })
			params := &p.CallToolRequestParams{
				Name: "progress",
				Meta: p.RequestMetaObject{ProgressToken: p.Present(call.token)},
			}
			if _, err := client.CallToolWithParams(ctx, params); err != nil {
				t.Fatalf("FAIL progress-%s: call: %v", call.name, err)
			}
			// The notification may land after the call returns: wait for this
			// subtest's own. ctx is only a hang guard, bounded by the test
			// timeout; no wall-clock deadline decides the result.
			select {
			case got := <-received:
				if fmt.Sprint(got.ProgressToken) != call.want {
					t.Errorf("FAIL progress-%s: client received %+v, want token %s", call.name, got, call.want)
				}
				if fmt.Sprint(got.Progress) != call.value {
					t.Errorf("FAIL progress-%s: client received progress %v, want %s", call.name, got.Progress, call.value)
				}
			case <-ctx.Done():
				t.Errorf("FAIL progress-%s: client received no progress notification (hang guard): %v", call.name, ctx.Err())
			}
		})
	}
}
