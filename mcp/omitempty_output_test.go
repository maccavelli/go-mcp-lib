package mcp

import (
	"context"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

type legacyOmitOut struct {
	Count int    `json:"count,omitempty"`
	Flag  bool   `json:"flag,omitempty"`
	Name  string `json:"name,omitempty"`
	Kept  int    `json:"kept"`
}

type zeroOmitOut struct {
	Count int  `json:"count,omitzero"`
	Flag  bool `json:"flag,omitzero"`
	Kept  int  `json:"kept"`
}

// TestToolOutputOmitEmptyKeepsV1Meaning pins the documented encoding: the
// omitempty tag drops zero numbers and bools as in encoding/json v1, and
// omitzero keeps the v2 meaning.
func TestToolOutputOmitEmptyKeepsV1Meaning(t *testing.T) {
	server := newTestServer(t)
	legacy := func(context.Context, *ToolRequest, struct{}) (*mcplib.CallToolResult, legacyOmitOut, error) {
		return nil, legacyOmitOut{}, nil
	}
	zero := func(context.Context, *ToolRequest, struct{}) (*mcplib.CallToolResult, zeroOmitOut, error) {
		return nil, zeroOmitOut{}, nil
	}
	if err := AddTool(server, &ToolRegistration{Name: "legacy"}, legacy); err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "zero"}, zero); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)
	for name, want := range map[string]string{"legacy": `{"kept":0}`, "zero": `{"kept":0}`} {
		result, err := pair.client.CallTool(ctx, name, nil)
		if err != nil {
			t.Fatalf("FAIL %s call: %v", name, err)
		}
		if got := toolStructured(t, result); got != want {
			t.Errorf("FAIL %s structuredContent = %s, want %s", name, got, want)
		}
	}
}
