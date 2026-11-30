package diagnostics_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/fleet/diagnostics"
)

func newBuffer(t *testing.T, options diagnostics.BufferOptions) *diagnostics.Buffer {
	t.Helper()
	buffer, err := diagnostics.NewBuffer(options)
	if err != nil {
		t.Fatal(err)
	}
	return buffer
}

// retained returns the stored lines without the truncation marker.
func retained(buffer *diagnostics.Buffer) (lines []string, truncated bool) {
	text := buffer.String()
	if rest, ok := strings.CutPrefix(text, diagnostics.TruncatedMarker+"\n"); ok {
		text, truncated = rest, true
	}
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil, truncated
	}
	return strings.Split(text, "\n"), truncated
}

func TestBufferConcurrentWrites(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{})
	var group sync.WaitGroup
	for writer := range 16 {
		group.Go(func() {
			for line := range 200 {
				body := fmt.Appendf(nil, "writer=%d line=%d\n", writer, line)
				if n, err := buffer.Write(body); n != len(body) || err != nil {
					t.Errorf("FAIL write returned %d, %v", n, err)
				}
			}
		})
	}
	group.Wait()
	lines, truncated := retained(buffer)
	if len(lines) != 16*200 || truncated {
		t.Errorf("FAIL lost or truncated lines: %d truncated=%v", len(lines), truncated)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "writer=") {
			t.Fatalf("FAIL torn line %q", line)
		}
	}
}

func TestBufferByteBound(t *testing.T) {
	const maxBytes = 4096
	buffer := newBuffer(t, diagnostics.BufferOptions{MaxBytes: maxBytes, MaxLineBytes: 256})
	for line := range 1000 {
		if _, err := fmt.Fprintf(buffer, "line %04d %s\n", line, strings.Repeat("x", 40)); err != nil {
			t.Fatal(err)
		}
	}
	lines, truncated := retained(buffer)
	size := 0
	for _, line := range lines {
		size += len(line) + 1
	}
	if size > maxBytes {
		t.Errorf("FAIL retained %d bytes above the %d bound", size, maxBytes)
	}
	if !truncated {
		t.Error("FAIL dropped lines are not marked")
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[len(lines)-1], "line 0999 ") {
		t.Errorf("FAIL newest line not retained: %q", lines[len(lines)-1:])
	}
	if strings.HasPrefix(lines[0], "line 0000 ") {
		t.Error("FAIL oldest line retained past the bound")
	}
}

func TestBufferLineBound(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{MaxLines: 10})
	for line := range 25 {
		if _, err := fmt.Fprintf(buffer, "l%d\n", line); err != nil {
			t.Fatal(err)
		}
	}
	lines, truncated := retained(buffer)
	if len(lines) != 10 || !truncated || lines[0] != "l15" || lines[9] != "l24" {
		t.Errorf("FAIL line bound: %q truncated=%v", lines, truncated)
	}
}

func TestBufferLongLine(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{MaxLineBytes: 128})
	long := strings.Repeat("é", 500) // multi-byte, so cuts must keep valid UTF-8
	if _, err := buffer.Write([]byte(long + "\nnext\n")); err != nil {
		t.Fatal(err)
	}
	// An unterminated partial longer than the bound is cut as it arrives.
	for range 100 {
		if _, err := buffer.Write([]byte(strings.Repeat("z", 64))); err != nil {
			t.Fatal(err)
		}
	}
	text := buffer.String()
	lines := strings.Split(text, "\n")
	if len(lines) != 3 || lines[1] != "next" {
		t.Fatalf("FAIL long-line layout %q", lines)
	}
	for _, line := range []string{lines[0], lines[2]} {
		if len(line) > 128 || !strings.Contains(line, "[truncated") {
			t.Errorf("FAIL line of %d bytes not cut to the bound with a marker: %q", len(line), line)
		}
		if strings.ToValidUTF8(line, "?") != line {
			t.Errorf("FAIL cut produced invalid UTF-8: %q", line)
		}
	}
}

func TestBufferPartialLine(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{})
	for _, part := range []string{"first ", "half", "\nsecond", " partial"} {
		if _, err := buffer.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if got := buffer.String(); got != "first half\nsecond partial" {
		t.Errorf("FAIL partial lines: %q", got)
	}
	if _, err := buffer.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	if got := buffer.String(); got != "first half\nsecond partial\n" {
		t.Errorf("FAIL completed line: %q", got)
	}
}

func TestBufferRedaction(t *testing.T) {
	buffer := newBuffer(t, diagnostics.BufferOptions{})
	secrets := []string{
		"password=hunter2hunter2",
		"Authorization: Bearer abcdefghijklmnop",
		"token AKIAABCDEFGHIJKLMNOP seen",
		"dsn postgres://user:pa55word@db/x",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl",
	}
	// A secret split across writes is redacted once its line completes.
	if _, err := buffer.Write([]byte("api_key=sk_live_")); err != nil {
		t.Fatal(err)
	}
	if _, err := buffer.Write([]byte("0123456789abcdefghij\n")); err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if _, err := buffer.Write([]byte(secret + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := buffer.Write([]byte("pending secret=abcdefgh")); err != nil {
		t.Fatal(err)
	}
	text := buffer.String()
	for _, leaked := range []string{"hunter2", "abcdefghijklmnop", "AKIAABCDEFGHIJKLMNOP", "pa55word", "c2lnbmF0dXJl", "0123456789abcdefghij", "abcdefgh"} {
		if strings.Contains(text, leaked) {
			t.Errorf("FAIL secret %q retained: %q", leaked, text)
		}
	}
	if strings.Count(text, "[REDACTED]") < len(secrets)+2 {
		t.Errorf("FAIL redaction markers missing: %q", text)
	}
	plain := newBuffer(t, diagnostics.BufferOptions{Redact: func(line []byte) []byte { return line }})
	if _, err := plain.Write([]byte("password=visible\n")); err != nil {
		t.Fatal(err)
	}
	if plain.String() != "password=visible\n" {
		t.Errorf("FAIL custom redactor not used: %q", plain.String())
	}
}

func TestRedactLeavesCleanLines(t *testing.T) {
	for _, clean := range []string{"", "level=INFO msg=started port=8080", "typeof value", "tokenizer ready"} {
		if got := string(diagnostics.Redact([]byte(clean))); got != clean {
			t.Errorf("FAIL clean line changed: %q -> %q", clean, got)
		}
	}
}

func TestBufferOptions(t *testing.T) {
	for name, options := range map[string]diagnostics.BufferOptions{
		"negative-bytes":     {MaxBytes: -1},
		"negative-lines":     {MaxLines: -1},
		"negative-line-size": {MaxLineBytes: -1},
		"tiny-line":          {MaxLineBytes: 16},
		"line-above-total":   {MaxBytes: 1024, MaxLineBytes: 2048},
	} {
		if _, err := diagnostics.NewBuffer(options); err == nil {
			t.Errorf("FAIL %s accepted", name)
		}
	}
	var zero diagnostics.Buffer
	if _, err := zero.Write([]byte("password=hunter2hunter2\n")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(zero.String(), "hunter2") {
		t.Errorf("FAIL zero-value buffer skipped default redaction: %q", zero.String())
	}
}
