// Package diagnostics keeps a bounded, redacted copy of a server's own logs and
// serves it through the fleet's get_internal_logs tool.
//
// It replaces mcplib's LogBuffer, RegisterDiagnosticTool and
// UniversalBaseInput. A Buffer is an io.Writer for the server's log handler:
//
//	logs, err := diagnostics.NewBuffer(diagnostics.BufferOptions{})
//	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(os.Stderr, logs), nil))
//	err = diagnostics.RegisterTool(server, logs, "duckduckgo", nil)
//
// Every bound is explicit: retained bytes, retained lines, the length of one
// line, and the size of one tool result.
package diagnostics

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"
)

// Default bounds of a Buffer.
const (
	DefaultMaxBytes     = 2 << 20
	DefaultMaxLines     = 20000
	DefaultMaxLineBytes = 64 << 10

	// minLineBytes leaves room for a line's truncation marker.
	minLineBytes = 64
)

// TruncatedMarker is the first line of a Buffer's contents once older lines
// have been dropped to stay within its bounds.
const TruncatedMarker = "[TRUNCATED]"

// BufferOptions bound a Buffer. A zero field selects its default; a negative
// field is rejected.
type BufferOptions struct {
	// MaxBytes bounds the retained complete lines, newlines included.
	MaxBytes int
	// MaxLines bounds the number of retained complete lines.
	MaxLines int
	// MaxLineBytes bounds one stored line, marker included; it must be at
	// least 64 and below MaxBytes.
	MaxLineBytes int
	// Redact rewrites each complete line before it is stored, and the
	// unterminated tail whenever it is read. Nil selects Redact.
	Redact func([]byte) []byte
}

func (o BufferOptions) resolved() (BufferOptions, error) {
	if o.MaxBytes < 0 || o.MaxLines < 0 || o.MaxLineBytes < 0 {
		return o, errors.New("diagnostics: buffer bounds must not be negative")
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MaxLines == 0 {
		o.MaxLines = DefaultMaxLines
	}
	if o.MaxLineBytes == 0 {
		o.MaxLineBytes = min(DefaultMaxLineBytes, o.MaxBytes-1)
	}
	// A stored line and its newline must fit within MaxBytes.
	if o.MaxLineBytes < minLineBytes || o.MaxLineBytes >= o.MaxBytes {
		return o, fmt.Errorf("diagnostics: MaxLineBytes must be at least %d and below MaxBytes", minLineBytes)
	}
	if o.Redact == nil {
		o.Redact = Redact
	}
	return o, nil
}

// Buffer is a concurrency-safe, bounded, redacting log buffer. Its zero value
// is ready to use with the default bounds and redactor.
type Buffer struct {
	mu        sync.Mutex
	options   BufferOptions
	ready     bool
	lines     []string // retained lines from index head, oldest first
	head      int
	size      int // bytes of retained lines, one newline each
	pending   []byte
	overflow  int // bytes of the unterminated line beyond the bound
	truncated bool
}

// NewBuffer returns a Buffer with validated options.
func NewBuffer(options BufferOptions) (*Buffer, error) {
	resolved, err := options.resolved()
	if err != nil {
		return nil, err
	}
	return &Buffer{options: resolved, ready: true}, nil
}

func (b *Buffer) init() {
	if !b.ready {
		// The zero options always resolve.
		b.options, _ = BufferOptions{}.resolved()
		b.ready = true
	}
}

// Write stores p's complete lines and keeps an unterminated tail for the next
// write. It never fails: it always returns len(p), nil, so a log handler is
// never blocked or broken by its diagnostic copy.
func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.init()
	written := len(p)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			b.appendPending(p)
			break
		}
		b.appendPending(p[:end])
		b.commit()
		p = p[end+1:]
	}
	return written, nil
}

func (b *Buffer) appendPending(chunk []byte) {
	room := b.options.MaxLineBytes - len(b.pending)
	if len(chunk) > room {
		b.overflow += len(chunk) - room
		chunk = chunk[:room]
	}
	b.pending = append(b.pending, chunk...)
}

// bounded cuts a line to the bound on a rune boundary, with a marker counting
// what was cut.
func (b *Buffer) bounded(line []byte, cut int) string {
	if cut == 0 && len(line) <= b.options.MaxLineBytes {
		return string(line)
	}
	// The final count is at most cut+len(line), so this marker is the longest.
	keep := max(b.options.MaxLineBytes-len(truncation(cut+len(line))), 0)
	if keep < len(line) {
		for keep > 0 && !utf8.RuneStart(line[keep]) {
			keep--
		}
		cut += len(line) - keep
		line = line[:keep]
	}
	return strings.ToValidUTF8(string(line), "") + truncation(cut)
}

func truncation(cut int) string {
	return fmt.Sprintf(" …[truncated %d bytes]", cut)
}

func (b *Buffer) commit() {
	line := b.bounded(b.options.Redact(bytes.TrimSuffix(b.pending, []byte{'\r'})), b.overflow)
	b.pending = b.pending[:0]
	b.overflow = 0
	b.lines = append(b.lines, line)
	b.size += len(line) + 1
	for len(b.lines)-b.head > b.options.MaxLines || b.size > b.options.MaxBytes {
		b.size -= len(b.lines[b.head]) + 1
		b.lines[b.head] = ""
		b.head++
		b.truncated = true
	}
	if b.head > len(b.lines)/2 {
		b.lines = append(b.lines[:0:0], b.lines[b.head:]...)
		b.head = 0
	}
}

// snapshot returns the retained lines, the truncation marker first when lines
// were dropped, and the redacted unterminated tail last when there is one.
func (b *Buffer) snapshot() (lines []string, partial bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.init()
	if b.truncated {
		lines = append(lines, TruncatedMarker)
	}
	lines = append(lines, b.lines[b.head:]...)
	if len(b.pending) != 0 || b.overflow != 0 {
		tail := b.options.Redact(bytes.Clone(b.pending))
		lines = append(lines, b.bounded(tail, b.overflow))
		partial = true
	}
	return lines, partial
}

// String returns the buffer's contents: one line per retained line, each
// ending in a newline, after TruncatedMarker when lines were dropped, and then
// the redacted unterminated tail without a newline.
func (b *Buffer) String() string {
	lines, partial := b.snapshot()
	if len(lines) == 0 {
		return ""
	}
	text := strings.Join(lines, "\n")
	if !partial {
		text += "\n"
	}
	return text
}
