package contracttest

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// phase2ChildEnv selects this file's own child role, so the Phase 3 child
// modes stay untouched: "exact" serves structuredContent that needs exact
// numbers.
const phase2ChildEnv = "GO_MCP_LIB_CONTRACT_PHASE2_CHILD"

const exactChildStructured = `{"big":9007199254740993,"dec":0.123456789012345678901234567890}`

func init() {
	if os.Getenv(phase2ChildEnv) != "" {
		if err := servePhase2Child(); err != nil {
			fmt.Fprintf(os.Stderr, "CHILD serve error: %v\n", err)
			os.Exit(2)
		}
		os.Exit(0)
	}
}

func servePhase2Child() error {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: implementation("phase2-child")})
	if err != nil {
		return err
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "exact", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.ToolRequest, jsontext.Value) (*p.CallToolResult, any, error) {
			var result p.CallToolResult
			body := `{"resultType":"complete","content":[],"structuredContent":` + exactChildStructured + `}`
			if err := result.UnmarshalJSONFrom(jsontext.NewDecoder(strings.NewReader(body))); err != nil {
				return nil, nil, err
			}
			return &result, nil, nil
		}); err != nil {
		return err
	}
	handle, err := transport.IO(os.Stdin, os.Stdout, nil)
	if err != nil {
		return err
	}
	return server.Run(context.Background(), handle)
}

func phase2Child(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), phase2ChildEnv+"="+mode)
	cmd.Stderr = newStderrHook()
	return cmd
}

// FA25 over transport.Command: a downstream child's structuredContent reaches
// the library client with its numbers exact.
func TestCommandStructuredContentExact(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	cmd := phase2Child(t, "exact")
	session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
	if err != nil {
		t.Fatalf("FAIL connect: %v; stderr:\n%s", err, cmd.Stderr)
	}
	defer func() { _ = session.Close() }()
	result, err := session.CallTool(ctx, "exact", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := result.StructuredContent.Get()
	if !ok || !strings.Contains(string(raw), "9007199254740993") || !strings.Contains(string(raw), "0.123456789012345678901234567890") {
		t.Errorf("FAIL structuredContent not exact over Command: %s", raw)
	}
}
