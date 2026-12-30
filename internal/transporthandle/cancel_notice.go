package transporthandle

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// cancelNoticeTimeout bounds the library's own notifications/cancelled POST
// (FA38d-1).
const cancelNoticeTimeout = 5 * time.Second

// cancelClaimsBound is how many sent notices a connection remembers; a
// duplicate from go-sdk follows the library's own within moments.
const cancelClaimsBound = 256

// cancelClaims remembers the request IDs whose notifications/cancelled has
// been sent, so that each request is named once (FA38d-1), whether the library
// or go-sdk sends first. The oldest IDs are forgotten past the bound.
type cancelClaims struct {
	mu    sync.Mutex
	seen  map[string]bool
	order []string
}

// claim reports whether the notice for id may be sent: true the first time.
func (c *cancelClaims) claim(id json.RawMessage) bool {
	key := idKey(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen[key] {
		return false
	}
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	c.seen[key] = true
	c.order = append(c.order, key)
	if len(c.order) > cancelClaimsBound {
		delete(c.seen, c.order[0])
		c.order = c.order[1:]
	}
	return true
}

// cancelledRequest returns the request ID a notifications/cancelled body
// names, or nil.
func cancelledRequest(body []byte) json.RawMessage {
	var notice struct {
		Params struct {
			RequestID json.RawMessage `json:"requestId"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &notice) != nil || len(notice.Params.RequestID) == 0 {
		return nil
	}
	return notice.Params.RequestID
}

// cancelRequest tells a legacy server that the request with the given ID was
// abandoned because its own HTTP context ended (FA38d-1), so the server stops
// its work and a later DELETE does not wait behind it. go-sdk sends this
// notice only when the caller's context ended, never for the application
// client's Timeout; the claim keeps the request to one notice either way. A
// nil id, a response to a server request, is never named. A modern connection
// gets none: a closed stream already cancels (EI14).
//
// The ID is claimed on the caller's path, so go-sdk's own notice that follows
// is answered locally; the POST is sent off it, as go-sdk sends its own, so a
// slow or stalled server never delays the call's return or Close. The POST is
// best effort, through the application's client, and bounded: it ends after
// cancelNoticeTimeout or when the session ends, whichever is first.
func (t *checkedRoundTripper) cancelRequest(request *http.Request, id json.RawMessage, cause error) {
	// An expired session is not told: its server no longer knows it (0029 R64).
	if id == nil || t.get == nil || !t.era.Legacy() || t.failure.Expired() != nil || !t.cancels.claim(id) {
		return
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled",
		"params": map[string]any{"requestId": id, "reason": cause.Error()}})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(request.Context()), cancelNoticeTimeout)
	notice, err := http.NewRequestWithContext(ctx, http.MethodPost, request.URL.String(), bytes.NewReader(body))
	if err != nil {
		cancel()
		return
	}
	notice.Header = request.Header.Clone()
	notice.Host = request.Host
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		response, err := t.get.Do(notice)
		if err != nil {
			return
		}
		reply, _ := io.ReadAll(io.LimitReader(response.Body, int64(t.limits.frame)))
		_ = response.Body.Close()
		select {
		case <-t.failure.Done():
			return
		default:
		}
		if t.sessionRequest(notice, response.StatusCode) && !errorResponse(reply) {
			// 0029 R65: the server no longer knows the session; as for any other
			// 404, no new operation is admitted and those in flight finish.
			_, _ = t.expire(&Error{Kind: sdk.ErrSessionMissing, Message: "legacy session expired: the library's cancel notice was answered HTTP 404"})
		}
	}()
	go func() {
		defer cancel()
		select {
		case <-sent:
		case <-t.failure.Done():
			// The session ended: the notice is abandoned, not waited for.
			cancel()
			<-sent
		}
	}()
}

// acceptedLocally answers a notice the library already sent for that request
// (FA38d-1), as a server accepts a notification, without sending it again.
func acceptedLocally(request *http.Request) *http.Response {
	return &http.Response{StatusCode: http.StatusAccepted, Status: "202 Accepted", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, Body: http.NoBody, Request: request}
}
