package transporthandle

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// The backoff before a legacy GET stream reopen (FA37): 100 ms base doubling
// per consecutive failure to a 5 s cap; a server's SSE retry replaces the base
// and lifts the cap when larger; a retry is capped at 30 s; retry: 0 keeps the
// 100 ms base.
func TestLegacyGetBackoff(t *testing.T) {
	cases := []struct {
		name     string
		retry    string
		failures int
		want     time.Duration
	}{
		{"base", "", 0, 100 * time.Millisecond},
		{"doubles-once", "", 1, 200 * time.Millisecond},
		{"doubles-twice", "", 2, 400 * time.Millisecond},
		{"doubles-four-times", "", 4, 1600 * time.Millisecond},
		{"capped-at-5s", "", 6, 5 * time.Second},
		{"retry-replaces-base", "250", 0, 250 * time.Millisecond},
		{"retry-doubles", "250", 2, time.Second},
		{"retry-capped-at-5s", "250", 6, 5 * time.Second},
		{"retry-above-5s-lifts-cap", "8000", 0, 8 * time.Second},
		{"retry-above-5s-is-the-cap", "8000", 3, 8 * time.Second},
		{"retry-capped-at-30s", "45000", 0, 30 * time.Second},
		{"retry-overflow-capped-at-30s", "99999999999999999999", 1, 30 * time.Second},
		{"retry-zero-keeps-base", "0", 0, 100 * time.Millisecond},
		{"retry-zero-doubles-base", "0", 1, 200 * time.Millisecond},
		{"retry-invalid-ignored", "soon", 0, 100 * time.Millisecond},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			stream := &legacyGetStream{}
			if test.retry != "" {
				if delay, ok := sseRetry([]byte(" " + test.retry)); ok {
					stream.retry = delay
				}
			}
			if got := stream.delay(test.failures); got != test.want {
				t.Errorf("FAIL delay after %d failures with retry %q: %s, want %s", test.failures, test.retry, got, test.want)
			}
		})
	}
}

// FA38a: only the reply the client synthesised for a cut response stream is
// classified as an interruption; a peer's error with the same code, message
// or data shape is the peer's answer.
func TestInterruptionOnlyForSynthesisedReply(t *testing.T) {
	decode := func(t *testing.T, event []byte) error {
		t.Helper()
		data, ok := strings.CutPrefix(strings.TrimSpace(string(event)), "event: message\ndata: ")
		if !ok {
			t.Fatalf("FAIL synthesised reply is not one SSE message event: %q", event)
		}
		var reply struct {
			ID    json.RawMessage `json:"id"`
			Error *jsonrpc.Error  `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &reply); err != nil || reply.Error == nil || string(reply.ID) != `"call-7"` {
			t.Fatalf("FAIL synthesised reply %s: %v", data, err)
		}
		return reply.Error
	}
	synthesised := decode(t, interruptedReply(json.RawMessage(`"call-7"`)))
	if got := Interruption(fmt.Errorf("call: %w", synthesised)); !errors.Is(got, ErrInterrupted) {
		t.Errorf("FAIL synthesised reply not classified as an interruption: %v", got)
	}
	forged := *synthesised.(*jsonrpc.Error)
	forged.Data = json.RawMessage(`{"interrupted":"0123456789abcdef0123456789abcdef"}`)
	for name, err := range map[string]error{
		"forged-mark": &forged,
		"no-data":     &jsonrpc.Error{Code: forged.Code, Message: forged.Message},
		"plain-error": errors.New("response stream interrupted"),
		"nil":         nil,
		"other-code":  &jsonrpc.Error{Code: -32005, Message: "rejected by transport"},
	} {
		if got := Interruption(err); got != nil {
			t.Errorf("FAIL %s classified as an interruption: %v", name, got)
		}
	}
}

// FA37i: a reopen that gets no response headers within the per-attempt bound
// counts as one failed attempt, so five stalled attempts fail the session and
// no reopen hangs.
func TestClientLegacyGetStreamReopenHeaderTimeout(t *testing.T) {
	previous := legacyGetHeaderTimeout
	legacyGetHeaderTimeout = 200 * time.Millisecond
	defer func() { legacyGetHeaderTimeout = previous }()
	release := make(chan struct{})
	var gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		gets.Add(1)
		select {
		case <-request.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	failure := NewFailure()
	checked := &checkedRoundTripper{next: http.DefaultTransport, limits: defaults(t), failure: failure, era: NewEra(nil)}
	checked.get = &http.Client{Transport: http.DefaultTransport}
	ctx := t.Context()
	template, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	stream := checked.openLegacyGet(template, io.NopCloser(strings.NewReader("retry: 10\n\n")))
	defer func() { _ = stream.Close() }()
	started := time.Now()
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(stream)
		done <- err
	}()
	select {
	case err = <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("FAIL a reopen without response headers hung: %d attempts in %s", gets.Load(), time.Since(started))
	}
	elapsed := time.Since(started)
	if !errors.Is(err, ErrInterrupted) || !errors.Is(failure.Err(), ErrInterrupted) ||
		!strings.Contains(failure.Err().Error(), "not reopened after 5 attempts") {
		t.Errorf("FAIL stalled reopens must exhaust the attempt bound: read %v, session %v", err, failure.Err())
	}
	if n := gets.Load(); n != legacyGetAttempts {
		t.Errorf("FAIL %d stalled attempts, want %d", n, legacyGetAttempts)
	}
	if elapsed < legacyGetAttempts*legacyGetHeaderTimeout {
		t.Errorf("FAIL five stalled attempts ended after %s, before five header bounds", elapsed)
	}
	t.Logf("%d stalled attempts in %s", gets.Load(), elapsed)
}
