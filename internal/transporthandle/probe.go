package transporthandle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ProbeTransport bounds a stream client's server/discover probe (EI08): the
// SDK has no discovery timeout, so after the era's bound a synthetic error
// reply ends the call and the probe selects legacy. A discover reply that
// arrives later is discarded and the chosen era is kept (EI15). HTTP
// transports are returned unchanged: their probe is classified per response
// by the guarded round tripper.
func ProbeTransport(handle Handle, source sdk.Transport) sdk.Transport {
	if handle.state == nil || !handle.state.stream || handle.state.era == nil {
		return source
	}
	return &probeTransport{source: source, era: handle.state.era, state: handle.state}
}

type probeTransport struct {
	source sdk.Transport
	era    *Era
	state  *connection
}

func (t *probeTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	connection, err := t.source.Connect(ctx)
	if err != nil {
		return nil, err
	}
	// The client side of an SDK stream connection implements no private
	// session or cancellation hooks, so wrapping it preserves SDK behaviour.
	probe := &probeConnection{Connection: connection, era: t.era, timers: map[string]*time.Timer{},
		private: map[string]chan *jsonrpc.Response{}}
	discover := probe.discover
	t.state.discover.Store(&discover)
	return probe, nil
}

type probeConnection struct {
	sdk.Connection
	era      *Era
	mu       sync.Mutex
	timers   map[string]*time.Timer
	private  map[string]chan *jsonrpc.Response
	injected []jsonrpc.Message
	wake     context.CancelFunc
}

var probeSequence atomic.Uint64

func probeID() string { return fmt.Sprintf("go-mcp-lib/probe-%d", probeSequence.Add(1)) }

// Discover sends one server/discover request on an established modern
// session and waits for its reply (FA15). params is the request's encoded
// params object, carrying the session's per-request _meta.
func Discover(ctx context.Context, handle Handle, params []byte) error {
	if handle.state == nil {
		return rejection("probe is unavailable on this transport")
	}
	discover := handle.state.discover.Load()
	if discover == nil {
		return rejection("probe is unavailable on this transport")
	}
	return (*discover)(ctx, params)
}

// discover multiplexes a library-owned probe request over the SDK stream; its
// reply is consumed here and never reaches the SDK's request table.
func (c *probeConnection) discover(ctx context.Context, params []byte) error {
	raw := probeID()
	id, err := jsonrpc.MakeID(raw)
	if err != nil {
		return err
	}
	key := messageKey(id)
	reply := make(chan *jsonrpc.Response, 1)
	c.mu.Lock()
	c.private[key] = reply
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.private, key)
		c.mu.Unlock()
	}()
	if err := c.Connection.Write(ctx, &jsonrpc.Request{ID: id, Method: "server/discover", Params: params}); err != nil {
		return err
	}
	select {
	case response := <-reply:
		if response.Error != nil {
			return response.Error
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func messageKey(id jsonrpc.ID) string {
	body, err := json.Marshal(id.Raw())
	if err != nil {
		return ""
	}
	return string(body)
}

func (c *probeConnection) Write(ctx context.Context, message jsonrpc.Message) error {
	if err := c.Connection.Write(ctx, message); err != nil {
		return err
	}
	// The bound starts once the probe is on the wire; a reply that already
	// arrived has been classified and makes the expiry a no-op.
	if request, ok := message.(*jsonrpc.Request); ok && request.Method == "server/discover" && request.ID.IsValid() {
		key, id := messageKey(request.ID), request.ID
		c.mu.Lock()
		c.timers[key] = time.AfterFunc(c.era.Timeout(), func() { c.expire(key, id) })
		c.mu.Unlock()
	}
	return nil
}

// expire answers an unanswered probe locally, selecting legacy (EI08).
func (c *probeConnection) expire(key string, id jsonrpc.ID) {
	// timedOut retires the probe in the same step (EI15): from here a real
	// reply for key is discarded wherever it is in flight.
	if !c.era.timedOut(key) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.timers, key)
	c.injected = append(c.injected, &jsonrpc.Response{ID: id, Error: &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "server/discover probe timed out"}})
	if c.wake != nil {
		c.wake()
	}
}

func (c *probeConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	for {
		c.mu.Lock()
		if len(c.injected) != 0 {
			message := c.injected[0]
			c.injected = c.injected[1:]
			c.mu.Unlock()
			return message, nil
		}
		readCtx, cancel := context.WithCancel(ctx)
		c.wake = cancel
		c.mu.Unlock()
		message, err := c.Connection.Read(readCtx)
		c.mu.Lock()
		c.wake = nil
		c.mu.Unlock()
		cancel()
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.Canceled) {
				continue // woken to deliver a synthetic probe reply
			}
			return nil, err
		}
		if response, ok := message.(*jsonrpc.Response); ok {
			key := messageKey(response.ID)
			c.mu.Lock()
			if reply := c.private[key]; reply != nil {
				delete(c.private, key)
				c.mu.Unlock()
				reply <- response
				continue
			}
			if timer := c.timers[key]; timer != nil {
				timer.Stop()
				delete(c.timers, key)
			}
			c.mu.Unlock()
			if c.era.discardLate(key) {
				continue // a late discover reply: the chosen era stands
			}
		}
		return message, nil
	}
}

func (c *probeConnection) Close() error {
	c.mu.Lock()
	for key, timer := range c.timers {
		timer.Stop()
		delete(c.timers, key)
	}
	c.mu.Unlock()
	return c.Connection.Close()
}
