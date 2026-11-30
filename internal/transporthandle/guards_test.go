package transporthandle

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const validRequest = `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
const validResponse = `{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","supportedVersions":["2026-07-28"]}}`

func defaults(t *testing.T) limits {
	t.Helper()
	result, err := resolveLimits(Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestG08PredecodeGuards(t *testing.T) {
	valid := []byte(validResponse)
	broken := map[string][]byte{
		"duplicate":         []byte(strings.Replace(validResponse, `"id":1`, `"id":1,"id":2`, 1)),
		"escaped-duplicate": []byte(strings.Replace(validResponse, `"id":1`, `"id":1,"\u0069d":2`, 1)),
		"utf8":              bytes.Replace(valid, []byte("complete"), []byte{'c', 0xff}, 1),
		"surrogate":         []byte(strings.Replace(validResponse, "complete", `\ud800`, 1)),
		"trailing":          append(bytes.Clone(valid), []byte(` {}`)...),
		"shape":             []byte(`{"jsonrpc":"2.0","id":1,"result":null}`),
	}
	for _, sse := range []bool{false, true} {
		for name, body := range broken {
			t.Run(name+map[bool]string{false: "/stdio", true: "/sse"}[sse], func(t *testing.T) {
				frame := append(bytes.Clone(body), '\n')
				if sse {
					frame = append(append([]byte("event:  message  \nid: earlier\ndata: "), body...), []byte("\n\n")...)
				}
				failure := NewFailure()
				reader := newFrameReader(context.Background(), io.NopCloser(bytes.NewReader(frame)), defaults(t), failure, sse, false)
				one := make([]byte, 1)
				if n, err := reader.Read(one); n != 0 || err == nil {
					t.Errorf("FAIL invalid bytes exposed: n=%d err=%v", n, err)
				} else {
					t.Log("CONTROL", err)
				}
			})
		}
	}
	for _, separator := range []string{"\n", "\r\n", "\r"} {
		frame := strings.Join([]string{": keepalive", "id: before", "retry: 3", "event: message", "data: " + validResponse, "", ""}, separator)
		reader := newFrameReader(context.Background(), io.NopCloser(strings.NewReader(frame)), defaults(t), NewFailure(), true, false)
		if body, err := io.ReadAll(reader); err != nil || !bytes.Contains(body, valid) {
			t.Errorf("FAIL valid SSE framing %q: %v", separator, err)
		}
	}
	partial := newFrameReader(context.Background(), io.NopCloser(strings.NewReader(validResponse)), defaults(t), NewFailure(), false, false)
	if _, err := io.ReadAll(partial); !errors.Is(err, ErrInterrupted) {
		t.Errorf("FAIL incomplete stdio frame accepted: %v", err)
	}
}

func TestG12ModernOnly(t *testing.T) {
	if _, err := defaults(t).message([]byte(validRequest)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"initialize":       strings.Replace(validRequest, "server/discover", "initialize", 1),
		"wrong-revision":   strings.Replace(validRequest, "2026-07-28", "2025-11-25", 1),
		"missing-revision": strings.Replace(validRequest, `"io.modelcontextprotocol/protocolVersion":"2026-07-28",`, "", 1),
		"downgrade":        strings.Replace(validResponse, "2026-07-28", "2025-11-25", 1),
		"legacy-result":    strings.Replace(validResponse, `"resultType":"complete",`, "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := defaults(t).message([]byte(body)); err == nil {
				t.Error("FAIL legacy or downgrade accepted")
			} else {
				t.Log("CONTROL", err)
			}
		})
	}
}

type closeCounter struct{ calls atomic.Int32 }

func (c *closeCounter) Close() error { c.calls.Add(1); return nil }

func TestFailureAttachmentAndConcurrency(t *testing.T) {
	for _, before := range []bool{false, true} {
		f := NewFailure()
		closer := &closeCounter{}
		first := rejection("first")
		if before {
			if got := f.Fail(first); got != first {
				t.Errorf("FAIL initial retained cause: %v", got)
			}
		}
		f.Attach(closer)
		var group sync.WaitGroup
		for range 20 {
			group.Go(func() {
				if got := f.Fail(first); got != first || f.Err() != first {
					t.Errorf("FAIL concurrent retained cause: %v", got)
				}
			})
		}
		group.Wait()
		if f.Err() != first || closer.calls.Load() != 1 {
			t.Errorf("FAIL first cause/close: %v %d", f.Err(), closer.calls.Load())
		}
		select {
		case <-f.Done():
		default:
			t.Error("FAIL failure not observable")
		}
	}
}

func TestTransportLimits(t *testing.T) {
	for _, size := range []int{1, 4 << 20, 16 << 20, 64 << 20} {
		options := Limits{FrameBytes: &size, AllowLargeFrames: size > 16<<20}
		if _, err := resolveLimits(options); err != nil {
			t.Errorf("FAIL valid frame limit %d: %v", size, err)
		}
	}
	for _, size := range []int{1, 4 << 20, 8 << 20, 16 << 20} {
		options := Limits{EventBytes: &size, AllowLargeEvents: size > 8<<20}
		if _, err := resolveLimits(options); err != nil {
			t.Errorf("FAIL valid event limit %d: %v", size, err)
		}
	}
	for _, options := range []Limits{{FrameBytes: new(int)}, {FrameBytes: integer(-1)}, {FrameBytes: integer(64<<20 + 1), AllowLargeFrames: true}, {FrameBytes: integer(16<<20 + 1)}, {EventBytes: integer(16<<20 + 1), AllowLargeEvents: true}, {EventBytes: integer(8<<20 + 1)}, {Depth: integer(257)}} {
		if _, err := resolveLimits(options); err == nil {
			t.Error("FAIL invalid explicit limit accepted")
		}
	}
	for _, size := range []int{128, 512} {
		bounds := defaults(t)
		bounds.frame = size
		body := []byte(validResponse)
		if len(body) > size {
			t.Fatal("fixture too large")
		}
		body = append(body, bytes.Repeat([]byte{' '}, size-len(body))...)
		if _, err := bounds.message(body); err != nil {
			t.Errorf("FAIL exact bound: %v", err)
		}
		if _, err := bounds.message(append(body, ' ')); err == nil {
			t.Error("FAIL oversize frame accepted")
		}
	}
}

func integer(value int) *int { return &value }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTerminalSSEStopsRetries(t *testing.T) {
	failure := NewFailure()
	closed := &closeCounter{}
	failure.Attach(closed)
	var requests atomic.Int32
	parent := roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("id: one\n\ndata: {\"id\":1,\"id\":2}\n\n"))}, nil
	})
	checked := &checkedRoundTripper{next: parent, limits: defaults(t), failure: failure}
	request, _ := http.NewRequestWithContext(context.Background(), "POST", "https://example.invalid/mcp", strings.NewReader(validRequest))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "server/discover")
	response, err := checked.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadAll(response.Body); err == nil {
		t.Error("FAIL corrupt SSE accepted")
	}
	if _, err = checked.RoundTrip(request); err == nil {
		t.Error("FAIL terminal connection retried")
	}
	if requests.Load() != 1 || closed.calls.Load() != 1 {
		t.Errorf("FAIL request/close counts: %d/%d", requests.Load(), closed.calls.Load())
	}
}
