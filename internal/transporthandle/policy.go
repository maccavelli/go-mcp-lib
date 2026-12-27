package transporthandle

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/maccavelli/go-mcp-lib/codec"
)

// Limits are explicit positive limits; nil fields select bounded defaults.
//
// The default frame is 4 MiB (4 << 20 in codec.DefaultBounds and resolveLimits).
// Base64 expansion is 4/3. An explicit FrameBytes may be set up to 16 MiB
// without permission, and AllowLargeFrames permits up to the 64 MiB hard cap
// (resolveLimits). On HTTP server-sent events EventBytes also bounds the
// payload (4 MiB default, 8 MiB without permission, 16 MiB hard cap with
// AllowLargeEvents). A 10 MiB image is 10,485,760 bytes and 13,981,016 base64
// characters. That does not fit in 4 MiB (4,194,304). It is 2,796,200 bytes
// under 16 MiB before the JSON wrapper, so an explicit 16 MiB frame (and, on
// HTTP SSE, an AllowLargeEvents event limit) can hold it in one read; a
// payload above roughly 12 MiB does not fit even there. Part reads stay the
// supported path: they work at the default limits and at every size. Raising
// limits is a documented configuration, not a substitute.
//
// FrameBytes bounds each message in both directions, and in-process encoding
// and decoding follow it up to the 64 MiB hard cap. A message over the
// receiver's frame ends the receiver's session, so peers raise FrameBytes
// together, and on HTTP server-sent events EventBytes with it.
// transport.InMemory and transport.Stdio stay at the defaults; a stdio server
// raises its frame through transport.StdioWithLimits. Independent of the
// frame, a frame that holds more than 2,097,152 JSON values (every JSON token
// other than a closing bracket or brace, member names included) is refused in
// both directions: an inbound one like an over-frame message, an outbound one
// on the sender's over-frame path. A large string, such as base64 content, is
// one value.
type Limits struct {
	FrameBytes       *int
	EventBytes       *int
	Depth            *int
	AllowLargeFrames bool
	AllowLargeEvents bool
}

type limits struct{ frame, event, depth int }

func resolveLimits(options Limits) (limits, error) {
	result := limits{4 << 20, 4 << 20, 64}
	for _, entry := range []struct {
		value         *int
		target        *int
		ceiling, hard int
		large         bool
	}{
		{options.FrameBytes, &result.frame, 16 << 20, 64 << 20, options.AllowLargeFrames},
		{options.EventBytes, &result.event, 8 << 20, 16 << 20, options.AllowLargeEvents},
		{options.Depth, &result.depth, 256, 256, false},
	} {
		if entry.value == nil {
			if entry.large {
				return limits{}, errors.New("transport: large-limit permission needs an explicit limit")
			}
			continue
		}
		value := *entry.value
		if value <= 0 || value > entry.hard || value > entry.ceiling && !entry.large {
			return limits{}, errors.New("transport: explicit limit outside permitted range")
		}
		*entry.target = value
	}
	return result, nil
}

const maxJSONValues = 2_097_152

// capScan tells limits.raw whether the JSON value cap is still to be scanned.
// It is a named type with two constants, not a variadic or bare bool, so
// every caller states its choice and a stray argument cannot be ignored.
type capScan bool

const (
	// scanValueCap: raw scans the cap. Every inbound path, limits.message and
	// every caller that has not scanned body itself.
	scanValueCap capScan = false
	// valueCapScanned: the caller has already run overValueCap on exactly
	// this body and found it under the cap; only frameWriter.write, through
	// checkScanned, passes it (0029 R8).
	valueCapScanned capScan = true
)

// raw applies the JSON value cap, unless scan says the caller already scanned
// it, and strict JSON to body. The codec calls stay in this function:
// TestMessageBoundSites keys them by its name (0029 R19).
func (l limits) raw(body []byte, scan capScan) error {
	if scan == scanValueCap && overValueCap(body) {
		return &Error{Kind: ErrLimit, Message: "frame exceeds the JSON value cap"}
	}
	bounds := codec.DefaultBounds()
	bounds.MaxFrameBytes, bounds.MaxDepth = l.frame, l.depth
	if _, err := codec.ValidateRaw(body, bounds); err != nil {
		return &Error{Kind: ErrWire, Cause: err, Message: "strict JSON rejected"}
	}
	return nil
}

// overValueCapScanned, when set (tests only), is told each body overValueCap
// scans, so a test can count the scans of one frame (0029 R8); nil in
// production.
var overValueCapScanned atomic.Pointer[func(body []byte)]

// overValueCap reports whether body holds more than maxJSONValues JSON values.
// A value is one token other than a closing bracket; member names count. It
// stops at the first value over the cap. A syntax error is left to ValidateRaw.
func overValueCap(body []byte) bool {
	if observe := overValueCapScanned.Load(); observe != nil {
		(*observe)(body)
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(body))
	count := 0
	for {
		token, err := decoder.ReadToken()
		if err == io.EOF {
			return false
		}
		if err != nil {
			return false
		}
		switch token.Kind() {
		case ']', '}':
			continue
		}
		count++
		if count > maxJSONValues {
			return true
		}
	}
}

type envelope struct {
	JSONRPC string                     `json:"jsonrpc"`
	ID      json.RawMessage            `json:"id"`
	Method  string                     `json:"method"`
	Params  map[string]json.RawMessage `json:"params"`
	Result  map[string]json.RawMessage `json:"result"`
	Error   json.RawMessage            `json:"error"`
}

// message applies the strict modern policy: no negotiated era (EI13).
func (l limits) message(body []byte) (*envelope, error) { return l.check(body, nil, false) }

func rejection(message string) error { return &Error{Kind: ErrWire, Message: message} }

// Error retains a private diagnostic without leaking a peer payload or URL.
type Error struct {
	Kind           error
	Cause          error
	Message        string
	OutcomeUnknown bool
}

func (e *Error) Error() string { return fmt.Sprintf("transport: %s", e.Message) }
func (e *Error) Unwrap() error { return e.Cause }

// Is matches the transport category or a retained underlying cause.
func (e *Error) Is(target error) bool { return errors.Is(e.Kind, target) || errors.Is(e.Cause, target) }

// Rejection categories are shared with the owned runtime's classified errors.
var (
	ErrWire        = errors.New("transport: invalid wire message")
	ErrLimit       = errors.New("transport: resource limit exceeded")
	ErrInterrupted = errors.New("transport: interrupted; execution outcome may be unknown")
)
