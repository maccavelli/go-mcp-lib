package transporthandle

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/maccavelli/go-mcp-lib/codec"
)

// Limits distinguish omitted defaults from explicitly invalid zero values.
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

func (l limits) raw(body []byte) error {
	bounds := codec.DefaultBounds()
	bounds.MaxFrameBytes, bounds.MaxDepth = l.frame, l.depth
	if _, err := codec.ValidateRaw(body, bounds); err != nil {
		return &Error{Kind: ErrWire, Cause: err, Message: "strict JSON rejected"}
	}
	return nil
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
