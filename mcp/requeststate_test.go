package mcp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

const stateMeta = `"_meta":{"io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`

// stateKey returns a distinct 32-byte test key.
func stateKey(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

// testClock is a settable clock for the sealer's Clock option.
type testClock struct{ now time.Time }

func (c *testClock) read() time.Time { return c.now }

func newTestSealer(t *testing.T, clock *testClock, options StateSealerOptions, keys ...[]byte) *StateSealer {
	t.Helper()
	options.Clock = clock.read
	sealer, err := NewStateSealer(keys, &options)
	if err != nil {
		t.Fatalf("FAIL NewStateSealer: %v", err)
	}
	return sealer
}

// toolCall is a tools/call request context; state, when non-empty, is the
// incoming requestState. Retries also carry inputResponses and other _meta.
func toolCall(t *testing.T, arguments, state string) *ToolRequest {
	t.Helper()
	body := `{"name":"book","arguments":` + arguments + `,` + stateMeta + `}`
	if state != "" {
		body = `{"name":"book","arguments":` + arguments + `,"requestState":"` + state + `",` +
			`"inputResponses":{"ask":{"action":"accept","content":{"ok":true}}},` +
			`"_meta":{"io.modelcontextprotocol/clientCapabilities":{"roots":{}},"io.modelcontextprotocol/protocolVersion":"2026-07-28","progressToken":7}}`
	}
	return &ToolRequest{Params: decodeOwned[mcplib.CallToolRequestParams](t, body)}
}

func promptCall(t *testing.T, arguments, state string) *PromptRequest {
	t.Helper()
	body := `{"name":"book","arguments":` + arguments + `,` + stateMeta
	if state != "" {
		body += `,"requestState":"` + state + `"`
	}
	return &PromptRequest{Params: decodeOwned[mcplib.GetPromptRequestParams](t, body+`}`)}
}

type bookingState struct {
	Step  int      `json:"step"`
	Items []string `json:"items"`
}

func seal(t *testing.T, sealer *StateSealer, request *ToolRequest, principal string, value any) string {
	t.Helper()
	sealed, err := SealState(sealer, request, principal, value)
	if err != nil {
		t.Fatalf("FAIL SealState: %v", err)
	}
	return sealed
}

// TestStateSealerRoundTrip pins seal and open across a retry whose
// inputResponses, requestState and _meta differ from the first round.
func TestStateSealerRoundTrip(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	sealer := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	first := toolCall(t, `{"seat":"12A","count":2}`, "")
	want := bookingState{Step: 2, Items: []string{"secret-plaintext-marker"}}
	sealed := seal(t, sealer, first, "user-1", want)
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(sealed) {
		t.Errorf("FAIL sealed state is not unpadded base64url: %q", sealed)
	}
	if strings.Contains(sealed, "secret") {
		t.Error("FAIL sealed state carries plaintext")
	}
	if again := seal(t, sealer, first, "user-1", want); again == sealed {
		t.Error("FAIL two seals of one value are identical (nonce reuse)")
	}
	var absent bookingState
	if ok, err := OpenState(sealer, first, "user-1", &absent); ok || err != nil {
		t.Errorf("FAIL request without state: ok=%t err=%v", ok, err)
	}
	// The retry reorders arguments; the digest is over canonical JSON.
	retry := toolCall(t, `{"count":2,"seat":"12A"}`, sealed)
	var got bookingState
	ok, err := OpenState(sealer, retry, "user-1", &got)
	if !ok || err != nil || got.Step != 2 || len(got.Items) != 1 || got.Items[0] != want.Items[0] {
		t.Errorf("FAIL round trip: ok=%t err=%v got=%+v", ok, err, got)
	}
	if ok, err := OpenState(sealer, retry, "user-1", nil); !ok || err != nil {
		t.Errorf("FAIL verify-only open: ok=%t err=%v", ok, err)
	}
	// The default TTL is five minutes.
	clock.now = clock.now.Add(5*time.Minute - time.Nanosecond)
	if ok, err := OpenState(sealer, retry, "user-1", nil); !ok || err != nil {
		t.Errorf("FAIL open just inside the default TTL: %v", err)
	}
	clock.now = clock.now.Add(time.Nanosecond)
	if _, err := OpenState(sealer, retry, "user-1", nil); !errors.Is(err, ErrStateExpired) {
		t.Errorf("FAIL open at the default TTL: %v", err)
	}
}

// mutate decodes a sealed state, changes one byte and re-encodes it.
func mutate(t *testing.T, sealed string, index int) string {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if index < 0 {
		index += len(raw)
	}
	raw[index] ^= 0x01
	return base64.RawURLEncoding.EncodeToString(raw)
}

// leaks reports whether any link of err's chain, rendered with %v, contains
// needle. TypedError.Error prints only the bounded public message, so a check
// on err.Error() alone could never see a leaking cause.
func leaks(err error, needle string) bool {
	pending := []error{err}
	for len(pending) > 0 {
		link := pending[0]
		pending = pending[1:]
		if link == nil {
			continue
		}
		if strings.Contains(fmt.Sprintf("%v", link), needle) {
			return true
		}
		switch value := link.(type) {
		case interface{ Unwrap() []error }:
			pending = append(pending, value.Unwrap()...)
		default:
			pending = append(pending, errors.Unwrap(link))
		}
	}
	return false
}

// trailingBitsVariant returns sealed with an unused low bit of its last
// character flipped. The state must not be a multiple of three bytes, so the
// last character carries padding bits; the caller arranges that.
func trailingBitsVariant(t *testing.T, sealed string) string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	index := strings.IndexByte(alphabet, sealed[len(sealed)-1])
	if index < 0 || len(sealed)%4 == 0 {
		t.Fatalf("FAIL fixture has no unused trailing bits: %d characters", len(sealed))
	}
	variant := sealed[:len(sealed)-1] + string(alphabet[index^1])
	if decoded, err := base64.RawURLEncoding.DecodeString(variant); err != nil || base64.RawURLEncoding.EncodeToString(decoded) != sealed {
		t.Fatalf("FAIL fixture variant does not alias the state: %v", err)
	}
	return variant
}

// TestStateSealerTamper pins that any change to the envelope fails as
// invalid, and that no failure echoes the plaintext.
func TestStateSealerTamper(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	sealer := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	first := toolCall(t, `{"seat":"12A"}`, "")
	sealed := seal(t, sealer, first, "user-1", bookingState{Items: []string{"secret-plaintext-marker"}})
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"version":     mutate(t, sealed, 0),
		"nonce":       mutate(t, sealed, 1),
		"binding-tag": mutate(t, sealed, 13),
		"ciphertext":  mutate(t, sealed, 45),
		"gcm-tag":     mutate(t, sealed, -1),
		"truncated":   base64.RawURLEncoding.EncodeToString(raw[:len(raw)-1]),
		"short":       base64.RawURLEncoding.EncodeToString(raw[:20]),
		"not-base64":  "!!" + sealed[2:],
		"padded":      sealed + "==",
	}
	for name, state := range cases {
		_, err := OpenState(sealer, toolCall(t, `{"seat":"12A"}`, state), "user-1", nil)
		if !errors.Is(err, ErrStateInvalid) || !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL tampered %s: %v", name, err)
		}
		if leaks(err, "secret") {
			t.Errorf("FAIL tampered %s error leaks plaintext: %v", name, err)
		}
	}
	// Non-strict base64 ignores a last character's unused bits, so several
	// spellings would open as one state (a replay- or cache-key bypass).
	for pad := 0; ; pad++ {
		aliased := seal(t, sealer, first, "user-1", bookingState{Items: []string{strings.Repeat("p", pad)}})
		if len(aliased)%4 == 0 {
			continue
		}
		_, err := OpenState(sealer, toolCall(t, `{"seat":"12A"}`, trailingBitsVariant(t, aliased)), "user-1", nil)
		if !errors.Is(err, ErrStateInvalid) {
			t.Errorf("FAIL trailing-bit spelling of a state opened: %v", err)
		}
		break
	}
	// A binding tag spliced from a state sealed for another request must not
	// carry this ciphertext to that request: the tag is authenticated data.
	other := toolCall(t, `{"seat":"99Z"}`, "")
	foreign, err := base64.RawURLEncoding.DecodeString(seal(t, sealer, other, "user-1", bookingState{}))
	if err != nil {
		t.Fatal(err)
	}
	spliced := append([]byte(nil), raw...)
	copy(spliced[13:45], foreign[13:45])
	_, err = OpenState(sealer, toolCall(t, `{"seat":"99Z"}`, base64.RawURLEncoding.EncodeToString(spliced)), "user-1", nil)
	if !errors.Is(err, ErrStateInvalid) {
		t.Errorf("FAIL spliced binding tag accepted: %v", err)
	}
}

// TestStateSealerBinding pins the request binding: the method, the request's
// own parameters and the principal.
func TestStateSealerBinding(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	sealer := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	sealed := seal(t, sealer, toolCall(t, `{"a":"1"}`, ""), "user-1", bookingState{Items: []string{"secret-plaintext-marker"}})
	cases := []struct {
		name string
		open func() (bool, error)
	}{
		{"other-method", func() (bool, error) { return OpenState(sealer, promptCall(t, `{"a":"1"}`, sealed), "user-1", nil) }},
		{"other-arguments", func() (bool, error) { return OpenState(sealer, toolCall(t, `{"a":"2"}`, sealed), "user-1", nil) }},
		{"other-principal", func() (bool, error) { return OpenState(sealer, toolCall(t, `{"a":"1"}`, sealed), "user-2", nil) }},
		{"empty-principal", func() (bool, error) { return OpenState(sealer, toolCall(t, `{"a":"1"}`, sealed), "", nil) }},
	}
	for _, test := range cases {
		ok, err := test.open()
		if ok || !errors.Is(err, ErrStateMismatch) || errors.Is(err, ErrStateInvalid) {
			t.Errorf("FAIL %s: ok=%t err=%v", test.name, ok, err)
		}
		if leaks(err, "secret") {
			t.Errorf("FAIL %s error leaks plaintext: %v", test.name, err)
		}
	}
	if ok, err := OpenState(sealer, toolCall(t, `{"a":"1"}`, sealed), "user-1", nil); !ok || err != nil {
		t.Errorf("FAIL matching binding control: %v", err)
	}
}

// TestStateSealerNumberSpelling pins that the parameter digest is exact for
// numbers: it is canonical for key order and whitespace only, so arguments 2
// and 2.0 are different requests and the state does not open across them.
func TestStateSealerNumberSpelling(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	sealer := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	sealed := seal(t, sealer, toolCall(t, `{"n":2,"m":"x"}`, ""), "p", bookingState{})
	if ok, err := OpenState(sealer, toolCall(t, `{ "m" : "x" , "n" : 2 }`, sealed), "p", nil); !ok || err != nil {
		t.Errorf("FAIL key order or whitespace changed the binding: %v", err)
	}
	if _, err := OpenState(sealer, toolCall(t, `{"n":2.0,"m":"x"}`, sealed), "p", nil); !errors.Is(err, ErrStateMismatch) {
		t.Errorf("FAIL 2 and 2.0 share a binding: %v", err)
	}
}

// noPanic runs call and turns a panic into an error.
func noPanic(call func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return call()
}

// TestStateSealerExpiry pins the TTL against the injected clock.
func TestStateSealerExpiry(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	sealer := newTestSealer(t, clock, StateSealerOptions{TTL: time.Minute}, stateKey(1))
	sealed := seal(t, sealer, toolCall(t, `{}`, ""), "", bookingState{})
	retry := toolCall(t, `{}`, sealed)
	clock.now = clock.now.Add(59 * time.Second)
	if ok, err := OpenState(sealer, retry, "", nil); !ok || err != nil {
		t.Errorf("FAIL open inside the TTL: %v", err)
	}
	clock.now = clock.now.Add(time.Second)
	if _, err := OpenState(sealer, retry, "", nil); !errors.Is(err, ErrStateExpired) || errors.Is(err, ErrStateInvalid) {
		t.Errorf("FAIL open at the TTL: %v", err)
	}
}

// TestStateSealerOversize pins the incoming bound: an otherwise valid state
// longer than MaxStateBytes is refused as oversized, which no later check
// reports, and an outgoing state that would exceed it is never sealed.
func TestStateSealerOversize(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	roomy := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	tight := newTestSealer(t, clock, StateSealerOptions{MaxStateBytes: 120}, stateKey(1))
	sealed := seal(t, roomy, toolCall(t, `{}`, ""), "", bookingState{Items: []string{strings.Repeat("x", 100)}})
	if len(sealed) <= 120 {
		t.Fatalf("FAIL fixture is not oversized: %d bytes", len(sealed))
	}
	if ok, err := OpenState(roomy, toolCall(t, `{}`, sealed), "", nil); !ok || err != nil {
		t.Fatalf("FAIL oversize fixture is not otherwise valid: %v", err)
	}
	if _, err := OpenState(tight, toolCall(t, `{}`, sealed), "", nil); !errors.Is(err, ErrStateOversized) || errors.Is(err, ErrStateInvalid) {
		t.Errorf("FAIL valid oversized state: %v", err)
	}
	if _, err := OpenState(tight, toolCall(t, `{}`, strings.Repeat("A", 121)), "", nil); !errors.Is(err, ErrStateOversized) {
		t.Errorf("FAIL oversized garbage: %v", err)
	}
	if _, err := SealState(tight, toolCall(t, `{}`, ""), "", bookingState{Items: []string{strings.Repeat("x", 100)}}); !errors.Is(err, ErrStateOversized) {
		t.Errorf("FAIL oversized seal: %v", err)
	}
}

// TestStateSealerRotation pins key rotation: the first key seals, every key
// opens, and a removed key's state fails.
func TestStateSealerRotation(t *testing.T) {
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	old := newTestSealer(t, clock, StateSealerOptions{}, stateKey(1))
	rotated := newTestSealer(t, clock, StateSealerOptions{}, stateKey(2), stateKey(1))
	retired := newTestSealer(t, clock, StateSealerOptions{}, stateKey(2))
	request := toolCall(t, `{}`, "")
	oldState := seal(t, old, request, "p", bookingState{Step: 1})
	newState := seal(t, rotated, request, "p", bookingState{Step: 2})
	var got bookingState
	if ok, err := OpenState(rotated, toolCall(t, `{}`, oldState), "p", &got); !ok || err != nil || got.Step != 1 {
		t.Errorf("FAIL old key after rotation: %v %+v", err, got)
	}
	if ok, err := OpenState(retired, toolCall(t, `{}`, newState), "p", &got); !ok || err != nil || got.Step != 2 {
		t.Errorf("FAIL new key seals: %v %+v", err, got)
	}
	if _, err := OpenState(retired, toolCall(t, `{}`, oldState), "p", nil); !errors.Is(err, ErrStateInvalid) {
		t.Errorf("FAIL removed key still opens: %v", err)
	}
	if _, err := OpenState(old, toolCall(t, `{}`, newState), "p", nil); !errors.Is(err, ErrStateInvalid) {
		t.Errorf("FAIL unknown key opens: %v", err)
	}
}

// TestNewStateSealerRejectsInvalid pins key and option validation, the
// defensive key copy, and that errors never echo key material.
func TestNewStateSealerRejectsInvalid(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdeX")
	cases := map[string]struct {
		keys    [][]byte
		options *StateSealerOptions
	}{
		"no-keys":     {nil, nil},
		"empty-list":  {[][]byte{}, nil},
		"empty-key":   {[][]byte{{}}, nil},
		"short-key":   {[][]byte{secret[:16]}, nil},
		"long-key":    {[][]byte{append(append([]byte(nil), secret...), 'Y')}, nil},
		"duplicate":   {[][]byte{secret, stateKey(2), append([]byte(nil), secret...)}, nil},
		"negative-tt": {[][]byte{secret}, &StateSealerOptions{TTL: -time.Second}},
		"negative-mx": {[][]byte{secret}, &StateSealerOptions{MaxStateBytes: -1}},
	}
	for name, test := range cases {
		sealer, err := NewStateSealer(test.keys, test.options)
		if sealer != nil || !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL %s accepted: %v", name, err)
		}
		if leaks(err, "0123456789abcdef") {
			t.Errorf("FAIL %s error leaks key material: %v", name, err)
		}
	}
	day := []byte("0123456789abcdef0123456789abcdeD")
	if _, err := NewStateSealer([][]byte{day}, &StateSealerOptions{TTL: 24 * time.Hour}); err != nil {
		t.Errorf("FAIL 24h TTL rejected: %v", err)
	}
	// A TTL past the cap would overflow UnixNano for long enough values and
	// make every state expire at once.
	for _, ttl := range []time.Duration{24*time.Hour + time.Nanosecond, 290 * 365 * 24 * time.Hour} {
		if sealer, err := NewStateSealer([][]byte{day}, &StateSealerOptions{TTL: ttl}); sealer != nil || !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL TTL %s accepted: %v", ttl, err)
		}
	}
	// A zero-value sealer has no keys: both helpers refuse it with a typed
	// error instead of panicking or reporting oversize.
	zero := &StateSealer{}
	if err := noPanic(func() error { _, err := SealState(zero, toolCall(t, `{}`, ""), "", 1); return err }); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL zero-value sealer seals: %v", err)
	}
	if err := noPanic(func() error { _, err := OpenState(zero, toolCall(t, `{}`, "AAAA"), "", nil); return err }); !errors.Is(err, ErrProtocol) || errors.Is(err, ErrStateOversized) {
		t.Errorf("FAIL zero-value sealer opens: %v", err)
	}
	clock := &testClock{now: time.Unix(1_700_000_000, 0)}
	key := stateKey(3)
	sealer := newTestSealer(t, clock, StateSealerOptions{}, key)
	sealed := seal(t, sealer, toolCall(t, `{}`, ""), "", bookingState{})
	key[0] ^= 0xff
	if ok, err := OpenState(sealer, toolCall(t, `{}`, sealed), "", nil); !ok || err != nil {
		t.Errorf("FAIL sealer aliases the caller's key: %v", err)
	}
	if _, err := SealState(nil, toolCall(t, `{}`, ""), "", 1); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil sealer: %v", err)
	}
	if _, err := OpenState[mcplib.CallToolRequestParams](sealer, nil, "", nil); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL nil request: %v", err)
	}
	unsupported := &RequestContext[mcplib.JSONValue]{Params: &mcplib.JSONValue{}}
	if _, err := SealState(sealer, unsupported, "", 1); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL request without MRTR accepted: %v", err)
	}
}

// TestInputRequiredBuilder pins the convenience constructor.
func TestInputRequiredBuilder(t *testing.T) {
	if _, err := InputRequired(nil, ""); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL neither field accepted: %v", err)
	}
	if _, err := InputRequired(map[string]mcplib.InputRequest{}, ""); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL empty requests accepted as present: %v", err)
	}
	result, err := InputRequired(nil, "s")
	if err != nil || result.ResultType != "input_required" || result.InputRequests.IsPresent() {
		t.Fatalf("FAIL state-only result: %+v %v", result, err)
	}
	if state, _ := result.RequestState.Get(); state != "s" {
		t.Errorf("FAIL state-only result state: %q", state)
	}
	request := decodeOwned[mcplib.InputRequest](t, rootsInput)
	requests := map[string]mcplib.InputRequest{"roots": *request}
	result, err = InputRequired(requests, "")
	if err != nil || result.RequestState.IsPresent() {
		t.Fatalf("FAIL requests-only result: %+v %v", result, err)
	}
	delete(requests, "roots")
	if value, _ := result.InputRequests.Get(); len(value.Additional) != 1 {
		t.Error("FAIL result aliases the caller's requests")
	}
	if err := (&ToolRequest{}).RequireInput(result); err != nil {
		t.Errorf("FAIL built result rejected by RequireInput: %v", err)
	}
}
