// Package recall is the fleet's client for mcp-server-recall.
//
// It replaces mcplib's RecallClient and WaitForRecallServer. The client runs
// on the library's own client and Streamable HTTP transport, so it connects
// dual-era: a modern (2026-07-28) recall stateless, and a legacy recall (every
// server still on go-sdk v1.6.1) through a session after the discovery probe
// falls back.
//
//	client, err := recall.New(recall.Options{Endpoint: url, Name: "magictools"})
//	go func() { _ = client.Run(ctx) }() // connects, and reconnects with backoff
//	defer client.Close()
//	if err := client.WaitReady(startup); err != nil { ... }
//	body, err := client.Get(ctx, recall.Args{"namespace": "sessions", "key": key})
//
// Calls return recall's structuredContent.data as the exact bytes recall sent.
// Unlike mcplib, the client holds no package-global state, never logs to the
// process-wide default logger, saves synchronously within the caller's
// context, and never reports "no result" and "recall down" the same way.
package recall

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// Default reconnect delays.
const (
	DefaultMinBackoff = 100 * time.Millisecond
	DefaultMaxBackoff = 5 * time.Second
)

// maxToolErrorBytes bounds the recall text carried by a ToolError.
const maxToolErrorBytes = 1024

var (
	// ErrUnavailable is returned by a call made while no session is
	// connected: before Run's first connection, or while it reconnects.
	ErrUnavailable = errors.New("recall: unavailable")
	// ErrClosed is returned after Close.
	ErrClosed = errors.New("recall: client closed")
	// ErrRunning is returned by a second concurrent Run.
	ErrRunning = errors.New("recall: already running")
	// ErrNoContent is a result with neither structuredContent nor text.
	ErrNoContent = errors.New("recall: result has no content")
)

// ToolError is a recall tool result with isError set.
type ToolError struct {
	Tool    string
	Message string
}

func (e *ToolError) Error() string {
	return fmt.Sprintf("recall: %s failed: %s", e.Tool, e.Message)
}

// Args are a recall tool's arguments.
type Args = map[string]any

// Options configure a Client. Endpoint and Name are required.
type Options struct {
	// Endpoint is recall's absolute http(s) MCP endpoint.
	Endpoint string
	// Name identifies this client to recall, and is the default server_id
	// of Save.
	Name string
	// Version is this client's version; empty selects "1.0.0".
	Version string
	// HTTPClient carries caller-owned TLS, proxy and timeout policy.
	HTTPClient *http.Client
	// MinBackoff and MaxBackoff bound the delay between connection
	// attempts; zero selects DefaultMinBackoff and DefaultMaxBackoff.
	MinBackoff, MaxBackoff time.Duration
	// Logger receives connection events; nil discards them.
	Logger *slog.Logger
}

func (o Options) validate() error {
	endpoint, err := url.Parse(o.Endpoint)
	if err != nil || endpoint.Host == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.User != nil {
		return errors.New("recall: Endpoint must be an absolute http(s) URL without userinfo")
	}
	if o.Name == "" {
		return errors.New("recall: Name is required")
	}
	if o.MinBackoff < 0 || o.MaxBackoff < 0 {
		return errors.New("recall: backoff must not be negative")
	}
	minimum, maximum := backoffBounds(o)
	if minimum > maximum {
		return errors.New("recall: MinBackoff exceeds MaxBackoff")
	}
	return nil
}

func backoffBounds(o Options) (time.Duration, time.Duration) {
	minimum, maximum := o.MinBackoff, o.MaxBackoff
	if minimum == 0 {
		minimum = DefaultMinBackoff
	}
	if maximum == 0 {
		maximum = max(DefaultMaxBackoff, minimum)
	}
	return minimum, maximum
}

// nextBackoff doubles the previous delay from the minimum, capped at the
// maximum.
func nextBackoff(previous time.Duration, o Options) time.Duration {
	minimum, maximum := backoffBounds(o)
	if previous < minimum {
		return minimum
	}
	return min(2*previous, maximum)
}

// Client is a recall connection that reconnects while Run is active. Its
// methods are safe for concurrent use.
type Client struct {
	options Options
	client  *mcp.Client
	logger  *slog.Logger
	closing chan struct{}

	// sleep waits out one reconnect delay; tests replace it to observe the
	// delays without sleeping.
	sleep func(context.Context, time.Duration) error

	mu      sync.Mutex
	session *mcp.ClientSession
	served  *atomic.Bool  // set once the current session answers a call
	lost    chan struct{} // closed when the current session fails a call
	ready   chan struct{} // closed while a session is connected
	running bool
	closed  bool
}

// sleep waits for delay or ctx, whichever ends first.
func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// New validates options and returns an unconnected client; Run connects it.
func New(options Options) (*Client, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	if options.Version == "" {
		options.Version = "1.0.0"
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: options.Name, Version: options.Version}})
	if err != nil {
		return nil, err
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Client{options: options, client: client, logger: logger, sleep: sleep, closing: make(chan struct{}), ready: make(chan struct{})}, nil
}

// Run connects to recall and keeps a session until ctx ends or Close is
// called, reconnecting with bounded exponential backoff after a failed
// attempt or a lost session. The delay returns to MinBackoff only after a
// session has answered a call: a server that accepts connections and then
// fails every call is retried with growing delays, not at MinBackoff forever.
// It returns ctx's error, ErrClosed after Close, or ErrRunning when another
// Run is active.
func (c *Client) Run(ctx context.Context) error {
	c.mu.Lock()
	switch {
	case c.closed:
		c.mu.Unlock()
		return ErrClosed
	case c.running:
		c.mu.Unlock()
		return ErrRunning
	}
	c.running = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.running = false
		c.mu.Unlock()
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-c.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	delay := time.Duration(0)
	for {
		session, err := c.connect(ctx)
		if err == nil {
			// An accepted connection proves nothing about the server; a call
			// it answered does.
			if c.serve(ctx, session) {
				delay = 0
			}
		} else if ctx.Err() == nil {
			c.logger.Debug("recall connection attempt failed", "endpoint", c.options.Endpoint, "error", err)
		}
		if ctx.Err() != nil {
			return c.stopped(ctx)
		}
		delay = nextBackoff(delay, c.options)
		if c.sleep(ctx, delay) != nil {
			return c.stopped(ctx)
		}
	}
}

func (c *Client) stopped(ctx context.Context) error {
	select {
	case <-c.closing:
		return ErrClosed
	default:
		return ctx.Err()
	}
}

func (c *Client) connect(ctx context.Context) (*mcp.ClientSession, error) {
	handle, err := transport.HTTPClient(c.options.Endpoint, &transport.HTTPClientOptions{Client: c.options.HTTPClient})
	if err != nil {
		return nil, err
	}
	return c.client.Connect(ctx, handle)
}

// serve offers session to callers until it ends, a call finds it failed, or
// ctx ends. It reports whether the session answered at least one call.
func (c *Client) serve(ctx context.Context, session *mcp.ClientSession) bool {
	lost := make(chan struct{})
	served := &atomic.Bool{}
	c.mu.Lock()
	if c.closed {
		// Close won the race with this connection; never offer it.
		c.mu.Unlock()
		_ = session.Close()
		return false
	}
	c.session, c.served, c.lost = session, served, lost
	close(c.ready)
	c.mu.Unlock()
	c.logger.Info("recall connected", "endpoint", c.options.Endpoint, "session", session.ID())
	ended := make(chan struct{})
	go func() {
		_ = session.Wait(ctx)
		close(ended)
	}()
	select {
	case <-ctx.Done():
	case <-lost:
		c.logger.Warn("recall session lost; reconnecting", "endpoint", c.options.Endpoint)
	case <-ended:
		c.logger.Warn("recall session ended; reconnecting", "endpoint", c.options.Endpoint, "error", session.Err())
	}
	c.withdraw(session)
	_ = session.Close()
	return served.Load()
}

// withdraw stops offering session to new calls, once.
func (c *Client) withdraw(session *mcp.ClientSession) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != session {
		return
	}
	c.session = nil
	close(c.lost)
	c.ready = make(chan struct{})
}

// Ready reports whether a session is connected now.
func (c *Client) Ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session != nil
}

// WaitReady blocks until a session is connected, ctx ends, or the client is
// closed. It replaces mcplib's WaitForRecallServer polling loop; bound it
// with ctx. Run must be active for a session to appear.
func (c *Client) WaitReady(ctx context.Context) error {
	for {
		c.mu.Lock()
		closed, connected, ready := c.closed, c.session != nil, c.ready
		c.mu.Unlock()
		switch {
		case closed:
			return ErrClosed
		case connected:
			return nil
		}
		select {
		case <-ready:
		case <-c.closing:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Close ends Run and the current session. Later calls return ErrClosed.
// It is safe to call more than once.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.closing)
	session := c.session
	if session != nil {
		c.session = nil
		close(c.lost)
	}
	c.mu.Unlock()
	if session != nil {
		return session.Close()
	}
	return nil
}

// Call invokes one recall tool on the current session. It returns
// structuredContent's data member when the result has one, the whole
// structuredContent otherwise, and else the first non-empty text block; each
// as the exact bytes recall sent. A result with isError is a *ToolError. With
// no session it returns ErrUnavailable at once; a call that finds the session
// failed also withdraws it, so Run reconnects.
func (c *Client) Call(ctx context.Context, tool string, args Args) ([]byte, error) {
	c.mu.Lock()
	closed, session, served := c.closed, c.session, c.served
	c.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	if session == nil {
		return nil, ErrUnavailable
	}
	result, err := session.CallTool(ctx, tool, args)
	if err != nil {
		if ctx.Err() == nil && lostSession(ctx, session, err) {
			c.withdraw(session)
			return nil, fmt.Errorf("%w: %s: %w", ErrUnavailable, tool, err)
		}
		return nil, fmt.Errorf("recall: %s: %w", tool, err)
	}
	// The server answered, even if with a tool error: the session works.
	served.Store(true)
	return extract(tool, result)
}

// lostSession reports a call failure that the session will not recover
// from. A failed transport or an ended connection is lost outright: the core
// classifies an HTTP 5xx without a JSON-RPC error body (recall restarting
// answers a plain 503) as ErrTransport. Any other failure, such as a JSON-RPC
// error reply (also when carried by a 5xx), is ambiguous. The session's
// era-agnostic liveness probe decides: a server that answers keeps the
// session in service.
func lostSession(ctx context.Context, session *mcp.ClientSession, err error) bool {
	if session.Err() != nil || errors.Is(err, mcp.ErrTransport) || errors.Is(err, transport.ErrInterrupted) {
		return true
	}
	return session.Probe(ctx) != nil && ctx.Err() == nil
}

func extract(tool string, result *p.CallToolResult) ([]byte, error) {
	if failed, _ := result.IsError.Get(); failed {
		message := firstText(result)
		if message == "" {
			message = "unknown error"
		}
		if len(message) > maxToolErrorBytes {
			message = message[:maxToolErrorBytes] + "…"
		}
		return nil, &ToolError{Tool: tool, Message: message}
	}
	if structured, ok := result.StructuredContent.Get(); ok {
		var members map[string]jsontext.Value
		if json.Unmarshal(structured, &members) == nil {
			if data, ok := members["data"]; ok {
				return []byte(data), nil
			}
		}
		return []byte(structured.Clone()), nil
	}
	if text := firstText(result); text != "" {
		return []byte(text), nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNoContent, tool)
}

func firstText(result *p.CallToolResult) string {
	for _, block := range result.Content {
		if text, err := block.AsTextContent(); err == nil && text.Text != "" {
			return text.Text
		}
	}
	return ""
}

// Get calls recall's get tool.
func (c *Client) Get(ctx context.Context, args Args) ([]byte, error) {
	return c.Call(ctx, "get", args)
}

// List calls recall's list tool.
func (c *Client) List(ctx context.Context, args Args) ([]byte, error) {
	return c.Call(ctx, "list", args)
}

// Search calls recall's search tool.
func (c *Client) Search(ctx context.Context, args Args) ([]byte, error) {
	return c.Call(ctx, "search", args)
}

// Metrics calls recall's get_metrics tool.
func (c *Client) Metrics(ctx context.Context) ([]byte, error) {
	return c.Call(ctx, "get_metrics", nil)
}

// Record is one save_to_recall entry. ServerID, ProjectID and Outcome are
// required by recall and default to the client's Name, "global" and "saved".
// Other empty fields are not sent. State is encoded as JSON into state_data;
// nil, or a value encoding to null, is sent as "{}".
type Record struct {
	ServerID, ProjectID, Outcome        string
	SessionID, Namespace, Key, Category string
	Model, TraceContext                 string
	TokenSpend                          int
	State                               any
}

// Save writes record with save_to_recall and waits for recall's answer
// within ctx. It replaces mcplib's fire-and-forget telemetry queue: a caller
// that must not wait runs Save in its own bounded worker.
func (c *Client) Save(ctx context.Context, record Record) error {
	state := []byte("{}")
	if record.State != nil {
		encoded, err := json.Marshal(record.State)
		if err != nil {
			return fmt.Errorf("recall: save state: %w", err)
		}
		if string(encoded) != "null" {
			state = encoded
		}
	}
	args := Args{
		"server_id":  or(record.ServerID, c.options.Name),
		"project_id": or(record.ProjectID, "global"),
		"outcome":    or(record.Outcome, "saved"),
		"state_data": string(state),
	}
	for key, value := range map[string]string{"session_id": record.SessionID, "namespace": record.Namespace, "key": record.Key,
		"category": record.Category, "model": record.Model, "trace_context": record.TraceContext} {
		if value != "" {
			args[key] = value
		}
	}
	if record.TokenSpend != 0 {
		args["token_spend"] = record.TokenSpend
	}
	_, err := c.Call(ctx, "save_to_recall", args)
	return err
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
