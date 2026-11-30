package transporthandle

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/protocol"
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

func (l limits) message(body []byte) (*envelope, error) {
	if err := l.raw(body); err != nil {
		return nil, err
	}
	var result envelope
	if err := json.Unmarshal(body, &result); err != nil || result.JSONRPC != "2.0" {
		return nil, rejection("invalid JSON-RPC object")
	}
	if result.Method != "" {
		if result.Result != nil || result.Error != nil {
			return nil, rejection("mixed request and response")
		}
		if result.Method == "initialize" || result.Method == "notifications/initialized" {
			return nil, rejection("legacy initialization is unavailable")
		}
		if result.ID != nil {
			var meta map[string]json.RawMessage
			var revision string
			if json.Unmarshal(result.Params["_meta"], &meta) != nil || json.Unmarshal(meta["io.modelcontextprotocol/protocolVersion"], &revision) != nil || revision != protocol.ProtocolRevision {
				return nil, rejection("missing or unsupported request revision")
			}
		}
		return &result, nil
	}
	if result.ID == nil || (result.Result == nil) == (result.Error == nil) {
		return nil, rejection("response requires an ID and exactly one result or error")
	}
	if result.Result != nil {
		var resultType string
		if json.Unmarshal(result.Result["resultType"], &resultType) != nil || resultType != "complete" && resultType != "input_required" {
			return nil, rejection("missing or unsupported modern result type")
		}
		if raw := result.Result["supportedVersions"]; raw != nil {
			var versions []string
			if json.Unmarshal(raw, &versions) != nil || len(versions) != 1 || versions[0] != protocol.ProtocolRevision {
				return nil, rejection("discovery attempted revision downgrade")
			}
		}
	}
	return &result, nil
}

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
