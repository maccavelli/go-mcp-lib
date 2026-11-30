package transporthandle

import (
	"context"
	"errors"
	"io"
	"sync"
)

// Gate serializes a carrier's writes and lifecycle transitions. Its zero value
// is usable; Lock observes cancellation before granting the caller ownership.
type Gate struct {
	once  sync.Once
	token chan struct{}
}

// Lock acquires the gate or returns the caller's cancellation cause.
func (g *Gate) Lock(ctx context.Context) error {
	g.once.Do(func() { g.token = make(chan struct{}, 1) })
	select {
	case g.token <- struct{}{}:
		if err := ctx.Err(); err != nil {
			g.Unlock()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Unlock releases a held gate. Unlocking without ownership is a programming error.
func (g *Gate) Unlock() {
	select {
	case <-g.token:
	default:
		panic("transport: unlock of an unlocked gate")
	}
}

// BindEmitter attaches the owned carrier without replacing its SDK connection.
func (f *Failure) BindEmitter(emit func(context.Context, []byte) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.finished {
		f.emit = emit
	}
}

// Emit writes one already-schema-validated message through the bound guard.
func (f *Failure) Emit(ctx context.Context, body []byte) error {
	if f == nil {
		return io.ErrClosedPipe
	}
	f.mu.Lock()
	emit, finished := f.emit, f.finished
	f.mu.Unlock()
	if err := f.Err(); err != nil {
		return err
	}
	if emit == nil || finished {
		return io.ErrClosedPipe
	}
	return emit(ctx, body)
}

func commitEmission(ctx context.Context, write func() error, abort func(error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	joined := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { abort(ctx.Err()); close(joined) })
	err := write()
	if !stop() {
		<-joined
		err = errors.Join(err, ctx.Err())
	}
	if err != nil {
		return &Error{Kind: ErrInterrupted, Cause: err, Message: "notification emission interrupted; outcome may be unknown", OutcomeUnknown: true}
	}
	return nil
}
