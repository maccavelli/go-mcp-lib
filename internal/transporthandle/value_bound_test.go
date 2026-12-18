package transporthandle

import (
	"errors"
	"strings"
	"testing"
)

func TestInboundValueBound(t *testing.T) {
	frame := 16 << 20
	bounds, err := resolveLimits(Limits{FrameBytes: &frame})
	if err != nil {
		t.Fatal(err)
	}
	body := []byte("[" + strings.Repeat("0,", 2_097_152) + "0]")
	err = bounds.raw(body)
	if err == nil || !errors.Is(err, ErrLimit) {
		t.Errorf("FAIL inbound-value-bound: want ErrLimit, got %v", err)
	}
}
