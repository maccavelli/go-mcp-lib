// Command client is the client under test for the official MCP runner's
// client leg. The runner starts it once per scenario with the server URL as the
// last argument, the scenario in MCP_CONFORMANCE_SCENARIO and scenario data in
// MCP_CONFORMANCE_CONTEXT. Every request goes through the library client
// (mcp.Client over transport.HTTPClient); the command only chooses which
// owned calls a scenario expects. It exits non-zero when a call fails.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/maccavelli/go-mcp-lib/internal/conformance/fixture"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func main() {
	// The runner bounds the process and kills it on timeout.
	os.Exit(run(context.Background(), os.Getenv("MCP_CONFORMANCE_SCENARIO"), os.Getenv("MCP_CONFORMANCE_CONTEXT"), os.Args[1:], os.Stderr))
}

// adapter holds one scenario's library session and its input answers.
type adapter struct {
	session *mcp.ClientSession
	// during runs once inside the first elicitation round, while that MRTR
	// request is still open (sep-2322-client-request-state isolation).
	during func(context.Context) error
	once   sync.Once
}

// answer fulfils input requests the way the runner's scenarios expect.
func (a *adapter) answer(ctx context.Context, request *p.InputRequest) (*p.InputResponse, error) {
	method, _, err := fixture.InputMethod(request)
	if err != nil {
		return nil, err
	}
	switch method {
	case "elicitation/create":
		var nested error
		a.once.Do(func() {
			if a.during != nil {
				nested = a.during(ctx)
			}
		})
		if nested != nil {
			return nil, nested
		}
		return fixture.Decode[p.InputResponse](`{"action":"accept","content":{"confirmed":true}}`)
	case "sampling/createMessage":
		return fixture.Decode[p.InputResponse](`{"role":"assistant","content":{"type":"text","text":"conformance"},"model":"conformance-client"}`)
	case "roots/list":
		return fixture.Decode[p.InputResponse](`{"roots":[]}`)
	}
	return nil, fmt.Errorf("unsupported input request %q", method)
}

// scenarioContext is the subset of MCP_CONFORMANCE_CONTEXT the adapter reads.
type scenarioContext struct {
	ToolCalls []struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"toolCalls"`
}

// run returns 2 for a usage error and 1 when a scenario's call fails; the
// runner retains stderr.
func run(ctx context.Context, scenario, contextJSON string, args []string, stderr io.Writer) int {
	if len(args) == 0 || scenario == "" {
		_, _ = fmt.Fprintln(stderr, "usage: MCP_CONFORMANCE_SCENARIO=<scenario> client <server-url>")
		return 2
	}
	var data scenarioContext
	if contextJSON != "" {
		if err := json.Unmarshal([]byte(contextJSON), &data); err != nil {
			_, _ = fmt.Fprintln(stderr, "conformance-client: context:", err)
			return 2
		}
	}
	a := &adapter{}
	if err := a.connect(ctx, args[len(args)-1]); err != nil {
		_, _ = fmt.Fprintln(stderr, "conformance-client: connect:", err)
		return 1
	}
	defer func() { _ = a.session.Close() }()
	if err := a.scenario(ctx, scenario, data); err != nil {
		_, _ = fmt.Fprintf(stderr, "conformance-client: %s: %v\n", scenario, err)
		return 1
	}
	return 0
}

func (a *adapter) connect(ctx context.Context, endpoint string) error {
	client, err := mcp.NewClient(&mcp.ClientOptions{
		Implementation: &p.Implementation{Name: "go-mcp-lib-conformance-client", Version: "0.0.0"},
		Elicitation:    a.answer, Sampling: a.answer, Roots: a.answer,
	})
	if err != nil {
		return err
	}
	handle, err := transport.HTTPClient(endpoint, nil)
	if err != nil {
		return err
	}
	a.session, err = client.Connect(ctx, handle)
	return err
}

func (a *adapter) scenario(ctx context.Context, name string, data scenarioContext) error {
	switch name {
	case "json-schema-ref-no-deref", "request-metadata":
		_, err := a.session.ListTools(ctx)
		return err
	case "json-schema-2020-12-preservation":
		return a.echoSchema(ctx)
	case "sep-2322-client-request-state":
		return a.requestState(ctx)
	case "http-standard-headers":
		return a.everyMethod(ctx)
	case "http-custom-headers":
		return a.contextCalls(ctx, data)
	case "http-invalid-tool-headers":
		return a.listedCalls(ctx)
	}
	// tools_call and every auth/* scenario: list, then call the first tool.
	tools, err := a.session.ListTools(ctx)
	if err != nil {
		return err
	}
	if len(tools.Tools) == 0 {
		return nil
	}
	_, err = a.session.CallTool(ctx, tools.Tools[0].Name, map[string]any{"a": 2, "b": 3})
	return err
}

// echoSchema calls json_schema_echo with the focal tool's inputSchema exactly
// as the library delivered it.
func (a *adapter) echoSchema(ctx context.Context) error {
	tools, err := a.session.ListTools(ctx)
	if err != nil {
		return err
	}
	for _, tool := range tools.Tools {
		if tool.Name == "json_schema_2020_12_tool" {
			_, err = a.session.CallTool(ctx, "json_schema_echo", map[string]any{"schema": tool.InputSchema})
			return err
		}
	}
	return errors.New("focal tool json_schema_2020_12_tool not advertised")
}

// requestState drives the three MRTR tools; an unrelated call is made while
// the first tool's input round is open.
func (a *adapter) requestState(ctx context.Context) error {
	if _, err := a.session.ListTools(ctx); err != nil {
		return err
	}
	a.during = func(ctx context.Context) error {
		_, err := a.session.CallTool(ctx, "test_mrtr_unrelated", map[string]any{})
		return err
	}
	for _, name := range []string{"test_mrtr_echo_state", "test_mrtr_no_state", "test_mrtr_no_result_type"} {
		if _, err := a.session.CallTool(ctx, name, map[string]any{}); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// everyMethod sends each standard request once so every Mcp-Method and
// Mcp-Name header is observed.
func (a *adapter) everyMethod(ctx context.Context) error {
	tools, err := a.session.ListTools(ctx)
	if err != nil {
		return err
	}
	if len(tools.Tools) > 0 {
		if _, err := a.session.CallTool(ctx, tools.Tools[0].Name, map[string]any{}); err != nil {
			return err
		}
	}
	resources, err := a.session.ListResources(ctx)
	if err != nil {
		return err
	}
	if len(resources.Resources) > 0 {
		if _, err := a.session.ReadResource(ctx, resources.Resources[0].URI); err != nil {
			return err
		}
	}
	prompts, err := a.session.ListPrompts(ctx)
	if err != nil {
		return err
	}
	if len(prompts.Prompts) > 0 {
		arguments := map[string]string{}
		for _, argument := range prompts.Prompts[0].Arguments {
			arguments[argument.Name] = "value"
		}
		if _, err := a.session.GetPrompt(ctx, prompts.Prompts[0].Name, arguments); err != nil {
			return err
		}
	}
	return nil
}

// contextCalls makes the tool calls the scenario context names.
func (a *adapter) contextCalls(ctx context.Context, data scenarioContext) error {
	if _, err := a.session.ListTools(ctx); err != nil {
		return err
	}
	for _, call := range data.ToolCalls {
		if _, err := a.session.CallTool(ctx, call.Name, call.Arguments); err != nil {
			return fmt.Errorf("%s: %w", call.Name, err)
		}
	}
	return nil
}

// listedCalls calls every tool the library delivered from tools/list; the
// library excludes tools whose x-mcp-header annotations are invalid.
func (a *adapter) listedCalls(ctx context.Context) error {
	tools, err := a.session.ListTools(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, tool := range tools.Tools {
		if _, err := a.session.CallTool(ctx, tool.Name, map[string]any{}); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", tool.Name, err))
		}
	}
	return errors.Join(failures...)
}
