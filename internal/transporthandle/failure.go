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
}

// NewFailure constructs one connection/operation's failure state.
func NewFailure() *Failure { return &Failure{done: make(chan struct{}), peerDone: make(chan struct{})} }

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
	f.mu.Unlock()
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
	f.mu.Unlock()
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
