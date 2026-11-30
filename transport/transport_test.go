package transport_test

import (
	"os/exec"
	"reflect"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func TestOpaqueHandles(t *testing.T) {
	a, b := transport.InMemory()
	for _, handle := range []mcp.Transport{a, b, transport.Stdio()} {
		if reflect.ValueOf(handle).IsZero() {
			t.Error("FAIL transport constructor returned zero handle")
		}
	}
	command, err := transport.Command(exec.Command("mcp-server"), &transport.Limits{})
	if err != nil || reflect.ValueOf(command).IsZero() {
		t.Errorf("FAIL Command returned %v, %v", command, err)
	}
	zero := 0
	if _, err := transport.Command(exec.Command("mcp-server"), &transport.Limits{FrameBytes: &zero}); err == nil {
		t.Error("FAIL Command accepted an invalid explicit limit")
	}
	typ := reflect.TypeFor[transport.Handle]()
	if typ.NumMethod() != 0 {
		t.Error("FAIL transport handle exposes extraction methods")
	}
	for index := 0; index < typ.NumField(); index++ {
		if typ.Field(index).IsExported() {
			t.Error("FAIL transport exposes SDK fields")
		}
	}
}
