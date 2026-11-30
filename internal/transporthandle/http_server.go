package transporthandle

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPServerOptions are owned policy, with no SDK HTTP option alias.
type HTTPServerOptions struct {
	JSONResponse   bool
	Limits         Limits
	TrustedOrigins []string
	Middleware     func(http.Handler) http.Handler
}

func decodedHeader(value string) (string, error) {
	if strings.HasPrefix(value, "=?base64?") && strings.HasSuffix(value, "?=") {
		body, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSuffix(strings.TrimPrefix(value, "=?base64?"), "?="))
		if err != nil {
			return "", rejection("malformed encoded header")
		}
		return string(body), nil
	}
	return value, nil
}

func requestHeaders(request *http.Request, message *envelope) error {
	if message.Method == "" {
		return rejection("HTTP client responses are unavailable")
	}
	if mediaType(request.Header.Get("Content-Type")) != "application/json" {
		return rejection("application/json request required")
	}
	if request.Header.Get("MCP-Protocol-Version") != protocol.ProtocolRevision || request.Header.Get("Mcp-Method") != message.Method {
		return rejection("missing or mismatched revision/method header")
	}
	key := ""
	switch message.Method {
	case "tools/call", "prompts/get":
		key = "name"
	case "resources/read":
		key = "uri"
	}
	if key != "" {
		var name string
		header, err := decodedHeader(request.Header.Get("Mcp-Name"))
		if err != nil || json.Unmarshal(message.Params[key], &name) != nil || name == "" || header != name {
			return rejection("missing or mismatched name header")
		}
	}
	return nil
}

// HTTPHandler composes strict outer validation with the pinned SDK handler.
func HTTPHandler(server *sdk.Server, options *HTTPServerOptions) (http.Handler, error) {
	if server == nil {
		return nil, errors.New("transport: server is required")
	}
	var owned HTTPServerOptions
	if options != nil {
		owned = *options
		owned.TrustedOrigins = append([]string(nil), options.TrustedOrigins...)
	}
	bounds, err := resolveLimits(owned.Limits)
	if err != nil {
		return nil, err
	}
	protection := http.NewCrossOriginProtection()
	for _, origin := range owned.TrustedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}
	next := http.Handler(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless: true, JSONResponse: owned.JSONResponse, MaxRequestBodyBytes: int64(bounds.frame), PropagateRequestCancellation: true,
	}))
	if owned.Middleware != nil {
		next = owned.Middleware(next)
		if next == nil {
			return nil, errors.New("transport: middleware returned nil handler")
		}
	}
	checked := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			writer.Header().Set("Allow", "POST")
			http.Error(writer, "method unavailable", http.StatusMethodNotAllowed)
			return
		}
		if mediaType(request.Header.Get("Content-Type")) != "application/json" {
			http.Error(writer, "application/json required", http.StatusUnsupportedMediaType)
			return
		}
		// net/http owns closing the original incoming request body.
		var borrowed io.ReadCloser
		if request.Body != nil {
			borrowed = io.NopCloser(request.Body)
		}
		body, err := readBody(borrowed, bounds.frame)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrLimit) {
				status = http.StatusRequestEntityTooLarge
			}
			http.Error(writer, "request body rejected", status)
			return
		}
		message, err := bounds.message(body)
		if err == nil {
			err = requestHeaders(request, message)
		}
		if err != nil {
			http.Error(writer, "request rejected", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithCancel(request.Context())
		defer cancel()
		failure := NewFailure()
		guard := &responseGuard{target: writer, header: make(http.Header), limits: bounds, failure: failure, cancel: cancel}
		failure.BindEmitter(guard.emit)
		failure.Attach(httpAbort{writer: writer, cancel: cancel})
		copy := request.Clone(WithFailure(ctx, failure))
		copy.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(guard, copy)
		guard.finish()
	})
	return protection.Handler(checked), nil
}

type responseGuard struct {
	target   http.ResponseWriter
	header   http.Header
	status   int
	sent     bool
	limits   limits
	failure  *Failure
	cancel   context.CancelFunc
	pending  []byte
	mu       Gate
	finished bool
}

type httpAbort struct {
	writer http.ResponseWriter
	cancel context.CancelFunc
}

func (a httpAbort) Close() error {
	a.cancel()
	return http.NewResponseController(a.writer).SetWriteDeadline(time.Now())
}

func (w *responseGuard) Header() http.Header { return w.header }
func (w *responseGuard) WriteHeader(status int) {
	if err := w.mu.Lock(context.Background()); err != nil {
		w.failure.record(err)
		return
	}
	defer w.mu.Unlock()
	if w.status == 0 {
		w.status = status
	}
}
func (w *responseGuard) Unwrap() http.ResponseWriter { return w.target }

func (w *responseGuard) commit() {
	if w.sent {
		return
	}
	for key, values := range w.header {
		w.target.Header()[key] = append([]string(nil), values...)
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.target.WriteHeader(w.status)
	w.sent = true
}

func (w *responseGuard) reject(err error) error {
	w.rejectResponse(err)
	return w.failure.Err()
}

func (w *responseGuard) rejectResponse(err error) {
	w.cancel()
	w.failure.record(err)
	if !w.sent {
		http.Error(w.target, "response rejected", http.StatusInternalServerError)
		w.sent = true
	}
}

func (w *responseGuard) Write(body []byte) (int, error) {
	if err := w.mu.Lock(context.Background()); err != nil {
		return 0, err
	}
	defer w.mu.Unlock()
	return w.write(body)
}

func (w *responseGuard) write(body []byte) (int, error) {
	if w.finished {
		return 0, io.ErrClosedPipe
	}
	if err := w.failure.Err(); err != nil {
		return 0, err
	}
	limit := w.limits.frame
	sse := mediaType(w.header.Get("Content-Type")) == "text/event-stream"
	if sse {
		limit = w.limits.event
	}
	if len(body) > limit-len(w.pending) {
		return 0, w.reject(&Error{Kind: ErrLimit, Message: "outbound body/event limit exceeded"})
	}
	w.pending = append(w.pending, body...)
	if sse {
		for {
			end := bytes.Index(w.pending, []byte("\n\n"))
			if end < 0 {
				break
			}
			frame := w.pending[:end+2]
			reader := newFrameReader(context.Background(), io.NopCloser(bytes.NewReader(frame)), w.limits, w.failure, true, false)
			checked, err := io.ReadAll(reader)
			if err != nil {
				return 0, w.reject(err)
			}
			w.commit()
			if n, err := w.target.Write(checked); err != nil || n != len(checked) {
				if err == nil {
					err = io.ErrShortWrite
				}
				return 0, w.reject(err)
			}
			w.pending = bytes.Clone(w.pending[end+2:])
		}
	}
	return len(body), nil
}

func (w *responseGuard) FlushError() error {
	if err := w.mu.Lock(context.Background()); err != nil {
		return err
	}
	defer w.mu.Unlock()
	return w.flush()
}

func (w *responseGuard) flush() error {
	if err := w.failure.Err(); err != nil {
		return err
	}
	if w.sent {
		if err := http.NewResponseController(w.target).Flush(); err != nil {
			return w.reject(err)
		}
	}
	return nil
}
func (w *responseGuard) Flush() {
	if err := w.FlushError(); err != nil {
		w.failure.record(err)
	}
}

func (w *responseGuard) emit(ctx context.Context, body []byte) error {
	if _, err := w.limits.message(body); err != nil {
		return err
	}
	if err := w.mu.Lock(ctx); err != nil {
		return err
	}
	defer w.mu.Unlock()
	if w.finished || !w.sent || mediaType(w.header.Get("Content-Type")) != "text/event-stream" || len(w.pending) != 0 {
		return rejection("subscription carrier is not ready")
	}
	controller := http.NewResponseController(w.target)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		return err
	}
	frame := append(append([]byte("event: message\ndata: "), body...), '\n', '\n')
	err := commitEmission(ctx, func() error {
		if _, err := w.write(frame); err != nil {
			return err
		}
		return w.flush()
	}, w.failure.record)
	if err != nil {
		var transportError *Error
		if errors.As(err, &transportError) && transportError.OutcomeUnknown {
			w.failure.record(err)
		}
	}
	return err
}

func (w *responseGuard) finish() {
	if err := w.mu.Lock(context.Background()); err != nil {
		w.failure.record(err)
		return
	}
	defer w.mu.Unlock()
	defer func() { w.finished = true; w.failure.Finish(w.failure.Err()) }()
	if w.failure.Err() != nil {
		return
	}
	if mediaType(w.header.Get("Content-Type")) == "text/event-stream" {
		if len(w.pending) != 0 {
			w.rejectResponse(rejection("incomplete outbound event"))
		}
		return
	}
	if len(w.pending) != 0 && (w.status == 0 || w.status >= 200 && w.status < 300) {
		if _, err := w.limits.message(w.pending); err != nil {
			w.rejectResponse(err)
			return
		}
	}
	w.commit()
	if len(w.pending) != 0 {
		if n, err := w.target.Write(w.pending); err != nil || n != len(w.pending) {
			if err == nil {
				err = io.ErrShortWrite
			}
			w.failure.record(err)
		}
	}
}
