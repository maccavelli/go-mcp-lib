package transporthandle

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPClientOptions preserve application-owned HTTP/TLS/auth behavior.
type HTTPClientOptions struct {
	Client *http.Client
	Limits Limits
}

// HTTPClient constructs one modern-only, guarded SDK transport.
func HTTPClient(endpoint string, options *HTTPClientOptions) (Handle, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return Handle{}, errors.New("transport: absolute HTTP(S) endpoint without userinfo or fragment required")
	}
	var owned HTTPClientOptions
	if options != nil {
		owned = *options
	}
	bounds, err := resolveLimits(owned.Limits)
	if err != nil {
		return Handle{}, err
	}
	client := http.Client{}
	if owned.Client != nil {
		client = *owned.Client
	}
	parent := client.Transport
	if parent == nil {
		parent = http.DefaultTransport
	}
	failure := NewFailure()
	client.Transport = &checkedRoundTripper{next: parent, limits: bounds, failure: failure}
	redirect := client.CheckRedirect
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if !strings.EqualFold(request.URL.Scheme, u.Scheme) || !strings.EqualFold(request.URL.Host, u.Host) {
			return failure.Fail(rejection("cross-origin redirect rejected"))
		}
		if redirect != nil {
			return redirect(request, via)
		}
		if len(via) >= 10 {
			return errors.New("transport: redirect limit exceeded")
		}
		return nil
	}
	source := &sdk.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &client, DisableStandaloneSSE: true, MaxEventSize: bounds.event}
	handle := New(&guardedTransport{source: source, failure: failure})
	handle.state.failure = failure
	return handle, nil
}

type checkedRoundTripper struct {
	next    http.RoundTripper
	limits  limits
	failure *Failure
}

func readBody(body io.ReadCloser, limit int) (data []byte, returned error) {
	if body == nil {
		return nil, rejection("message body is required")
	}
	defer func() { returned = errors.Join(returned, body.Close()) }()
	data, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, &Error{Kind: ErrLimit, Message: "HTTP body limit exceeded"}
	}
	return data, nil
}

func mediaType(value string) string {
	name, _, err := mime.ParseMediaType(value)
	if err != nil {
		return ""
	}
	return strings.ToLower(name)
}

func (t *checkedRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := t.failure.Err(); err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, err
	}
	if request.Method != http.MethodPost {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, t.failure.Fail(rejection("modern MCP requires POST; legacy replay is unavailable"))
	}
	body, err := readBody(request.Body, t.limits.frame)
	if err != nil {
		return nil, t.failure.Fail(err)
	}
	message, err := t.limits.message(body)
	if err != nil {
		return nil, t.failure.Fail(err)
	}
	if err := requestHeaders(request, message); err != nil {
		return nil, t.failure.Fail(err)
	}
	copy := request.Clone(request.Context())
	copy.Body = io.NopCloser(bytes.NewReader(body))
	response, err := t.next.RoundTrip(copy)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		return nil, t.failure.Fail(&Error{Kind: ErrInterrupted, Cause: err, Message: "HTTP transport failed", OutcomeUnknown: true})
	}
	if response == nil || response.Body == nil {
		return nil, t.failure.Fail(rejection("HTTP response body missing"))
	}
	if response.Header.Get("Mcp-Session-Id") != "" {
		_ = response.Body.Close()
		return nil, t.failure.Fail(rejection("legacy HTTP session rejected"))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response, nil
	}
	switch mediaType(response.Header.Get("Content-Type")) {
	case "application/json":
		body, err := readBody(response.Body, t.limits.frame)
		if err != nil {
			return nil, t.failure.Fail(err)
		}
		message, err := t.limits.message(body)
		if err != nil {
			return nil, t.failure.Fail(err)
		}
		if message.Method != "" {
			return nil, t.failure.Fail(rejection("HTTP call requires a response object"))
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
	case "text/event-stream":
		response.Body = newFrameReader(request.Context(), response.Body, t.limits, t.failure, true, true)
	default:
		if response.StatusCode != http.StatusAccepted {
			_ = response.Body.Close()
			return nil, t.failure.Fail(rejection("unsupported HTTP response media type"))
		}
	}
	return response, nil
}

// ContextFailure binds operation state without wrapping SDK connection objects.
type failureContextKey struct{}

// WithFailure preserves the state in SDK-derived request contexts.
func WithFailure(ctx context.Context, failure *Failure) context.Context {
	return context.WithValue(ctx, failureContextKey{}, failure)
}

// FromContext obtains state for callback-created owned connection views.
func FromContext(ctx context.Context) *Failure {
	value, _ := ctx.Value(failureContextKey{}).(*Failure)
	return value
}
