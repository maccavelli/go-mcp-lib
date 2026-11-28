package transporthandle

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"testing"
)

func TestInternalTransportOwnership(t *testing.T) {
	var zero Handle
	if Unwrap(zero) != nil {
		t.Error("FAIL zero handle owns a connection")
	}
	a, _ := sdk.NewInMemoryTransports()
	if Unwrap(New(a)) != a {
		t.Error("FAIL original SDK transport replaced")
	}
	handle := New(a)
	copy := handle
	if Claim(handle) != a || Claim(copy) != nil {
		t.Error("FAIL copied handle reused a consumed transport")
	}
}
