package transporthandle

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// replyEntry is one begun reply-ledger entry (0029 R31, R47): an inbound call
// whose reply has not been written. Done closes when a guarded writer marks a
// reply with the entry's key as written, when a cancel for the call is read
// (R55), or when the ledger's carrier closes.
type replyEntry struct {
	done chan struct{}
}

// Done closes once the entry has ended.
func (e *replyEntry) Done() <-chan struct{} { return e.done }

// replySignal is a change channel shared by the ledgers a wait scans: every
// begin, end, ledger close and index change closes the current channel and
// installs a new one, so a wait that read the channel before scanning cannot
// miss a change. It holds no timer and reads no clock (R49).
type replySignal struct {
	mu sync.Mutex
	ch chan struct{}
}

func newReplySignal() *replySignal { return &replySignal{ch: make(chan struct{})} }

func (s *replySignal) channel() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ch
}

func (s *replySignal) raise() {
	s.mu.Lock()
	close(s.ch)
	s.ch = make(chan struct{})
	s.mu.Unlock()
}

// replyLedger counts begun entries per key (R47). A mark or a cancel ends the
// oldest pending entry of its key and is dropped when none is pending; close
// ends every pending entry and makes later begins return an ended entry.
type replyLedger struct {
	mu      sync.Mutex
	pending map[string][]*replyEntry
	closed  bool
	signal  *replySignal
	// endedByClose counts entries a close ended, so a test can tell a mark
	// from a close (R31, R48).
	endedByClose int
}

func newReplyLedger(closed bool, signal *replySignal) *replyLedger {
	return &replyLedger{pending: map[string][]*replyEntry{}, closed: closed, signal: signal}
}

// begin starts one entry for key; on a closed ledger the entry is returned
// already ended.
func (l *replyLedger) begin(key string) *replyEntry {
	l.mu.Lock()
	entry := &replyEntry{done: make(chan struct{})}
	if l.closed {
		close(entry.done)
		l.mu.Unlock()
		return entry
	}
	l.pending[key] = append(l.pending[key], entry)
	l.mu.Unlock()
	l.signal.raise()
	return entry
}

// endOldest ends the oldest pending entry of key; with none pending nothing
// is remembered (R47, R55).
func (l *replyLedger) endOldest(key string) {
	l.mu.Lock()
	queue := l.pending[key]
	if len(queue) == 0 {
		l.mu.Unlock()
		return
	}
	entry := queue[0]
	if len(queue) == 1 {
		delete(l.pending, key)
	} else {
		l.pending[key] = queue[1:]
	}
	close(entry.done)
	l.mu.Unlock()
	l.signal.raise()
}

// mark records that a reply with key was written: it ends the oldest pending
// entry of key, and is dropped when none is pending (R47).
func (l *replyLedger) mark(key string) { l.endOldest(key) }

// cancel records that the client cancelled the call with key (R55): it ends
// the oldest pending entry of key, and is dropped when none is pending.
func (l *replyLedger) cancel(key string) { l.endOldest(key) }

// close ends every pending entry: the carrier is gone, so no reply can be
// written.
func (l *replyLedger) close() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	for _, queue := range l.pending {
		for _, entry := range queue {
			close(entry.done)
			l.endedByClose++
		}
	}
	l.pending = map[string][]*replyEntry{}
	l.mu.Unlock()
	l.signal.raise()
}

// pendingCount reports the entries not yet ended.
func (l *replyLedger) pendingCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	count := 0
	for _, queue := range l.pending {
		count += len(queue)
	}
	return count
}

// ReplyKey is the ledger key of a JSON-RPC request ID as go-sdk reads it (an
// int64 or a string), JSON-encoded.
func ReplyKey(id any) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(id) != nil {
		return ""
	}
	return string(bytes.TrimSuffix(out.Bytes(), []byte{'\n'}))
}

// replyKey is the ledger key of an ID read from a frame, by go-sdk's own
// reading of it (0029 R50): the raw bytes are wrapped in a minimal call and
// decoded with the public DecodeMessage both go-sdk read paths use. Only a
// request with a valid ID has a key, so a null, absent, boolean, object or
// array ID begins and marks nothing. One function keys begin, mark and
// cancel, so it follows whatever go-sdk the module pins.
func replyKey(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	wrapped := make([]byte, 0, len(raw)+48)
	wrapped = append(wrapped, `{"jsonrpc":"2.0","id":`...)
	wrapped = append(wrapped, raw...)
	wrapped = append(wrapped, `,"method":"k"}`...)
	message, err := jsonrpc.DecodeMessage(wrapped)
	if err != nil {
		return "", false
	}
	request, ok := message.(*jsonrpc.Request)
	if !ok || !request.ID.IsValid() {
		return "", false
	}
	key := ReplyKey(request.ID.Raw())
	return key, key != ""
}

// exchangeIndex lists a handler's live HTTP exchanges by session ID (R48 as
// amended). Only shutdown's wait reads it. It owns the change signal that the
// ledgers of those exchanges raise, so one wait covers all of them.
type exchangeIndex struct {
	mu     sync.Mutex
	live   map[string]map[*Failure]struct{}
	signal *replySignal
}

func newExchangeIndex() *exchangeIndex {
	return &exchangeIndex{live: map[string]map[*Failure]struct{}{}, signal: newReplySignal()}
}

func (x *exchangeIndex) publish(session string, failure *Failure) {
	x.mu.Lock()
	if x.live[session] == nil {
		x.live[session] = map[*Failure]struct{}{}
	}
	x.live[session][failure] = struct{}{}
	x.mu.Unlock()
	x.signal.raise()
}

func (x *exchangeIndex) retire(session string, failure *Failure) {
	x.mu.Lock()
	delete(x.live[session], failure)
	if len(x.live[session]) == 0 {
		delete(x.live, session)
	}
	x.mu.Unlock()
	x.signal.raise()
}

func (x *exchangeIndex) failures(session string) []*Failure {
	x.mu.Lock()
	defer x.mu.Unlock()
	out := make([]*Failure, 0, len(x.live[session]))
	for failure := range x.live[session] {
		out = append(out, failure)
	}
	return out
}

// TrackReplies marks the failure as a server carrier's: its reader and its
// exchange begin reply-ledger entries for the calls they admit (0029 R49). A
// client carrier never calls it.
func (f *Failure) TrackReplies() {
	if f == nil {
		return
	}
	f.mu.Lock()
	f.tracksReplies = true
	f.mu.Unlock()
}

func (f *Failure) tracking() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tracksReplies
}

// replySignalLocked is the change channel owner of this failure's ledger: the
// handler's index when the failure belongs to an HTTP exchange, else its own.
// f.mu is held.
func (f *Failure) replySignalLocked() *replySignal {
	if f.exchanges != nil {
		return f.exchanges.signal
	}
	if f.ownSignal == nil {
		f.ownSignal = newReplySignal()
	}
	return f.ownSignal
}

// ledger returns the failure's own reply ledger, created closed once the
// failure has finished.
func (f *Failure) ledger() *replyLedger {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.replies == nil {
		f.replies = newReplyLedger(f.finished, f.replySignalLocked())
	}
	return f.replies
}

// beginCall begins one entry for a call read with raw as its ID (R49, R50).
func (f *Failure) beginCall(raw json.RawMessage) {
	if key, ok := replyKey(raw); ok {
		f.ledger().begin(key)
	}
}

// observeInbound is the server-carrier stream reader's view of an admitted
// frame (R49, R51, R55): a call begins an entry; a cancel ends the oldest
// pending entry of the call it names; nothing else does anything.
func (f *Failure) observeInbound(message *envelope) {
	hasID := len(message.ID) != 0 && string(message.ID) != "null"
	switch {
	case message.Method == "notifications/cancelled" && !hasID:
		if key, ok := replyKey(message.Params["requestId"]); ok {
			f.ledger().cancel(key)
		}
	case message.Method != "" && message.Method != "subscriptions/listen" && hasID:
		f.beginCall(message.ID)
	}
}

// markReply records that a reply with the wire ID raw was written; with no
// ledger nothing was ever begun, so nothing is computed.
func (f *Failure) markReply(raw json.RawMessage) {
	if f == nil || len(raw) == 0 {
		return
	}
	f.mu.Lock()
	ledger := f.replies
	f.mu.Unlock()
	if ledger == nil {
		return
	}
	if key, ok := replyKey(raw); ok {
		ledger.mark(key)
	}
}

// AwaitReplies waits until no reply-ledger entry is pending in the failure's
// own ledger and, when the failure carries the handler's index and sessionID
// is not empty, in the ledgers of every live exchange indexed under
// sessionID (0029 R30, R49). It returns true then, and false when ctx ends
// first. onPending, when not nil, is called once, the first time an entry is
// found pending. The wait selects on a change channel beside ctx.Done and
// holds no timer.
func (f *Failure) AwaitReplies(ctx context.Context, sessionID string, onPending func()) bool {
	if f == nil {
		return true
	}
	f.mu.Lock()
	signal := f.replySignalLocked()
	f.mu.Unlock()
	told := false
	for {
		changed := signal.channel()
		if !f.anyPending(sessionID) {
			return true
		}
		if !told {
			told = true
			if onPending != nil {
				onPending()
			}
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return false
		}
	}
}

func (f *Failure) anyPending(sessionID string) bool {
	f.mu.Lock()
	own := f.replies
	index := f.exchanges
	f.mu.Unlock()
	if own != nil && own.pendingCount() != 0 {
		return true
	}
	if index == nil || sessionID == "" {
		return false
	}
	for _, exchange := range index.failures(sessionID) {
		exchange.mu.Lock()
		ledger := exchange.replies
		exchange.mu.Unlock()
		if ledger != nil && ledger.pendingCount() != 0 {
			return true
		}
	}
	return false
}
