package mcp_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// markerFrameLimit is small enough that the private FA25 marker is a visible
// share of a tools/call frame.
const markerFrameLimit = 4096

// sentFrames records the length of every tools/call frame that actually left
// the client, after the guarded transport stripped its private marker.
type sentFrames struct {
	mu      sync.Mutex
	lengths []int
}

func (s *sentFrames) observe(frame []byte) {
	if !bytes.Contains(frame, []byte(`"tools/call"`)) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lengths = append(s.lengths, len(bytes.TrimSuffix(frame, []byte("\n"))))
}

func (s *sentFrames) last(t *testing.T) int {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.lengths) == 0 {
		t.Fatal("FAIL no tools/call frame was sent")
	}
	return s.lengths[len(s.lengths)-1]
}

func (s *sentFrames) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lengths)
}

type recordingWriter struct {
	io.WriteCloser
	sent *sentFrames
}

func (w recordingWriter) Write(frame []byte) (int, error) {
	w.sent.observe(frame)
	return w.WriteCloser.Write(frame)
}

type recordingTransport struct{ sent *sentFrames }

func (r recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		_ = request.Body.Close()
		r.sent.observe(body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	return http.DefaultTransport.RoundTrip(request)
}

// N1 (0016 cross-phase review): the frame limit applies to the frame actually
// sent, after the FA25 marker is stripped. A request exactly at FrameBytes once
// stripped succeeds; one byte more fails that request only.
func TestFrameLimitAfterMarkerStrip(t *testing.T) {
	limit := markerFrameLimit
	limits := transport.Limits{FrameBytes: &limit}
	connect := map[string]func(t *testing.T, sent *sentFrames) *mcp.ClientSession{
		"stream": func(t *testing.T, sent *sentFrames) *mcp.ClientSession {
			toServer, fromClient := io.Pipe()
			toClient, fromServer := io.Pipe()
			serverEnd, err := transport.IO(toServer, fromServer, nil)
			if err != nil {
				t.Fatal(err)
			}
			clientEnd, err := transport.IO(toClient, recordingWriter{fromClient, sent}, &limits)
			if err != nil {
				t.Fatal(err)
			}
			client, _ := connectEnds(t, oversizeServer(t, nil), nil, serverEnd, clientEnd)
			return client
		},
		"http": func(t *testing.T, sent *sentFrames) *mcp.ClientSession {
			return httpPair(t, oversizeServer(t, nil), nil,
				&transport.HTTPClientOptions{Client: &http.Client{Transport: recordingTransport{sent}}, Limits: limits}, nil)
		},
	}
	for name, open := range connect {
		t.Run(name, func(t *testing.T) {
			sent := &sentFrames{}
			client := open(t, sent)
			ctx := consumerDeadline(t)
			call := func(pad int) error {
				_, err := client.CallTool(ctx, "small", map[string]any{"pad": strings.Repeat("x", pad)})
				return err
			}
			const probe = 100
			if err := call(probe); err != nil {
				t.Fatalf("FAIL measuring call: %v", err)
			}
			exact := probe + limit - sent.last(t)
			if err := call(exact); err != nil {
				t.Errorf("FAIL request at FrameBytes after the marker was stripped: %v", err)
			} else if got := sent.last(t); got != limit {
				t.Fatalf("FAIL fixture: sent frame is %d bytes, want exactly %d", got, limit)
			}
			before := sent.count()
			if err := call(exact + 1); !errors.Is(err, mcp.ErrResourceLimit) {
				t.Errorf("FAIL request one byte over FrameBytes after stripping: want ErrResourceLimit, got %v", err)
			}
			if sent.count() != before {
				t.Error("FAIL a frame over FrameBytes left the client")
			}
			expectSurvives(t, ctx, client)
		})
	}
}
