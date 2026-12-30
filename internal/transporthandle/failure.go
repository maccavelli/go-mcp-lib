package transporthandle

import (
	"context"
	"errors"
	"io"
	"sync"
)

// Failure retains the first terminal cause and closes the original connection.
// Callbacks run without its lock and may reenter Err or Close safely.
type Failure struct {
	mu           sync.Mutex
	err          error
	done         chan struct{}
	finished     bool
	closer       io.Closer
	attached     bool
	closeErr     error
	emit         func(context.Context, []byte) error
	peerDone     chan struct{}
	peerEnded    bool
	localClosing bool
	// closeStarted marks the carrier's own close as begun (0029 R2).
	closeStarted bool
	// replies is the reply ledger (0029 R31, R47); it closes when the failure
	// finishes. exchanges is the HTTP handler's index of live legacy
	// exchanges, set on every failure an HTTP exchange creates (R48).
	replies   *replyLedger
	exchanges *exchangeIndex
	// tracksReplies marks a server carrier (0029 R49); ownSignal is the
	// ledger's change channel when no exchange index owns it.
	tracksReplies bool
	ownSignal     *replySignal
	// expired is set, once, when the server no longer knows a legacy session
	// (0029 R64): no operation is admitted from then on, and drained closes
	// once those admitted before have finished. expiring closes with it.
	expired    error
	operations int
	expiring   chan struct{}
	drained    chan struct{}
	// requests ends when a client close ends the session's pending HTTP
	// requests (0029 R66).
	requests    context.Context
	endRequests context.CancelFunc
}

// NewFailure constructs one connection/operation's failure state.
func NewFailure() *Failure {
	requests, endRequests := context.WithCancel(context.Background())
	return &Failure{done: make(chan struct{}), peerDone: make(chan struct{}), expiring: make(chan struct{}), drained: make(chan struct{}),
		requests: requests, endRequests: endRequests}
}

// Attach handles a failure that may have happened before Connect returned.
func (f *Failure) Attach(closer io.Closer) {
	f.mu.Lock()
	if f.attached {
		f.mu.Unlock()
		return
	}
	f.attached = true
	if f.err == nil {
		f.closer = closer
		closer = nil
	}
	f.mu.Unlock()
	if closer != nil {
		f.recordClose(closer.Close())
	}
}

// Fail records an immutable first cause before terminating its source.
func (f *Failure) Fail(err error) error {
	if f == nil || err == nil {
		return err
	}
	f.record(err)
	return f.Err()
}

// record is the observer form: the error is retained for Err/Wait callers.
func (f *Failure) record(err error) {
	if f == nil || err == nil {
		return
	}
	f.mu.Lock()
	if f.err == nil {
		f.err = err
	}
	f.emit = nil
	if !f.finished {
		f.finished = true
		close(f.done)
	}
	closer := f.closer
	f.closer = nil
	replies := f.replies
	f.mu.Unlock()
	// The carrier is ending: no pending reply can be written (0029 R31).
	if replies != nil {
		replies.close()
	}
	if closer != nil {
		f.recordClose(closer.Close())
	}
}

func (f *Failure) recordClose(err error) {
	if err != nil {
		f.mu.Lock()
		f.closeErr = errors.Join(f.closeErr, err)
		f.mu.Unlock()
	}
}

// Finish marks an ordinary closed connection without inventing an error.
func (f *Failure) Finish(err error) {
	if err != nil {
		f.record(err)
		return
	}
	f.mu.Lock()
	f.emit = nil
	f.closer = nil
	if !f.finished {
		f.finished = true
		close(f.done)
	}
	replies := f.replies
	f.mu.Unlock()
	if replies != nil {
		replies.close()
	}
}

// Err returns the retained cause, independently of SDK EOF/retry wording.
func (f *Failure) Err() error {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closeErr != nil {
		return errors.Join(f.err, f.closeErr)
	}
	return f.err
}

// Done closes on interruption, corruption or ordinary session termination.
func (f *Failure) Done() <-chan struct{} { return f.done }

// BeginShutdown distinguishes local carrier closure from an unexpected IO cut.
func (f *Failure) BeginShutdown() {
	f.mu.Lock()
	f.localClosing = true
	f.mu.Unlock()
}

// MarkCloseStarted records that the carrier's own close has begun (0029 R2):
// a stream carrier's reader close, or an HTTP client's session DELETE.
func (f *Failure) MarkCloseStarted() {
	if f == nil {
		return
	}
	f.mu.Lock()
	f.closeStarted = true
	f.mu.Unlock()
}

// AbortUnlessCloseStarted is a client close's drain-bound decision (0029 R2),
// taken under the failure's lock and never by comparing clocks: it reports
// true when the carrier's own close has not started, so the caller aborts
// the carrier; false when it has, so the caller waits for that close. A
// close-started mark set after the decision changes nothing.
func (f *Failure) AbortUnlessCloseStarted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.closeStarted
}

// Admit registers one operation of a client session until done is called,
// which must happen once. After Expire it refuses with the expiry error.
func (f *Failure) Admit() (done func(), err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.expired != nil {
		return nil, f.expired
	}
	f.operations++
	return f.release, nil
}

func (f *Failure) release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operations--
	if f.operations == 0 && f.expired != nil {
		close(f.drained)
	}
}

// Expire marks the session as unknown to its server without failing it: the
// caller fails it once the returned channel closes, which is when every
// operation admitted before has finished. The first error is retained.
func (f *Failure) Expire(err error) <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.expired == nil {
		f.expired = err
		close(f.expiring)
		if f.operations == 0 {
			close(f.drained)
		}
	}
	return f.drained
}

// Expired returns the expiry error, or nil.
func (f *Failure) Expired() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.expired
}

// Expiring closes once the session has been found expired.
func (f *Failure) Expiring() <-chan struct{} { return f.expiring }

// EndRequests ends every request of the session still pending in an HTTP
// transport: a POST awaiting its response headers, a JSON reply body being
// read, an SSE response stream (0029 R66). A client close calls it after its
// drain bound has recorded the abort, so each such call returns the session's
// closed error.
func (f *Failure) EndRequests() {
	if f != nil {
		f.endRequests()
	}
}

// requestsEnded is done once EndRequests has been called.
func (f *Failure) requestsEnded() context.Context { return f.requests }

// LocalClosing reports a committed local shutdown intent.
func (f *Failure) LocalClosing() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.localClosing
}

// PeerEOF records loss of incoming stdio without declaring active work complete.
func (f *Failure) PeerEOF() {
	f.mu.Lock()
	if !f.peerEnded {
		f.peerEnded = true
		close(f.peerDone)
	}
	f.mu.Unlock()
}

// PeerDone signals input EOF so the runtime can cancel its own active handlers.
func (f *Failure) PeerDone() <-chan struct{} { return f.peerDone }
