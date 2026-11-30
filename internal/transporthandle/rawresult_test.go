package transporthandle

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// FA25: the outbound guard strips the private marker, binds the frame's ID,
// and keeps the exact result of the matching response only.
func TestRawResultsStripAndRecord(t *testing.T) {
	store := NewRawResults()
	marker := store.Expect()
	frame := []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"x","arguments":{"n":9007199254740993,"s":"<&>"},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","` + RawResultMeta + `":"` + marker + `"}}}`)
	stripped, err := store.strip(frame)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stripped), RawResultMeta) || !strings.Contains(string(stripped), `"n":9007199254740993`) || !strings.Contains(string(stripped), `"s":"<&>"`) {
		t.Errorf("FAIL stripped frame: %s", stripped)
	}
	if !strings.Contains(string(stripped), `"io.modelcontextprotocol/protocolVersion":"2026-07-28"`) {
		t.Errorf("FAIL other _meta members lost: %s", stripped)
	}
	other := []byte(`{"jsonrpc":"2.0","id":8,"result":{"structuredContent":{"n":1}}}`)
	store.record(mustEnvelope(t, other), other)
	response := []byte(`{"jsonrpc":"2.0","id":7,"result":{"resultType":"complete","content":[],"structuredContent":{"n":9007199254740993}}}`)
	store.record(mustEnvelope(t, response), response)
	exact, ok := store.Take(marker)
	if !ok || string(exact) != `{"resultType":"complete","content":[],"structuredContent":{"n":9007199254740993}}` {
		t.Errorf("FAIL recorded result: %s %v", exact, ok)
	}
	if _, ok := store.Take(marker); ok {
		t.Error("FAIL marker taken twice")
	}
	// A response that arrives after its caller gave up is dropped.
	late := store.Expect()
	lateFrame := []byte(`{"jsonrpc":"2.0","id":9,"method":"tools/list","params":{"_meta":{"` + RawResultMeta + `":"` + late + `"}}}`)
	if stripped, err := store.strip(lateFrame); err != nil || strings.Contains(string(stripped), "_meta") {
		t.Errorf("FAIL marker-only _meta not removed: %s %v", stripped, err)
	}
	store.Take(late)
	lateResponse := []byte(`{"jsonrpc":"2.0","id":9,"result":{}}`)
	store.record(mustEnvelope(t, lateResponse), lateResponse)
	if len(store.byID) != 0 || len(store.pending) != 0 {
		t.Errorf("FAIL store retained entries: %d %d", len(store.byID), len(store.pending))
	}
}

// Frames without a marker, or with malformed members around it, pass
// unchanged; a nil store is inert.
func TestRawResultsPassThrough(t *testing.T) {
	var absent *RawResults
	if absent.Expect() != "" {
		t.Error("FAIL nil store issued a marker")
	}
	if _, ok := absent.Take("x"); ok {
		t.Error("FAIL nil store returned a result")
	}
	plain := []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if out, err := absent.strip(plain); err != nil || string(out) != string(plain) {
		t.Errorf("FAIL nil store altered a frame: %s %v", out, err)
	}
	store := NewRawResults()
	for _, frame := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"m","params":"` + RawResultMeta + `"}`,
		`{"jsonrpc":"2.0","id":1,"method":"m","params":{"_meta":"` + RawResultMeta + `"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"m","params":{"_meta":{"other":"` + RawResultMeta + `"}}}`,
	} {
		if out, err := store.strip([]byte(frame)); err != nil || string(out) != frame {
			t.Errorf("FAIL frame altered: %s -> %s %v", frame, out, err)
		}
	}
	if _, err := store.strip([]byte(`{"broken ` + RawResultMeta)); err == nil {
		t.Error("FAIL malformed marked frame accepted")
	}
}

// FA21: an oversized frame's prefix still identifies a response and its ID.
func TestOversizeHead(t *testing.T) {
	cases := []struct {
		prefix   string
		id       string
		response bool
	}{
		{`{"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"xxxx`, `7`, true},
		{`{"jsonrpc":"2.0","id":"a","error":{"code":1,"message":"xx`, `"a"`, true},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"x":"yyy`, `3`, false},
		{`{"jsonrpc":"2.0","method":"notifications/progress","params":{"x":"yyy`, ``, false},
		{`{"jsonrpc":"2.0","result":{}`, ``, false},
		{`[1,2`, ``, false},
		{`{"jsonrpc":"2.0","id":`, ``, false},
		{`{"extra":{"nested":[1,2,3]},"id":5,"result":{"a`, `5`, true},
	}
	for _, tc := range cases {
		id, response := oversizeHead([]byte(tc.prefix))
		if string(id) != tc.id || response != tc.response {
			t.Errorf("FAIL %s: id=%s response=%v", tc.prefix, id, response)
		}
	}
	var reply struct {
		ID    json.RawMessage `json:"id"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(oversizeReply(json.RawMessage(`"q"`)), &reply); err != nil || string(reply.ID) != `"q"` || reply.Error.Code != -32603 {
		t.Errorf("FAIL oversize reply: %+v %v", reply, err)
	}
	if err := oversizeLimitError(); !errors.Is(err, ErrLimit) || !errors.Is(err, rejectedByTransport) {
		t.Errorf("FAIL oversize error classification: %v", err)
	}
}

func mustEnvelope(t *testing.T, body []byte) *envelope {
	t.Helper()
	message, err := limits{frame: 1 << 20, event: 1 << 20, depth: 64}.check(body, nil, false)
	if err != nil {
		var loose envelope
		if json.Unmarshal(body, &loose) != nil {
			t.Fatal(err)
		}
		return &loose
	}
	return message
}
