//go:build darwin || linux

package transporthandle

import (
	"context"
	"errors"
	"os"
	"testing"
)

// 0036 MADR ST7 (flag leg): after the session over StdioStreams ends, the
// output's O_NONBLOCK bit is the value it had before Connect, and the owned
// input is closed.
func TestStdioStreamsOutputFlagRestored(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []*os.File{inW, outR, outW} {
		t.Cleanup(func() { closeNativeTestFile(t, file) })
	}
	prepareNativeDescriptor(t, outW)
	before := nativeDescriptorState(t, outW)
	handle, err := StdioStreams(inR, outW, Limits{})
	if err != nil {
		_ = inR.Close()
		t.Fatalf("FAIL ST7 StdioStreams: %v", err)
	}
	connection, err := Unwrap(handle).Connect(context.Background())
	if err != nil {
		_ = inR.Close()
		t.Fatalf("FAIL ST7 connect: %v", err)
	}
	if during := nativeDescriptorState(t, outW); during == before {
		t.Errorf("FAIL ST7 the output's flags did not change while connected (%d); the leg proves nothing", during)
	}
	if err := connection.Close(); err != nil {
		t.Errorf("FAIL ST7 close: %v", err)
	}
	if after := nativeDescriptorState(t, outW); after != before {
		t.Errorf("FAIL ST7 the output's flags are %d after close, %d before Connect", after, before)
	}
	if err := inR.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("FAIL ST7 the input was not closed: %v", err)
	}
}
