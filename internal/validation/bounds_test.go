package validation

import "testing"

func TestMessageBoundsKeepDefaults(t *testing.T) {
	first := MessageBounds()
	second := MessageBounds()
	if first.MaxFrameBytes != 64<<20 || first.MaxDepth != 64 || first.MaxTokenBytes != 256 || first.MaxExponent != 1024 {
		t.Errorf("FAIL defaults: frame %d depth %d token %d exponent %d", first.MaxFrameBytes, first.MaxDepth, first.MaxTokenBytes, first.MaxExponent)
	}
	first.MaxFrameBytes = 1
	if second.MaxFrameBytes != 64<<20 {
		t.Errorf("FAIL fresh: a later call saw a mutated bound")
	}
}
