package consumers

import (
	"bufio"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// The magictools fixture mirrors mcp-server-magictools: a proxy server that
// spawns downstream servers over transport.Command and registers their tools
// raw, with the downstream schemas, under <server>.<tool>. The downstreams are
// a library server (this test binary as a child) and a go-sdk v1.6.1 server.
// The proxy normalizes a non-conforming downstream schema (GC01), forwards
// results unchanged (FA25), probes downstream health (FA15), and serves large
// call_proxy output through the mcp://magictools/raw/{id} resource template,
// in parts when it exceeds the part size (FA14 B). It has one prompt.

// exactStructured and foreignSchema must match legacypeer/main.go.txt.
const (
	exactStructured = `{"id":12345678901234567890123,"neg":-9007199254740993,"ratio":0.1000000000000000055511151231257827}`
	foreignSchema   = `{"$schema":7,"type":"object","properties":{"id":{"type":"string"}}}`
	// lookupSchema conforms; its maximum is above 2^53.
	lookupSchema = `{"type":"object","properties":{"n":{"type":"integer","maximum":9007199254740993}}}`

	rawPrefix        = "mcp://magictools/raw/"
	summaryThreshold = 4000
	rawPartBytes     = 64 << 10
	dumpBytes        = 150000
)

type nativeEchoInput struct {
	Msg string `json:"msg"`
}

type nativeEchoOutput struct {
	Echo string `json:"echo"`
}

type nativeDumpInput struct {
	Bytes int `json:"bytes"`
}

// dumpPayload is deterministic and position-dependent, so a part out of order
// or duplicated changes the concatenation.
func dumpPayload(size int) string {
	var builder strings.Builder
	for line := 0; builder.Len() < size; line++ {
		fmt.Fprintf(&builder, "%015d\n", line)
	}
	return builder.String()[:size]
}

const mediaContent = `[` +
	`{"type":"text","text":"native text"},` +
	`{"type":"image","data":"cG5n","mimeType":"image/png"},` +
	`{"type":"audio","data":"d2F2","mimeType":"audio/wav"},` +
	`{"type":"resource_link","uri":"file:///native/link","name":"link","mimeType":"text/plain","size":5},` +
	`{"type":"resource","resource":{"uri":"file:///native/embedded","mimeType":"text/plain","text":"embedded"}}]`

var allContentTypes = []string{"text", "image", "audio", "resource_link", "resource"}

func newNativeDownstream() (*mcp.Server, error) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "native-downstream", Version: "1"}})
	if err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo", Description: "echo msg"},
		func(_ context.Context, _ *mcp.ToolRequest, input nativeEchoInput) (*p.CallToolResult, nativeEchoOutput, error) {
			return nil, nativeEchoOutput{Echo: input.Msg}, nil
		})
	if err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "lookup", Description: "raw arguments", InputSchema: json.RawMessage(lookupSchema)},
		func(_ context.Context, _ *mcp.ToolRequest, raw jsontext.Value) (*p.CallToolResult, any, error) {
			return mcp.TextResult("raw:" + string(raw)), nil, nil
		})
	if err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "bignum", Description: "exact numbers", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			result, err := owned[p.CallToolResult](`{"resultType":"complete","content":[],"structuredContent":` + exactStructured + `}`)
			return result, nil, err
		})
	if err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "media", Description: "every content type", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			result, err := owned[p.CallToolResult](`{"resultType":"complete","content":` + mediaContent + `}`)
			return result, nil, err
		})
	if err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "dump", Description: "large text output"},
		func(_ context.Context, _ *mcp.ToolRequest, input nativeDumpInput) (*p.CallToolResult, any, error) {
			return mcp.TextResult(dumpPayload(input.Bytes)), nil, nil
		})
	return server, err
}

type downstream struct {
	name    string
	session *mcp.ClientSession
	cmd     *exec.Cmd
	stderr  *syncBuffer
	seen    *diagnostics
}

type magicProxy struct {
	server      *mcp.Server
	downstreams []*downstream

	mu  sync.Mutex
	seq int
	raw map[string]string
}

type callProxyInput struct {
	Server    string         `json:"server"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type healthReport struct {
	Servers       map[string]string `json:"servers"`
	ForeignSchema []string          `json:"foreign_schema"`
}

type promptArgument = p.PromptArgument

// newMagicProxy connects the proxy's downstreams, each within the startup
// budget; zero keeps the library's discover default.
func newMagicProxy(ctx context.Context, legacyPath string, startup time.Duration) (*magicProxy, error) {
	if legacyPath == "" {
		return nil, errors.New("legacy downstream path missing")
	}
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "magictools", Version: "1"}, DeclareTools: true})
	if err != nil {
		return nil, err
	}
	proxy := &magicProxy{server: server, raw: map[string]string{}}
	native, nativeStderr, err := childCommand("native")
	if err != nil {
		return nil, err
	}
	legacy := exec.Command(legacyPath, "-mode", "magic-downstream")
	legacyStderr := &syncBuffer{}
	legacy.Stderr = legacyStderr
	for _, spec := range []struct {
		name   string
		cmd    *exec.Cmd
		stderr *syncBuffer
	}{{"native", native, nativeStderr}, {"legacy", legacy, legacyStderr}} {
		if err := proxy.attach(ctx, spec.name, spec.cmd, spec.stderr, startup); err != nil {
			proxy.close()
			return nil, err
		}
	}
	if err := proxy.register(); err != nil {
		proxy.close()
		return nil, err
	}
	return proxy, nil
}

// attach connects one downstream and registers its tools raw.
func (m *magicProxy) attach(ctx context.Context, name string, cmd *exec.Cmd, stderr *syncBuffer, startup time.Duration) error {
	seen := &diagnostics{}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "magictools-gateway", Version: "1"}, Diagnostics: seen.record})
	if err != nil {
		return err
	}
	handle, err := transport.Command(cmd, nil)
	if err != nil {
		return err
	}
	session, err := client.ConnectWithOptions(ctx, handle, &mcp.ConnectOptions{DiscoverTimeout: startup})
	if err != nil {
		return fmt.Errorf("connect %s: %w; stderr: %s", name, err, stderr)
	}
	child := &downstream{name: name, session: session, cmd: cmd, stderr: stderr, seen: seen}
	m.downstreams = append(m.downstreams, child)
	listed, err := session.ListTools(ctx)
	if err != nil {
		return fmt.Errorf("list %s: %w", name, err)
	}
	flagged := seen.flagged()
	for _, tool := range listed.Tools {
		schema, err := codec.Marshal(tool.InputSchema, codec.DefaultBounds())
		if err != nil {
			return err
		}
		if slices.Contains(flagged, tool.Name) {
			if schema, err = normalizeSchema(schema); err != nil {
				return err
			}
		}
		err = mcp.AddTool(m.server, &mcp.ToolRegistration{Name: name + "." + tool.Name, Title: tool.Title, Description: tool.Description,
			InputSchema: json.RawMessage(schema)}, forward(child, tool.Name))
		if err != nil {
			return fmt.Errorf("register %s.%s: %w", name, tool.Name, err)
		}
	}
	return nil
}

// normalizeSchema is magictools' SanitizeToolSchema for what GC01 flags: a
// non-string $schema is dropped and a missing root type becomes object.
func normalizeSchema(schema []byte) ([]byte, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(schema, &members); err != nil {
		return nil, err
	}
	var dialect string
	if raw, ok := members["$schema"]; ok && json.Unmarshal(raw, &dialect) != nil {
		delete(members, "$schema")
	}
	if _, ok := members["type"]; !ok {
		members["type"] = json.RawMessage(`"object"`)
	}
	return json.Marshal(members)
}

// forward is a raw proxied tool: argument bytes go down exactly, the result
// comes back unchanged.
func forward(child *downstream, tool string) mcp.ToolHandler[jsontext.Value, any] {
	return func(ctx context.Context, _ *mcp.ToolRequest, raw jsontext.Value) (*p.CallToolResult, any, error) {
		params := &p.CallToolRequestParams{Name: tool}
		if len(raw) != 0 && string(raw) != "null" {
			var arguments p.CallToolRequestParamsFieldsArguments
			if err := codec.Unmarshal(raw, &arguments, codec.DefaultBounds()); err != nil {
				return mcp.ErrorResult("arguments: " + err.Error()), nil, nil
			}
			params.Arguments = p.Present(arguments)
		}
		result, err := child.session.CallToolWithParams(ctx, params)
		return result, nil, err
	}
}

func (m *magicProxy) find(name string) *downstream {
	for _, child := range m.downstreams {
		if child.name == name {
			return child
		}
	}
	return nil
}

// store keeps a large payload and returns its resource links, one per part.
func (m *magicProxy) store(payload string) ([]p.ContentBlock, error) {
	m.mu.Lock()
	m.seq++
	id := "r" + strconv.Itoa(m.seq)
	var parts []string
	for offset := 0; offset < len(payload); offset += rawPartBytes {
		parts = append(parts, payload[offset:min(offset+rawPartBytes, len(payload))])
	}
	ids := []string{id}
	if len(parts) > 1 {
		ids = ids[:0]
		for index := range parts {
			ids = append(ids, fmt.Sprintf("%s-part%d", id, index+1))
		}
	}
	for index, part := range parts {
		m.raw[ids[index]] = part
	}
	m.mu.Unlock()
	summary, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text",
		Text: fmt.Sprintf("output of %d bytes summarized; read %d resource link(s) for the full data", len(payload), len(ids))})
	if err != nil {
		return nil, err
	}
	blocks := []p.ContentBlock{summary}
	for index, part := range parts {
		link, err := p.ContentBlockFromResourceLink(p.ResourceLink{Type: "resource_link", URI: rawPrefix + ids[index], Name: "raw " + ids[index],
			MIMEType: p.Present("text/plain"), Size: p.Present(p.Number(strconv.Itoa(len(part))))})
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, link)
	}
	return blocks, nil
}

func (m *magicProxy) register() error {
	err := mcp.AddTool(m.server, &mcp.ToolRegistration{Name: "call_proxy", Description: "forward a call to a downstream tool"},
		func(ctx context.Context, _ *mcp.ToolRequest, input callProxyInput) (*p.CallToolResult, any, error) {
			child := m.find(input.Server)
			if child == nil {
				return mcp.ErrorResult("unknown server " + input.Server), nil, nil
			}
			result, err := child.session.CallTool(ctx, input.Tool, input.Arguments)
			if err != nil {
				return nil, nil, err
			}
			if text := texts(result); len(text) > summaryThreshold && !isError(result) {
				blocks, err := m.store(text)
				if err != nil {
					return nil, nil, err
				}
				return &p.CallToolResult{ResultType: "complete", Content: blocks}, nil, nil
			}
			return result, nil, nil
		})
	if err != nil {
		return err
	}
	err = mcp.AddTool(m.server, &mcp.ToolRegistration{Name: "get_health_report", Description: "downstream liveness"},
		func(ctx context.Context, _ *mcp.ToolRequest, _ struct{}) (*p.CallToolResult, healthReport, error) {
			report := healthReport{Servers: map[string]string{}, ForeignSchema: []string{}}
			for _, child := range m.downstreams {
				report.Servers[child.name] = "ok"
				if err := child.session.Probe(ctx); err != nil {
					report.Servers[child.name] = "down"
				}
				for _, tool := range child.seen.flagged() {
					report.ForeignSchema = append(report.ForeignSchema, child.name+"."+tool)
				}
			}
			return nil, report, nil
		})
	if err != nil {
		return err
	}
	err = mcp.AddResourceTemplate(m.server, &mcp.ResourceTemplateRegistration{Name: "Raw Tool Output", URITemplate: rawPrefix + "{id}",
		Description: "full raw output of a summarized call_proxy result", MIMEType: "text/plain"},
		func(_ context.Context, request *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			id := strings.TrimPrefix(request.Params.URI, rawPrefix)
			m.mu.Lock()
			data, ok := m.raw[id]
			m.mu.Unlock()
			if !ok {
				return nil, fmt.Errorf("resource not found: %s", id)
			}
			item, err := p.ReadResourceResultFieldsContentsItemFromTextResourceContents(p.TextResourceContents{URI: request.Params.URI, MIMEType: p.Present("text/plain"), Text: data})
			if err != nil {
				return nil, err
			}
			return &p.ReadResourceResult{Contents: []p.ReadResourceResultFieldsContentsItem{item}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
		})
	if err != nil {
		return err
	}
	return mcp.AddPrompt(m.server, &mcp.PromptRegistration{Name: "pipeline-start", Description: "initialize the DAG orchestrator",
		Arguments: []*promptArgument{{Name: "load", Description: "the context to load", Required: true}}},
		func(_ context.Context, request *mcp.PromptRequest) (*p.GetPromptResult, error) {
			load := ""
			if arguments, ok := request.Params.Arguments.Get(); ok {
				load = arguments.Additional["load"]
			}
			if load == "" {
				return nil, errors.New("the 'load' argument is required")
			}
			content, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: fmt.Sprintf("You are the Autonomous DAG Orchestrator. Payload to load: %q.", load)})
			if err != nil {
				return nil, err
			}
			return &p.GetPromptResult{ResultType: "complete", Description: p.Present("Autonomous DAG Orchestrator Instructions"),
				Messages: []p.PromptMessage{{Role: "user", Content: content}}}, nil
		})
}

func (m *magicProxy) close() {
	for _, child := range m.downstreams {
		_ = child.session.Close()
	}
}

func TestConsumerMagicTools(t *testing.T) {
	for _, kind := range transports {
		t.Run(kind, func(t *testing.T) {
			ctx := deadline(t)
			session := open(t, kind, "magictools", nil)

			t.Run("listing", func(t *testing.T) {
				listed := tools(t, ctx, session)
				for _, name := range []string{"call_proxy", "get_health_report", "native.echo", "native.lookup", "native.bignum", "native.media", "native.dump",
					"legacy.echo", "legacy.raw_schema", "legacy.bignum", "legacy.media"} {
					if _, ok := listed[name]; !ok {
						t.Errorf("FAIL proxy does not list %s: %v", name, names(listed))
					}
				}
				if got := wire(t, listed["native.lookup"].InputSchema); !sameJSON(t, got, []byte(lookupSchema)) {
					t.Errorf("FAIL downstream schema not re-served exactly:\n got %s\nwant %s", got, lookupSchema)
				}
				if got := wire(t, listed["legacy.raw_schema"].InputSchema); !sameJSON(t, got, []byte(`{"type":"object","properties":{"id":{"type":"string"}}}`)) {
					t.Errorf("FAIL non-conforming schema not normalized by the proxy: %s", got)
				}
				lookup := call(t, ctx, session, "native.lookup", map[string]any{"n": json.Number("9007199254740993")})
				if texts(lookup) != `raw:{"n":9007199254740993}` {
					t.Errorf("FAIL raw arguments not forwarded exactly: %s", wire(t, lookup))
				}
				echo := call(t, ctx, session, "legacy.echo", map[string]any{"msg": "hop"})
				if isError(echo) || !sameJSON(t, structured(t, echo), []byte(`{"echo":"hop"}`)) {
					t.Errorf("FAIL legacy echo through the proxy: %s", wire(t, echo))
				}
			})

			t.Run("bignum", func(t *testing.T) {
				for _, route := range []struct {
					tool      string
					arguments map[string]any
				}{
					{"native.bignum", nil}, {"legacy.bignum", nil},
					{"call_proxy", map[string]any{"server": "native", "tool": "bignum"}},
					{"call_proxy", map[string]any{"server": "legacy", "tool": "bignum"}},
				} {
					result := call(t, ctx, session, route.tool, route.arguments)
					raw := structured(t, result)
					if isError(result) || !sameJSON(t, raw, []byte(exactStructured)) {
						t.Errorf("FAIL %s %v structuredContent not exact: %s", route.tool, route.arguments, raw)
					}
				}
			})

			t.Run("content-types", func(t *testing.T) {
				for _, tool := range []string{"native.media", "legacy.media"} {
					result := call(t, ctx, session, tool, nil)
					if got := contentTypes(t, result); isError(result) || !slices.Equal(got, allContentTypes) {
						t.Errorf("FAIL %s content types %v, want %v: %s", tool, got, allContentTypes, wire(t, result))
					}
				}
			})

			t.Run("health", func(t *testing.T) {
				result := call(t, ctx, session, "get_health_report", nil)
				if isError(result) || !sameJSON(t, structured(t, result), []byte(`{"servers":{"native":"ok","legacy":"ok"},"foreign_schema":["legacy.raw_schema"]}`)) {
					t.Errorf("FAIL health report: %s", wire(t, result))
				}
			})

			t.Run("raw-parts", func(t *testing.T) {
				small := call(t, ctx, session, "call_proxy", map[string]any{"server": "native", "tool": "dump", "arguments": map[string]any{"bytes": 100}})
				if texts(small) != dumpPayload(100) {
					t.Errorf("FAIL small output was not passed through: %s", wire(t, small))
				}
				result := call(t, ctx, session, "call_proxy", map[string]any{"server": "native", "tool": "dump", "arguments": map[string]any{"bytes": dumpBytes}})
				if isError(result) || len(texts(result)) > summaryThreshold {
					t.Fatalf("FAIL large output not summarized: %d bytes of text", len(texts(result)))
				}
				var assembled strings.Builder
				links := 0
				for _, block := range result.Content {
					link, err := block.AsResourceLink()
					if err != nil || link.Type != "resource_link" {
						continue
					}
					links++
					if !strings.HasPrefix(link.URI, rawPrefix) {
						t.Errorf("FAIL link outside the raw template: %s", link.URI)
					}
					read, err := session.ReadResource(ctx, link.URI)
					if err != nil {
						t.Fatalf("FAIL read %s: %v", link.URI, err)
					}
					for _, item := range read.Contents {
						contents, err := item.AsTextResourceContents()
						if err != nil {
							t.Fatalf("FAIL %s contents: %v", link.URI, err)
						}
						if len(contents.Text) > rawPartBytes {
							t.Errorf("FAIL part %s is %d bytes, over the part size", link.URI, len(contents.Text))
						}
						assembled.WriteString(contents.Text)
					}
				}
				if want := (dumpBytes + rawPartBytes - 1) / rawPartBytes; links != want {
					t.Errorf("FAIL %d resource links, want %d parts", links, want)
				}
				if assembled.String() != dumpPayload(dumpBytes) {
					t.Errorf("FAIL parts do not reassemble the payload (%d of %d bytes)", assembled.Len(), dumpBytes)
				}
				if _, err := session.ReadResource(ctx, rawPrefix+"missing"); err == nil {
					t.Error("FAIL unknown raw id was served")
				}
				templates, err := session.ListResourceTemplates(ctx)
				if err != nil || len(templates.ResourceTemplates) != 1 || templates.ResourceTemplates[0].URITemplate != rawPrefix+"{id}" {
					t.Errorf("FAIL resource templates %+v: %v", templates, err)
				}
			})

			t.Run("prompt", func(t *testing.T) {
				listed, err := session.ListPrompts(ctx)
				if err != nil || len(listed.Prompts) != 1 || listed.Prompts[0].Name != "pipeline-start" {
					t.Fatalf("FAIL prompts %+v: %v", listed, err)
				}
				prompt, err := session.GetPrompt(ctx, "pipeline-start", map[string]string{"load": "implementation_plan"})
				if err != nil || len(prompt.Messages) != 1 || prompt.Messages[0].Role != "user" {
					t.Fatalf("FAIL prompt %+v: %v", prompt, err)
				}
				text, err := prompt.Messages[0].Content.AsTextContent()
				if err != nil || !strings.Contains(text.Text, `"implementation_plan"`) {
					t.Errorf("FAIL prompt text %q: %v", text.Text, err)
				}
				if _, err := session.GetPrompt(ctx, "pipeline-start", nil); err == nil {
					t.Error("FAIL prompt without its required argument succeeded")
				}
			})
		})
	}
}

// GC01: a library client meeting the legacy downstream's non-conforming
// schema delivers it exactly as sent with one diagnostic, and a library
// server never re-serves it unpatched: the raw schema is a registration error.
func TestConsumerMagicToolsForeignSchema(t *testing.T) {
	ctx := deadline(t)
	seen := &diagnostics{}
	cmd := exec.Command(legacyPeerBinary(t), "-mode", "magic-downstream")
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	handle, err := transport.Command(cmd, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := newClient(t, &mcp.ClientOptions{Diagnostics: seen.record}).Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect legacy downstream: %v\n%s", err, stderr)
	}
	t.Cleanup(func() { _ = session.Close() })
	listed := tools(t, ctx, session)
	schema := wire(t, listed["raw_schema"].InputSchema)
	if !sameJSON(t, schema, []byte(foreignSchema)) {
		t.Errorf("FAIL schema not delivered as sent:\n got %s\nwant %s", schema, foreignSchema)
	}
	if flagged := seen.flagged(); !slices.Equal(flagged, []string{"raw_schema"}) {
		t.Errorf("FAIL foreign-schema diagnostics %v, want [raw_schema]", flagged)
	}
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "proxy", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	passthrough := func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
		return nil, nil, nil
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "legacy.raw_schema", InputSchema: json.RawMessage(schema)}, passthrough)
	if !errors.Is(err, mcp.ErrRegistration) {
		t.Errorf("FAIL non-conforming schema registered unpatched: %v", err)
	}
	normalized, err := normalizeSchema(schema)
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "legacy.raw_schema", InputSchema: json.RawMessage(normalized)}, passthrough); err != nil {
		t.Errorf("FAIL normalized schema rejected: %v", err)
	}
}

// FA15: the proxy's health check probes each downstream in its own era; a
// dead downstream reports down while the other stays ok.
func TestConsumerMagicToolsProbeDown(t *testing.T) {
	ctx := deadline(t)
	proxy, err := newMagicProxy(ctx, legacyPeerBinary(t), startupBudget(ctx))
	if err != nil {
		t.Fatalf("FAIL build proxy: %v", err)
	}
	t.Cleanup(proxy.close)
	session := attach(t, "memory", proxy.server, newClient(t, nil))
	legacy := proxy.find("legacy")
	if err := legacy.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := legacy.session.Wait(ctx); err == nil {
		t.Log("legacy downstream session ended without an error")
	}
	result := call(t, ctx, session, "get_health_report", nil)
	if isError(result) || !sameJSON(t, structured(t, result), []byte(`{"servers":{"native":"ok","legacy":"down"},"foreign_schema":["legacy.raw_schema"]}`)) {
		t.Errorf("FAIL health after a downstream died: %s", wire(t, result))
	}
}

// 0036 X6: magictools' stdio shape. The process has moved os.Stdout and serves
// over the streams it kept; the handshake starts the boot once, and the boot
// ends by telling the client to re-read the tool list, without changing it.
func TestConsumerMagicToolsSessionHooks(t *testing.T) {
	ctx := deadline(t)
	pipe := func() (*os.File, *os.File) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = writer.Close()
			_ = reader.Close()
		})
		return reader, writer
	}
	realStdin, client := pipe()
	replies, realStdout := pipe()
	stray, moved := pipe()
	previous := os.Stdout
	os.Stdout = moved
	t.Cleanup(func() { os.Stdout = previous })

	var boot sync.Once
	var server *mcp.Server
	server, err := mcp.NewServer(&mcp.ServerOptions{
		Implementation: &p.Implementation{Name: "magictools", Version: "1"},
		Initialized: func(context.Context, *mcp.ServerSession) {
			boot.Do(func() { go server.NotifyToolsChanged() })
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "sync_servers", Description: "one of the proxy's own tools"},
		func(context.Context, *mcp.ToolRequest, struct{}) (*p.CallToolResult, any, error) {
			return mcp.TextResult("ok"), nil, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.StdioStreams(realStdin, realStdout, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL X6 connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	lines := func(file *os.File) <-chan string {
		out := make(chan string, 16)
		go func() {
			defer close(out)
			for scanner := bufio.NewScanner(file); scanner.Scan(); {
				select {
				case out <- scanner.Text():
				case <-ctx.Done():
					return
				}
			}
		}()
		return out
	}
	frames, strays := lines(replies), lines(stray)
	send := func(line string) {
		if _, err := io.WriteString(client, line+"\n"); err != nil {
			t.Fatalf("FAIL X6 write: %v", err)
		}
	}
	await := func(what, want string) {
		for {
			select {
			case line, open := <-frames:
				if !open {
					t.Fatalf("FAIL X6 the stream ended before %s", what)
				}
				if strings.Contains(line, want) {
					return
				}
			case line := <-strays:
				t.Fatalf("FAIL X6 a frame went to the moved os.Stdout: %s", line)
			case <-ctx.Done():
				t.Fatalf("FAIL X6 %s never arrived", what)
			}
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`)
	await("the initialize reply", `"id":1`)
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	await("notifications/tools/list_changed", `"notifications/tools/list_changed"`)
}
