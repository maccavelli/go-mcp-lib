package transporthandle

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 0029 R64: once a legacy session is expired, nothing is sent for it: calls
// fail alone with the expiry, everything else is accepted locally, and the
// library's own cancel notice is not sent. The drain closes when the last
// admitted operation ends.
func TestExpiredLegacySessionSendsNothing(t *testing.T) {
	bounds, err := resolveLimits(Limits{})
	if err != nil {
		t.Fatal(err)
	}
	failure := NewFailure()
	sent := 0
	next := roundTripFunc(func(*http.Request) (*http.Response, error) {
		sent++
		return nil, errors.New("sent to the server")
	})
	era := NewEra(nil)
	era.state = eraLegacy
	trip := &checkedRoundTripper{next: next, limits: bounds, failure: failure, era: era, raw: NewRawResults(), get: &http.Client{Transport: next}}

	done, err := failure.Admit()
	if err != nil {
		t.Fatalf("FAIL admit before expiry: %v", err)
	}
	expired := &Error{Kind: sdk.ErrSessionMissing, Message: "expired"}
	drained := failure.Expire(expired)
	if _, err := failure.Admit(); !errors.Is(err, sdk.ErrSessionMissing) {
		t.Errorf("FAIL admit after expiry: %v", err)
	}
	select {
	case <-drained:
		t.Error("FAIL drained with an operation admitted")
	default:
	}
	if err := failure.Err(); err != nil {
		t.Errorf("FAIL an expiring session is already failed: %v", err)
	}

	for name, test := range map[string]struct {
		method, body string
		status       int
	}{
		"call":         {http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`, 0},
		"notification": {http.MethodPost, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`, http.StatusAccepted},
		"response":     {http.MethodPost, `{"jsonrpc":"2.0","id":7,"result":{}}`, http.StatusAccepted},
		"delete":       {http.MethodDelete, "", http.StatusAccepted},
		"get":          {http.MethodGet, "", 0},
	} {
		request, err := http.NewRequestWithContext(context.Background(), test.method, "http://server.invalid/mcp", io.NopCloser(strings.NewReader(test.body)))
		if err != nil {
			t.Fatal(err)
		}
		response, err := trip.RoundTrip(request)
		switch {
		case test.status == 0:
			if !errors.Is(err, sdk.ErrSessionMissing) {
				t.Errorf("FAIL %s: %v; want the expiry error", name, err)
			}
		case err != nil || response.StatusCode != test.status:
			t.Errorf("FAIL %s: %v, %v; want HTTP %d answered locally", name, response, err, test.status)
		}
	}
	abandoned, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://server.invalid/mcp", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	trip.cancelRequest(abandoned, []byte("1"), context.Canceled)
	if !trip.cancels.claim([]byte("1")) {
		t.Error("FAIL the library claimed a cancel notice for an expired session")
	}
	if sent != 0 {
		t.Errorf("FAIL %d requests sent for an expired session", sent)
	}
	done()
	select {
	case <-drained:
	default:
		t.Error("FAIL not drained after the last operation ended")
	}
}
