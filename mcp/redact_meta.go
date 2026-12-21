package mcp

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// RedactMeta registers params _meta keys, such as "com.example/grant", that the
// server removes from every request and notification it receives. The removal
// runs once per received message, before Observation, the mandatory checks,
// Authorize, Admission, every UseMiddleware link and the SDK dispatch, so none
// of them, and no error, rejection view or Diagnostics event built after it,
// sees the key or its value. The handler's Params no longer hold the key
// either. Every other _meta member is kept: progressToken, the
// io.modelcontextprotocol/ members and other keys. Only the request's handlers
// read a removed value, with RedactedMeta.
//
// RedactMeta returns an error, and registers nothing from that call, for a nil
// server, no keys, an empty key, a key that is not valid UTF-8, a key outside
// the _meta key grammar of the schema's MetaObject (for example "bad key",
// "-x" or "x-"), a key under a reserved prefix (any prefix whose second label
// is modelcontextprotocol or mcp, compared ASCII case-insensitively, such as
// "dev.mcp/x"), and the key progressToken. A key registered twice, or repeated
// in one call, is accepted once. A key takes effect for messages received
// after RedactMeta returns, and cannot be unregistered.
func (s *Server) RedactMeta(keys ...string) error {
	if s == nil {
		return typed(ErrRegistration, "redact meta on a nil server", nil)
	}
	if len(keys) == 0 {
		return typed(ErrRegistration, "redact meta needs at least one key", nil)
	}
	for _, key := range keys {
		if err := checkRedactKey(key); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		if !slices.Contains(s.redactKeys, key) {
			s.redactKeys = append(s.redactKeys, key)
		}
	}
	return nil
}

// RedactedMeta returns the value that a key registered with RedactMeta carried
// in the params _meta of the request being handled. It reports true only in a
// tool, prompt, resource or completion handler's context, and only for a
// registered key that the request carried. It reports (nil, false) in every
// middleware layer's context, for an unregistered key, when the request carried
// no such key, and for the context of another request. The server attaches
// the values only at the innermost dispatch point, after every layer has run,
// so a layer that short-circuits never causes them to be attached.
//
// The bytes are the projection the handler's params would have held had the key
// not been registered, that is, what the handler's Params.Meta.Additional holds
// for the key: numbers pass through float64 (9007199254740993 arrives as
// 9007199254740992), the characters <, > and & are escaped, object members are
// sorted and insignificant whitespace is dropped. A value made of strings
// without those characters, such as an object of such strings, keeps each
// member's value byte for byte. The returned slice is a copy.
//
// The context holds the values in an unexported struct, never a string or a
// fmt.Stringer, so printing the handler's context with fmt shows the type and
// not the values. A handler must not log the value itself.
func RedactedMeta(ctx context.Context, key string) (jsontext.Value, bool) {
	if ctx == nil {
		return nil, false
	}
	held, ok := ctx.Value(redactedKey{}).(*redactedValues)
	if !ok || held == nil {
		return nil, false
	}
	value, ok := held.values[key]
	if !ok {
		return nil, false
	}
	return slices.Clone(value), true
}

// redactedKey is the context key of the per-message holder.
type redactedKey struct{}

// redactedValues is the per-message holder of removed values. It is an
// unexported struct, never a string or a fmt.Stringer, so fmt of a context
// holding it prints its type and not the values (H10).
type redactedValues struct {
	values map[string]jsontext.Value
}

// withRedacted attaches held to ctx; called only at the innermost dispatch
// point, after every layer has run (H08).
func withRedacted(ctx context.Context, held *redactedValues) context.Context {
	if held == nil {
		return ctx
	}
	return context.WithValue(ctx, redactedKey{}, held)
}

// redactKeysSnapshot copies the registered keys under s.mu, once per message
// (H15).
func (s *Server) redactKeysSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.redactKeys)
}

// rejectedBeforeLayers answers a message that must not reach any layer with
// rejection, through observation's rejection path when observation is
// installed: observe receives the empty RequestContext[p.JSONValue]{} and the
// rejection, never the received request's view (H18; as observationMiddleware
// does for a request that fails the owned decode).
func rejectedBeforeLayers(observe Middleware, rejection error) sdk.MethodHandler {
	return func(ctx context.Context, method string, _ sdk.Request) (sdk.Result, error) {
		if observe == nil {
			return nil, rejection
		}
		handler := observe(func(context.Context, string, Request) (any, error) { return nil, rejection })
		if handler == nil {
			return nil, typed(ErrProtocol, "observation returned nil handler", nil)
		}
		if _, observed := handler(ctx, method, &RequestContext[p.JSONValue]{}); observed != nil {
			return nil, observed
		}
		return nil, rejection
	}
}

// paramsCopier returns a copy of request whose Params field points to a fresh
// copy of the params, and that copy, for SetMeta.
type paramsCopier func(sdk.Request) (sdk.Request, sdk.Params, error)

// copyRequestParams is the production paramsCopier: a shallow copy of the
// request and of its params, so the received request is never mutated (H16).
func copyRequestParams(request sdk.Request) (sdk.Request, sdk.Params, error) {
	original := reflect.ValueOf(request)
	if original.Kind() != reflect.Pointer || original.IsNil() || original.Elem().Kind() != reflect.Struct {
		return nil, nil, errors.New("mcp: unsupported SDK request representation")
	}
	clone := reflect.New(original.Elem().Type())
	clone.Elem().Set(original.Elem())
	field := clone.Elem().FieldByName("Params")
	if !field.IsValid() || !field.CanSet() || field.Kind() != reflect.Pointer || field.IsNil() {
		return nil, nil, errors.New("mcp: unsupported SDK parameter representation")
	}
	params := reflect.New(field.Type().Elem())
	params.Elem().Set(field.Elem())
	field.Set(params)
	copied, ok := params.Interface().(sdk.Params)
	if !ok {
		return nil, nil, errors.New("mcp: unsupported SDK parameter representation")
	}
	forwarded, ok := clone.Interface().(sdk.Request)
	if !ok {
		return nil, nil, errors.New("mcp: unsupported SDK request representation")
	}
	return forwarded, copied, nil
}

// stripMeta removes the registered keys from the request's top-level params
// _meta. With nothing registered, params absent, or no registered key present,
// it returns the very request it received and holds nothing (H06, H19).
// Otherwise it forwards a copy without the keys and holds their values; when
// the copy fails it returns an error and forwards nothing (H18).
func stripMeta(request sdk.Request, keys []string, copier paramsCopier) (sdk.Request, *redactedValues, error) {
	if len(keys) == 0 || request == nil {
		return request, nil, nil
	}
	params := request.GetParams()
	if paramsAbsent(params) {
		return request, nil, nil
	}
	meta := params.GetMeta()
	present := false
	for _, key := range keys {
		if _, ok := meta[key]; ok {
			present = true
			break
		}
	}
	if !present {
		return request, nil, nil
	}
	forwarded, copied, err := copier(request)
	if err != nil {
		return nil, nil, typed(ErrProtocol, "redacted request could not be copied", err)
	}
	if forwarded == nil || paramsAbsent(copied) {
		return nil, nil, typed(ErrProtocol, "redacted request could not be copied", nil)
	}
	held := &redactedValues{values: make(map[string]jsontext.Value, len(keys))}
	stripped := make(map[string]any, len(meta))
	for name, value := range meta {
		if !slices.Contains(keys, name) {
			stripped[name] = value
			continue
		}
		projected, ok := projectMetaValue(name, value)
		if !ok {
			// The cause is dropped on purpose: an encoder error could quote the value.
			return nil, nil, typed(ErrProtocol, "redacted _meta value could not be held", nil)
		}
		held.values[name] = projected
	}
	copied.SetMeta(stripped)
	return forwarded, held, nil
}

// projectMetaValue returns the bytes the handler's Params.Meta.Additional[name]
// would hold for value with nothing registered: the same conversion the
// handler's params take, the SDK's legacy encoding read back through the owned
// codec by sdkbridge.FromSDK (H09).
func projectMetaValue(name string, value any) (jsontext.Value, bool) {
	source := map[string]any{name: value}
	decoded, err := sdkbridge.FromSDK[map[string]jsontext.Value](&source)
	if err != nil || decoded == nil {
		return nil, false
	}
	projected, ok := (*decoded)[name]
	return projected, ok
}

// checkRedactKey applies the _meta key grammar of the schema's MetaObject, its
// reserved-prefix rule, and the library's own refusal of progressToken (H14).
func checkRedactKey(key string) error {
	switch {
	case key == "":
		return typed(ErrRegistration, "redact meta key is empty", nil)
	case !utf8.ValidString(key):
		return typed(ErrRegistration, "redact meta key is not valid UTF-8", nil)
	case key == "progressToken":
		return typed(ErrRegistration, "redact meta key progressToken is read by the protocol", nil)
	}
	name := key
	if prefix, rest, found := strings.Cut(key, "/"); found {
		labels := strings.Split(prefix, ".")
		for _, label := range labels {
			if !metaLabel(label) {
				return typed(ErrRegistration, "redact meta key "+quoteKey(key)+" has an invalid prefix", nil)
			}
		}
		if len(labels) >= 2 {
			second := strings.ToLower(labels[1])
			if second == "modelcontextprotocol" || second == "mcp" {
				return typed(ErrRegistration, "redact meta key "+quoteKey(key)+" uses a reserved prefix", nil)
			}
		}
		name = rest
	}
	if !metaName(name) {
		return typed(ErrRegistration, "redact meta key "+quoteKey(key)+" has an invalid name", nil)
	}
	return nil
}

// metaLabel: starts with a letter, ends with a letter or digit, letters, digits
// or hyphens inside.
func metaLabel(label string) bool {
	if label == "" || !asciiLetter(label[0]) || !asciiAlnum(label[len(label)-1]) {
		return false
	}
	for i := 1; i < len(label)-1; i++ {
		if c := label[i]; !asciiAlnum(c) && c != '-' {
			return false
		}
	}
	return true
}

// metaName: empty, or starts and ends with an alphanumeric, with
// alphanumerics, hyphens, underscores or dots inside.
func metaName(name string) bool {
	if name == "" {
		return true
	}
	if !asciiAlnum(name[0]) || !asciiAlnum(name[len(name)-1]) {
		return false
	}
	for i := 1; i < len(name)-1; i++ {
		if c := name[i]; !asciiAlnum(c) && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func asciiLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func asciiAlnum(c byte) bool { return asciiLetter(c) || c >= '0' && c <= '9' }

// quoteKey renders a key for an error message, cut at 80 bytes.
func quoteKey(key string) string {
	if len(key) > 80 {
		key = key[:80] + "…"
	}
	return strconv.Quote(key)
}
