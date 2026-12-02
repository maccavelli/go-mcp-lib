package transporthandle

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// RawResultMeta is the private request _meta key that asks the guarded
// transport to keep the raw result of that request (FA25). The transport
// removes it before the frame leaves, so a peer never sees it.
const RawResultMeta = "io.github.maccavelli.go-mcp-lib/rawResult"

// rawMarkerAllowance is the most the marker adds to an outbound frame: its
// member with a 32-hex value and, when the request had no _meta, the _meta
// object around it. A guarded writer reads up to this much past the frame
// limit before stripping; the limit then applies to the frame actually sent.
const rawMarkerAllowance = len(`,"_meta":{"`) + len(RawResultMeta) + len(`":"`) + 32 + len(`"}`)

// allowance is the outbound read allowance for the marker; a nil store adds
// no marker and needs none.
func (r *RawResults) allowance() int {
	if r == nil {
		return 0
	}
	return rawMarkerAllowance
}

// RawResults keeps the exact result bytes of marked requests. The pinned SDK
// decodes results into Go values (numbers through float64); the runtime
// restores exact values from these bytes. The SDK assigns request IDs
// privately, so a caller marks its request with a random key, which the
// outbound guard binds to the frame's ID and strips.
type RawResults struct {
	mu      sync.Mutex
	pending map[string]*rawEntry
	byID    map[string]*rawEntry
}

type rawEntry struct {
	id     string
	result json.RawMessage
}

// NewRawResults constructs an empty store.
func NewRawResults() *RawResults {
	return &RawResults{pending: map[string]*rawEntry{}, byID: map[string]*rawEntry{}}
}

// RawResultsOf returns the handle's store, or nil for an unguarded handle.
func RawResultsOf(handle Handle) *RawResults {
	if handle.state == nil {
		return nil
	}
	return handle.state.raw
}

// Expect registers a new marker for one outgoing request.
func (r *RawResults) Expect() string {
	if r == nil {
		return ""
	}
	var key [16]byte
	_, _ = rand.Read(key[:]) // crypto/rand.Read never fails
	marker := hex.EncodeToString(key[:])
	r.mu.Lock()
	r.pending[marker] = &rawEntry{}
	r.mu.Unlock()
	return marker
}

// Take removes a marker and returns the raw result recorded for it, if any.
// Callers take every marker they expected, whatever the outcome.
func (r *RawResults) Take(marker string) (json.RawMessage, bool) {
	if r == nil || marker == "" {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.pending[marker]
	if !ok {
		return nil, false
	}
	delete(r.pending, marker)
	if entry.id != "" && r.byID[entry.id] == entry {
		delete(r.byID, entry.id)
	}
	return entry.result, entry.result != nil
}

// strip removes the marker from an outbound request and binds its ID. A frame
// without the marker is returned unchanged.
func (r *RawResults) strip(frame []byte) ([]byte, error) {
	if r == nil || !bytes.Contains(frame, []byte(RawResultMeta)) {
		return frame, nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(frame, &top); err != nil {
		return nil, rejection("invalid JSON-RPC object")
	}
	var params map[string]json.RawMessage
	if json.Unmarshal(top["params"], &params) != nil {
		return frame, nil
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(params["_meta"], &meta) != nil {
		return frame, nil
	}
	value, present := meta[RawResultMeta]
	if !present {
		return frame, nil
	}
	var marker string
	_ = json.Unmarshal(value, &marker)
	delete(meta, RawResultMeta)
	var err error
	if len(meta) == 0 {
		delete(params, "_meta")
	} else if params["_meta"], err = encodeExact(meta); err != nil {
		return nil, err
	}
	if top["params"], err = encodeExact(params); err != nil {
		return nil, err
	}
	if frame, err = encodeExact(top); err != nil {
		return nil, err
	}
	if id := top["id"]; id != nil {
		r.mu.Lock()
		if entry, ok := r.pending[marker]; ok {
			entry.id = idKey(id)
			r.byID[entry.id] = entry
		}
		r.mu.Unlock()
	}
	return frame, nil
}

// record keeps the exact result bytes of a response to a marked request.
func (r *RawResults) record(message *envelope, body []byte) {
	if r == nil || message == nil || message.Method != "" || message.Result == nil || message.ID == nil {
		return
	}
	key := idKey(message.ID)
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.byID[key]
	if !ok {
		return
	}
	var exact struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(body, &exact) == nil {
		entry.result = bytes.Clone(exact.Result)
	}
	delete(r.byID, key)
}

// encodeExact re-encodes raw members without altering numbers or escaping.
func encodeExact(value any) (json.RawMessage, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, rejection("frame re-encoding failed")
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte{'\n'}), nil
}

// rejectedByTransport marks a per-request failure that leaves the connection
// usable: the SDK's jsonrpc2 layer matches the -32005 code and does not break
// the connection (FA21).
var rejectedByTransport = &jsonrpc.Error{Code: -32005, Message: "rejected by transport"}

// oversizeLimitError is the per-request error for an outbound message over
// the frame or event limit.
func oversizeLimitError() error {
	return &Error{Kind: ErrLimit, Cause: rejectedByTransport, Message: "outbound message exceeds the transport frame limit"}
}

// oversizeHead reads the members that precede the payload of a truncated
// frame prefix. The SDK encodes jsonrpc and id before method, params, result
// and error, so the prefix of an oversized frame still identifies it.
func oversizeHead(prefix []byte) (id json.RawMessage, response bool) {
	decoder := jsontext.NewDecoder(bytes.NewReader(prefix))
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		return nil, false
	}
	for {
		name, err := decoder.ReadToken()
		if err != nil || name.Kind() != '"' {
			return id, false
		}
		switch name.String() {
		case "id":
			value, err := decoder.ReadValue()
			if err != nil {
				return nil, false
			}
			id = bytes.Clone(value)
		case "result", "error":
			return id, id != nil
		case "method", "params":
			return id, false
		default:
			if err := decoder.SkipValue(); err != nil {
				return id, false
			}
		}
	}
}

// oversizeReply replaces a response over the limit with a JSON-RPC error for
// the same request, so only that request fails (FA21).
func oversizeReply(id json.RawMessage) []byte {
	reply, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   map[string]any{"code": jsonrpc.CodeInternalError, "message": "result exceeds the transport frame limit"},
	})
	return reply
}

// interruptionMark tags the replies the HTTP client synthesises for a request
// whose response stream ended before its response (FA38a, FA38d). The reply
// never leaves this process, so a peer cannot have its own error classified
// as one.
var interruptionMark = func() string {
	var key [16]byte
	_, _ = rand.Read(key[:]) // crypto/rand.Read never fails
	return hex.EncodeToString(key[:])
}()

// endedReply is the SSE event that fails only the request with the given ID:
// the SDK delivers it to that call alone, and the connection stays usable.
func endedReply(id json.RawMessage, message string, data map[string]string) []byte {
	reply, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   map[string]any{"code": jsonrpc.CodeInternalError, "message": message, "data": data},
	})
	return append(append([]byte("event: message\ndata: "), reply...), '\n', '\n')
}

// interruptedReply ends a request whose response stream ended before its
// response (FA38a).
func interruptedReply(id json.RawMessage) []byte {
	return endedReply(id, "response stream interrupted", map[string]string{"interrupted": interruptionMark})
}

// cancelledReply ends a request whose own context ended before its response
// (FA38d): the caller's cancel or deadline, or the application client's
// Timeout.
func cancelledReply(id json.RawMessage, cause error) []byte {
	reason := "canceled"
	if errors.Is(cause, context.DeadlineExceeded) {
		reason = "deadline"
	}
	return endedReply(id, "request context ended", map[string]string{"cancelled": interruptionMark, "reason": reason})
}

// endedData is the data of a reply the HTTP client synthesised, or nil.
type endedData struct {
	Interrupted string `json:"interrupted"`
	Cancelled   string `json:"cancelled"`
	Reason      string `json:"reason"`
}

func synthesised(err error) *endedData {
	var wire *jsonrpc.Error
	if !errors.As(err, &wire) {
		return nil
	}
	var data endedData
	if json.Unmarshal(wire.Data, &data) != nil {
		return nil
	}
	return &data
}

// Interruption returns the typed interruption of a request whose response
// stream ended before its response (FA38a), when err carries the reply
// synthesised for it; otherwise nil.
func Interruption(err error) error {
	if data := synthesised(err); data == nil || data.Interrupted != interruptionMark {
		return nil
	}
	return &Error{Kind: ErrInterrupted, Cause: err, OutcomeUnknown: true,
		Message: "response stream interrupted before the response; execution outcome may be unknown"}
}

// Cancellation returns the context error of a request whose own context ended
// before its response (FA38d), when err carries the reply synthesised for it;
// otherwise nil. It is never an interruption.
func Cancellation(err error) error {
	data := synthesised(err)
	if data == nil || data.Cancelled != interruptionMark {
		return nil
	}
	if data.Reason == "deadline" {
		return context.DeadlineExceeded
	}
	return context.Canceled
}
