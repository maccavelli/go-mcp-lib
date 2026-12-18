package mcp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	legacyjson "encoding/json"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// Envelope layout, before unpadded base64url encoding:
//
//	version(1) || nonce(12) || bindingTag(32) || AES-256-GCM(plaintext)
//
// The plaintext is expiry(8, big-endian Unix nanoseconds) || JSON value. The
// GCM associated data is version || bindingTag, and bindingTag is
// HMAC-SHA256 under a key derived from the same root key, over the method, the
// digest of the request's salient parameters and the principal. So the AEAD
// authenticates the binding, and once a key authenticates the envelope a
// different request is reported as a mismatch rather than as tampering.
const (
	stateVersion           byte = 1
	stateKeyBytes               = 32
	stateNonceBytes             = 12
	stateTagBytes               = sha256.Size
	stateHeaderBytes            = 1 + stateNonceBytes + stateTagBytes
	stateExpiryBytes            = 8
	stateGCMOverhead            = 16
	defaultStateTTL             = 5 * time.Minute
	defaultStateBytes           = 4096
	stateBindingDomain          = "go-mcp-lib/requestState/v1"
	stateEncryptionInfo         = "go-mcp-lib requestState v1 AES-256-GCM"
	stateBindingKeyInfo         = "go-mcp-lib requestState v1 binding HMAC-SHA256"
	stateMinimumEnvelope        = stateHeaderBytes + stateExpiryBytes + stateGCMOverhead
	stateUnsupportedMethod      = "request state is supported on tools/call, prompts/get and resources/read only"
)

// stateEncoding is unpadded base64url that rejects nonzero unused trailing
// bits, so a state has one spelling and cannot be varied to dodge a replay or
// cache key.
var stateEncoding = base64.RawURLEncoding.Strict()

// maxStateTTL caps StateSealerOptions.TTL. A request continuation needs
// minutes, and a very large TTL would overflow the Unix-nanosecond expiry.
const maxStateTTL = 24 * time.Hour

// StateSealerOptions configures a StateSealer. The zero value selects the
// defaults.
type StateSealerOptions struct {
	// TTL is how long a sealed state stays valid. Zero selects five minutes;
	// a negative TTL or one over 24 hours is rejected. Keep it short: it
	// bounds the replay window.
	TTL time.Duration

	// MaxStateBytes bounds the encoded state in both directions. Incoming
	// state longer than this is rejected before any decoding or cryptography,
	// and SealState refuses to produce one. Zero selects 4096; a negative
	// value is rejected.
	MaxStateBytes int

	// Clock returns the current time; nil selects time.Now. It exists for
	// tests.
	Clock func() time.Time
}

// StateSealer seals the requestState of a multi round-trip request and opens
// it on the retry.
//
// The 2026-07-28 MRTR specification requires servers to treat requestState as
// attacker-controlled input: it travels through the client, which can read,
// alter, replay or drop it. A StateSealer protects it with AES-256-GCM and
// gives:
//
//   - integrity: any altered byte fails with ErrStateInvalid;
//   - confidentiality: the client sees only ciphertext;
//   - expiry: a state older than TTL fails with ErrStateExpired;
//   - request binding: a state opens only on a request with the same method,
//     the same parameters (canonical JSON of the request params without
//     inputResponses, requestState and _meta) and the same principal, and
//     fails with ErrStateMismatch otherwise.
//
// It does not give single use. A sealed state can be replayed on the same
// request by the same principal until it expires. When a state must be
// redeemed at most once (a payment, a one-time grant), the server must
// enforce that itself, for example by recording a nonce carried inside the
// sealed value and refusing it a second time.
//
// Keys are 32 random bytes (AES-256) and must come from a secret store or a
// secret manager, never from source, configuration files or logs. To rotate,
// construct a new StateSealer with the new key first and the old key after
// it: the first key seals, every key opens. Once every state sealed under the
// old key has expired (TTL after the rotation), drop the old key. A state
// sealed under a removed key fails with ErrStateInvalid. Each seal draws a
// random 96-bit GCM nonce, so rotate a key well before it has sealed 2^32
// states; past that the chance of a nonce collision, which breaks GCM, stops
// being negligible. A StateSealer is safe for concurrent use; build it with
// NewStateSealer, as the zero value has no keys and refuses every call.
type StateSealer struct {
	keys  []sealingKey
	ttl   time.Duration
	limit int
	clock func() time.Time
}

type sealingKey struct {
	aead    cipher.AEAD
	binding []byte
}

// NewStateSealer builds a sealer from one or more 32-byte keys. The first key
// seals; every key opens. Empty, wrongly sized and duplicate keys are
// rejected. The sealer derives its working keys and retains no caller memory.
func NewStateSealer(keys [][]byte, opts *StateSealerOptions) (*StateSealer, error) {
	if len(keys) == 0 {
		return nil, typed(ErrProtocol, "at least one request-state key is required", nil)
	}
	options := StateSealerOptions{}
	if opts != nil {
		options = *opts
	}
	if options.TTL < 0 || options.TTL > maxStateTTL {
		return nil, typed(ErrProtocol, "request-state TTL must be positive and at most 24h", nil)
	}
	if options.TTL == 0 {
		options.TTL = defaultStateTTL
	}
	if options.MaxStateBytes < 0 {
		return nil, typed(ErrProtocol, "request-state MaxStateBytes must be positive", nil)
	}
	if options.MaxStateBytes == 0 {
		options.MaxStateBytes = defaultStateBytes
	}
	if options.Clock == nil {
		options.Clock = time.Now
	}
	sealer := &StateSealer{ttl: options.TTL, limit: options.MaxStateBytes, clock: options.Clock}
	for index, key := range keys {
		if len(key) != stateKeyBytes {
			return nil, typed(ErrProtocol, "request-state keys must be exactly 32 bytes", nil)
		}
		for _, earlier := range keys[:index] {
			if subtle.ConstantTimeCompare(key, earlier) == 1 {
				return nil, typed(ErrProtocol, "request-state keys must be distinct", nil)
			}
		}
		derived, err := deriveSealingKey(key)
		if err != nil {
			return nil, typed(ErrInternal, "request-state key derivation failed", nil)
		}
		sealer.keys = append(sealer.keys, derived)
	}
	return sealer, nil
}

func deriveSealingKey(root []byte) (sealingKey, error) {
	encryption, err := hkdf.Key(sha256.New, root, nil, stateEncryptionInfo, stateKeyBytes)
	if err != nil {
		return sealingKey{}, err
	}
	binding, err := hkdf.Key(sha256.New, root, nil, stateBindingKeyInfo, stateKeyBytes)
	if err != nil {
		return sealingKey{}, err
	}
	block, err := aes.NewCipher(encryption)
	if err != nil {
		return sealingKey{}, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return sealingKey{}, err
	}
	return sealingKey{aead: aead, binding: binding}, nil
}

func (k sealingKey) tag(binding []byte) []byte {
	mac := hmac.New(sha256.New, k.binding)
	mac.Write(binding)
	return mac.Sum(nil)
}

// SealState seals value as the requestState for r's next round. Pass the
// result to InputRequired or set it as the RequestState of the result given
// to RequireInput. principal names the authenticated caller (for example the
// OAuth subject); it must be the same string when the state is opened. An
// empty principal is allowed but weaker: the state is then bound to the
// request alone and opens for any caller who presents it before it expires.
// value is encoded as JSON.
func SealState[P any](s *StateSealer, r *RequestContext[P], principal string, value any) (string, error) {
	if s == nil || len(s.keys) == 0 {
		return "", typed(ErrProtocol, "state sealer from NewStateSealer is required", nil)
	}
	binding, err := stateBinding(r, principal)
	if err != nil {
		return "", err
	}
	body, err := codec.Marshal(value, codec.DefaultBounds())
	if err != nil {
		return "", typed(ErrProtocol, "request state value does not encode", nil)
	}
	key := s.keys[0]
	plaintext := make([]byte, stateExpiryBytes, stateExpiryBytes+len(body))
	binary.BigEndian.PutUint64(plaintext, uint64(s.clock().Add(s.ttl).UnixNano()))
	plaintext = append(plaintext, body...)
	var nonce [stateNonceBytes]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", typed(ErrInternal, "request state nonce unavailable", nil)
	}
	envelope := make([]byte, 0, stateHeaderBytes+len(plaintext)+key.aead.Overhead())
	envelope = append(envelope, stateVersion)
	envelope = append(envelope, nonce[:]...)
	envelope = append(envelope, key.tag(binding)...)
	envelope = key.aead.Seal(envelope, nonce[:], plaintext, stateAAD(envelope))
	encoded := stateEncoding.EncodeToString(envelope)
	if len(encoded) > s.limit {
		return "", typed(ErrResourceLimit, "sealed request state exceeds MaxStateBytes", ErrStateOversized)
	}
	return encoded, nil
}

// OpenState opens the requestState that r carries, sealed by SealState on an
// earlier round of the same request. It returns false and no error when r
// carries no state, which is the first round. Otherwise it checks, in order:
// the size bound (before any decoding or cryptography), the encoding and
// format version, authentication under any of the sealer's keys, the binding
// to r's method, parameters and principal, and the expiry; then it decodes the
// value into into, which may be nil to verify only. Every failure is an
// ErrProtocol TypedError (ErrResourceLimit when oversized) whose class
// errors.Is reports: ErrStateOversized, ErrStateInvalid, ErrStateMismatch or
// ErrStateExpired. A handler should end the request on any of them.
func OpenState[P any](s *StateSealer, r *RequestContext[P], principal string, into any) (bool, error) {
	if s == nil || len(s.keys) == 0 {
		return false, typed(ErrProtocol, "state sealer from NewStateSealer is required", nil)
	}
	if r == nil || r.Params == nil {
		return false, typed(ErrProtocol, "request is required", nil)
	}
	_, field, ok := stateParams(r.Params)
	if !ok {
		return false, typed(ErrProtocol, stateUnsupportedMethod, nil)
	}
	state, _ := field.Get()
	if state == "" {
		return false, nil
	}
	if len(state) > s.limit {
		return false, typed(ErrResourceLimit, "request state exceeds MaxStateBytes", ErrStateOversized)
	}
	// Strict decoding rejects nonzero unused trailing bits, so each state has
	// exactly one spelling.
	envelope, err := stateEncoding.DecodeString(state)
	if err != nil || len(envelope) < stateMinimumEnvelope || envelope[0] != stateVersion {
		return false, invalidState()
	}
	binding, err := stateBinding(r, principal)
	if err != nil {
		return false, err
	}
	nonce, tag := envelope[1:1+stateNonceBytes], envelope[1+stateNonceBytes:stateHeaderBytes]
	aad := stateAAD(envelope)
	for _, key := range s.keys {
		plaintext, err := key.aead.Open(nil, nonce, envelope[stateHeaderBytes:], aad)
		if err != nil {
			continue
		}
		if !hmac.Equal(tag, key.tag(binding)) {
			return false, typed(ErrProtocol, "request state rejected", ErrStateMismatch)
		}
		expiry := int64(binary.BigEndian.Uint64(plaintext[:stateExpiryBytes]))
		if !s.clock().Before(time.Unix(0, expiry)) {
			return false, typed(ErrProtocol, "request state rejected", ErrStateExpired)
		}
		if into != nil {
			if err := codec.Unmarshal(plaintext[stateExpiryBytes:], into, codec.DefaultBounds()); err != nil {
				return false, invalidState()
			}
		}
		return true, nil
	}
	return false, invalidState()
}

func invalidState() error {
	return typed(ErrProtocol, "request state rejected", ErrStateInvalid)
}

// stateAAD is the GCM associated data: the format version and the binding tag.
func stateAAD(envelope []byte) []byte {
	aad := make([]byte, 0, 1+stateTagBytes)
	aad = append(aad, envelope[0])
	return append(aad, envelope[1+stateNonceBytes:stateHeaderBytes]...)
}

// stateParams names the MRTR method of a request parameter type and returns
// its incoming requestState.
func stateParams(params any) (string, mcplib.Field[string], bool) {
	switch value := params.(type) {
	case *mcplib.CallToolRequestParams:
		if value != nil {
			return "tools/call", value.RequestState, true
		}
	case *mcplib.GetPromptRequestParams:
		if value != nil {
			return "prompts/get", value.RequestState, true
		}
	case *mcplib.ReadResourceRequestParams:
		if value != nil {
			return "resources/read", value.RequestState, true
		}
	}
	return "", mcplib.Field[string]{}, false
}

// stateBinding encodes what a sealed state is bound to: the method, a SHA-256
// digest of the request's salient parameters, and the principal, each length
// prefixed under a domain label.
func stateBinding[P any](r *RequestContext[P], principal string) ([]byte, error) {
	if r == nil || r.Params == nil {
		return nil, typed(ErrProtocol, "request is required", nil)
	}
	method, _, ok := stateParams(r.Params)
	if !ok {
		return nil, typed(ErrProtocol, stateUnsupportedMethod, nil)
	}
	digest, err := salientDigest(r.Params)
	if err != nil {
		return nil, err
	}
	binding := make([]byte, 0, len(stateBindingDomain)+8+len(method)+len(digest)+len(principal))
	binding = append(binding, stateBindingDomain...)
	binding = binary.BigEndian.AppendUint32(binding, uint32(len(method)))
	binding = append(binding, method...)
	binding = append(binding, digest[:]...)
	binding = binary.BigEndian.AppendUint32(binding, uint32(len(principal)))
	binding = append(binding, principal...)
	return binding, nil
}

// salientDigest hashes the request parameters without the fields that differ
// between rounds of one request. The library codec validates and decodes the
// params, keeping each number's exact token; encoding/json then writes object
// keys in sorted order without whitespace. The digest is therefore canonical
// for key order and whitespace only: numbers keep their spelling, so 2 and
// 2.0 are different parameters and a state sealed for one does not open for
// the other.
func salientDigest(params any) ([sha256.Size]byte, error) {
	body, err := codec.Marshal(params, validation.MessageBounds())
	if err != nil {
		return [sha256.Size]byte{}, typed(ErrProtocol, "request parameters do not encode", nil)
	}
	var object map[string]any
	if err := codec.Unmarshal(body, &object, validation.MessageBounds()); err != nil {
		return [sha256.Size]byte{}, typed(ErrProtocol, "request parameters do not decode", nil)
	}
	delete(object, "_meta")
	delete(object, "inputResponses")
	delete(object, "requestState")
	canonical, err := legacyjson.Marshal(object)
	if err != nil {
		return [sha256.Size]byte{}, typed(ErrProtocol, "request parameters do not encode", nil)
	}
	return sha256.Sum256(canonical), nil
}
