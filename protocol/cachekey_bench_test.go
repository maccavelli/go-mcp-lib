package protocol

import "testing"

// BenchmarkValidateBinding is one warm validateBinding call on a small body.
func BenchmarkValidateBinding(b *testing.B) {
	body := []byte(`{"type":"text","text":"hello"}`)
	pointer := "#/$defs/TextContent"
	if err := validateBinding(pointer, body); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := validateBinding(pointer, body); err != nil {
			b.Fatal(err)
		}
	}
}
