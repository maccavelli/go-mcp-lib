package transporthandle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// valueCountOf counts JSON values as V50 defines them: every token other than
// a closing bracket, member names included. It uses encoding/json's tokenizer,
// not the transport's counter, so the fixtures are sized independently.
func valueCountOf(t *testing.T, body []byte) int {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	count := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return count
		}
		if err != nil {
			t.Fatalf("FAIL fixture: %v", err)
		}
		if delim, ok := token.(json.Delim); ok && (delim == ']' || delim == '}') {
			continue
		}
		count++
	}
}

// valueFrame is a modern tools/list response that holds exactly values JSON
// values, padded with zeros in one array.
func valueFrame(t *testing.T, values int) []byte {
	t.Helper()
	head := `{"jsonrpc":"2.0","id":2,"result":{"resultType":"complete","tools":[],"values":[`
	fixed := valueCountOf(t, []byte(head+`]}}`))
	zeros := values - fixed
	if zeros < 1 {
		t.Fatalf("FAIL fixture: %d values leave no room for the array", values)
	}
	body := []byte(head + strings.Repeat("0,", zeros-1) + `0]}}`)
	if got := valueCountOf(t, body); got != values {
		t.Fatalf("FAIL fixture: %d values, want %d", got, values)
	}
	return body
}

// stringFrame is the same response with one string member of size bytes, the
// shape of base64 content: one value however long.
func stringFrame(size int) []byte {
	return []byte(`{"jsonrpc":"2.0","id":2,"result":{"resultType":"complete","tools":[],"blob":"` + strings.Repeat("A", size) + `"}}`)
}

// streamReceive reads one inbound stream frame through the transport's reader.
func streamReceive(bounds limits, body []byte) error {
	reader := newFrameReader(context.Background(), io.NopCloser(bytes.NewReader(append(bytes.Clone(body), '\n'))), bounds, NewFailure(), false, false)
	_, err := io.ReadAll(reader)
	return err
}

// httpReceive delivers body as the JSON response to a modern POST through the
// client's checked round tripper.
func httpReceive(t *testing.T, bounds limits, body []byte) error {
	t.Helper()
	next := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	checked := &checkedRoundTripper{next: next, limits: bounds, failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
	response, err := checked.RoundTrip(modernPost(t))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	received, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if !bytes.Equal(received, body) {
		return errors.New("response body changed in transit: " + strconv.Itoa(len(received)) + " bytes")
	}
	return nil
}

// V50 inbound: at a 16 MiB frame, 2,097,152 values are accepted and 2,097,153
// refused with transport.ErrLimit, by count and not by size, on stream and
// HTTP; a 12.5 MB string, one value, is accepted.
func TestInboundValueBound(t *testing.T) {
	frame := 16 << 20
	bounds, err := resolveLimits(Limits{FrameBytes: &frame})
	if err != nil {
		t.Fatal(err)
	}
	atCap := valueFrame(t, 2_097_152)
	overCap := valueFrame(t, 2_097_153)
	blob := stringFrame(12_500_000)
	if len(overCap) >= len(blob) || len(blob) >= frame {
		t.Fatalf("FAIL fixture sizes: over-cap %d bytes, string %d bytes, frame %d", len(overCap), len(blob), frame)
	}
	legs := map[string]func([]byte) error{
		"stream": func(body []byte) error { return streamReceive(bounds, body) },
		"http":   func(body []byte) error { return httpReceive(t, bounds, body) },
	}
	for name, receive := range legs {
		t.Run(name, func(t *testing.T) {
			if err := receive(atCap); err != nil {
				t.Errorf("FAIL inbound-value-bound %s at-cap: 2,097,152 values refused: %v", name, err)
			}
			if err := receive(blob); err != nil {
				t.Errorf("FAIL inbound-value-bound %s string: a 12.5 MB string refused: %v", name, err)
			}
			err := receive(overCap)
			if err == nil || !errors.Is(err, ErrLimit) || !strings.Contains(err.Error(), "JSON value cap") {
				t.Errorf("FAIL inbound-value-bound %s over-cap: 2,097,153 values (%d bytes): want ErrLimit for the value cap, got %v", name, len(overCap), err)
			}
		})
	}
}
