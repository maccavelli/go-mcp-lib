package transporthandle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultDiscoverTimeout bounds a stdio server/discover probe (EI08).
const DefaultDiscoverTimeout = 5 * time.Second

// JSON-RPC error codes defined by the 2026-07-28 revision.
const (
	// CodeHeaderMismatch is HeaderMismatchError.
	CodeHeaderMismatch = -32020
	// CodeMissingCapabilities is MissingRequiredClientCapabilityError.
	CodeMissingCapabilities = -32021
	// CodeUnsupportedVersion is UnsupportedProtocolVersionError.
	CodeUnsupportedVersion = -32022
)

type eraState int

const (
	eraUnknown eraState = iota
	eraModern
	eraLegacy
)

type probeOutcome int

const (
	probePending probeOutcome = iota
	probeModern
	probeRetried
	probeLegacy
	probeFailed
)

// Era tracks one connection's negotiated protocol era for the wire policy
// (EI13) and, on a client connection, the outcome of the server/discover
// probe that decides whether the legacy initialize handshake may follow
// (EI02-EI04, EI08, EI11). Legacy shapes are admitted only once a legacy
// initialize exchange has completed on this connection.
type Era struct {
	mu       sync.Mutex
	versions []string
	timeout  time.Duration
	state    eraState
	version  string

	initID      string
	initOut     bool
	initPending bool

	discover map[string]bool
	retired  map[string]bool
	outcome  probeOutcome
	legacy   string
	cause    error
	versionF bool
	cached   string
	probing  bool
}

// NewEra constructs the era state for one connection. versions narrows the
// SDK's supported revisions; nil admits every SDK revision.
func NewEra(versions []string) *Era {
	era := &Era{discover: map[string]bool{}, retired: map[string]bool{}, timeout: DefaultDiscoverTimeout}
	era.setVersions(versions)
	return era
}

func (e *Era) setVersions(versions []string) {
	if len(versions) == 0 {
		versions = sdk.SupportedProtocolVersions()
	}
	e.versions = slices.Clone(versions)
	slices.SortFunc(e.versions, func(a, b string) int { return strings.Compare(b, a) })
}

// IsModernRevision reports whether a revision uses the stateless 2026-07-28 era.
func IsModernRevision(version string) bool { return version >= protocol.ProtocolRevision }

// ValidateVersions checks that an owned narrowing never widens the SDK list
// and keeps the pinned revision this library implements.
func ValidateVersions(versions []string) error {
	if versions == nil {
		return nil
	}
	supported := sdk.SupportedProtocolVersions()
	seen := map[string]bool{}
	for _, version := range versions {
		if !slices.Contains(supported, version) {
			return fmt.Errorf("protocol version %q is not supported by the SDK", version)
		}
		if seen[version] {
			return fmt.Errorf("protocol version %q is listed twice", version)
		}
		seen[version] = true
	}
	if !seen[protocol.ProtocolRevision] {
		return fmt.Errorf("protocol versions must include %s", protocol.ProtocolRevision)
	}
	return nil
}

// Versions returns the admitted revisions, newest first.
func (e *Era) Versions() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.versions)
}

func (e *Era) legacyAllowed() bool {
	return slices.ContainsFunc(e.versions, func(v string) bool { return !IsModernRevision(v) })
}

func (e *Era) highestLegacy(candidates []string) string {
	for _, version := range e.versions {
		if !IsModernRevision(version) && (candidates == nil || slices.Contains(candidates, version)) {
			return version
		}
	}
	return ""
}

// Legacy reports whether the connection negotiated a legacy revision.
func (e *Era) Legacy() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state == eraLegacy
}

// handshaking reports a legacy handshake in flight or complete, which may
// carry an HTTP session identifier.
func (e *Era) handshaking() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state == eraLegacy || e.initPending
}

func idKey(raw json.RawMessage) string {
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return string(raw)
	}
	return compact.String()
}

func revision(meta json.RawMessage) (string, bool) {
	var fields map[string]json.RawMessage
	var version string
	if json.Unmarshal(meta, &fields) != nil || json.Unmarshal(fields["io.modelcontextprotocol/protocolVersion"], &version) != nil {
		return "", false
	}
	return version, true
}

// strict is the modern policy applied with no negotiated era.
func strict(message *envelope) error {
	if message.Method != "" {
		if message.Method == "initialize" || message.Method == "notifications/initialized" {
			return rejection("legacy initialization is unavailable")
		}
		if message.ID != nil {
			if version, ok := revision(message.Params["_meta"]); !ok || version != protocol.ProtocolRevision {
				return rejection("missing or unsupported request revision")
			}
		}
		return nil
	}
	if message.Result != nil {
		return checkModernResult(message.Result)
	}
	return nil
}

func checkModernResult(result map[string]json.RawMessage) error {
	var resultType string
	if json.Unmarshal(result["resultType"], &resultType) != nil || resultType != "complete" && resultType != "input_required" {
		return rejection("missing or unsupported modern result type")
	}
	if raw := result["supportedVersions"]; raw != nil {
		var versions []string
		if json.Unmarshal(raw, &versions) != nil || !slices.Contains(versions, protocol.ProtocolRevision) {
			return rejection("discovery attempted revision downgrade")
		}
	}
	return nil
}

func (l limits) check(body []byte, era *Era, outbound bool) (*envelope, error) {
	return l.checkScanned(body, era, outbound, scanValueCap)
}

// checkScanned is check for a caller that may already have scanned body's
// JSON value cap: scan is valueCapScanned only from frameWriter.write, after
// its own overValueCap on exactly this body found it under the cap (0029 R8).
// Every inbound path and limits.message pass through check, which scans.
func (l limits) checkScanned(body []byte, era *Era, outbound bool, scan capScan) (*envelope, error) {
	if err := l.raw(body, scan); err != nil {
		return nil, err
	}
	var message envelope
	if err := json.Unmarshal(body, &message); err != nil || message.JSONRPC != "2.0" {
		return nil, rejection("invalid JSON-RPC object")
	}
	if message.Method != "" && (message.Result != nil || message.Error != nil) {
		return nil, rejection("mixed request and response")
	}
	if message.Method == "" && (message.ID == nil || (message.Result == nil) == (message.Error == nil)) {
		return nil, rejection("response requires an ID and exactly one result or error")
	}
	if era == nil {
		if err := strict(&message); err != nil {
			return nil, err
		}
		return &message, nil
	}
	if err := era.admit(&message, outbound); err != nil {
		return nil, err
	}
	return &message, nil
}

func (e *Era) admit(message *envelope, outbound bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if message.Method != "" {
		return e.admitRequest(message, outbound)
	}
	key := idKey(message.ID)
	if e.initPending && key == e.initID && outbound != e.initOut {
		e.initPending = false
		if message.Result == nil {
			return nil
		}
		var version string
		if json.Unmarshal(message.Result["protocolVersion"], &version) != nil || IsModernRevision(version) || !slices.Contains(e.versions, version) {
			return rejection("initialize negotiated an unsupported revision")
		}
		e.state, e.version = eraLegacy, version
		return nil
	}
	if !outbound && e.discover[key] {
		delete(e.discover, key)
		e.classifyLocked(message)
	}
	if message.Result != nil && e.state != eraLegacy {
		return checkModernResult(message.Result)
	}
	return nil
}

func (e *Era) admitRequest(message *envelope, outbound bool) error {
	switch message.Method {
	case "initialize":
		if message.ID == nil || e.state != eraUnknown || e.initPending {
			return rejection("legacy initialization is unavailable on this connection")
		}
		if outbound {
			if err := e.permitInitializeLocked(); err != nil {
				return err
			}
		}
		e.initID, e.initOut, e.initPending = idKey(message.ID), outbound, true
		return nil
	case "notifications/initialized":
		if e.state != eraLegacy {
			return rejection("legacy initialization is unavailable on this connection")
		}
		return nil
	}
	if message.ID == nil || e.state == eraLegacy {
		return nil
	}
	if version, ok := revision(message.Params["_meta"]); !ok || version != protocol.ProtocolRevision {
		return rejection("missing or unsupported request revision")
	}
	if message.Method == "server/discover" {
		if outbound {
			e.discover[idKey(message.ID)] = true
		}
		return nil
	}
	if e.state == eraUnknown {
		e.state = eraModern
	}
	return nil
}

// classifyLocked records the probe outcome selected by a discover response.
func (e *Era) classifyLocked(message *envelope) {
	if message.Result != nil {
		if e.outcome != probeFailed {
			e.outcome = probeModern
		}
		return
	}
	e.classifyRawErrorLocked(message.Error)
}

// classifyRawErrorLocked decodes a JSON-RPC error object the same way on the
// stream and HTTP paths (EI04/EI11): the code on its own, whatever shape data
// has, and data.supported only for -32022. An absent or malformed supported
// list on -32022 is a typed failure, never legacy. An object with no integer
// code is not a recognized modern error.
func (e *Era) classifyRawErrorLocked(raw json.RawMessage) {
	var head struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &head) != nil || head.Code == nil {
		e.selectLegacyLocked(nil)
		return
	}
	if *head.Code != CodeUnsupportedVersion {
		e.classifyErrorLocked(*head.Code, nil)
		return
	}
	var data struct {
		Supported json.RawMessage `json:"supported"`
	}
	var supported []string
	if json.Unmarshal(head.Data, &data) != nil || json.Unmarshal(data.Supported, &supported) != nil || supported == nil {
		e.failVersionLocked("server rejected the modern protocol version with an absent or malformed supported list")
		return
	}
	e.classifyErrorLocked(*head.Code, supported)
}

// classifyErrorLocked applies the spec's rule (EI04, EI11): -32020 and
// -32021 identify a modern server and are typed failures; -32022 is answered
// from its supported list (retry the newest mutual modern revision once, or
// initialize at the newest mutual legacy one); any other error reply selects
// legacy.
func (e *Era) classifyErrorLocked(code int, supported []string) {
	switch code {
	case CodeUnsupportedVersion:
		if supported == nil {
			e.failVersionLocked("server rejected the modern protocol version without naming its versions")
			return
		}
		for _, version := range e.versions {
			if !slices.Contains(supported, version) {
				continue
			}
			if !IsModernRevision(version) {
				e.selectLegacyLocked(supported)
				return
			}
			// One retry at a mutual modern revision; a second modern
			// rejection ends the probe without a legacy fallback (EI04).
			if e.outcome == probeRetried {
				e.failVersionLocked("server rejected the mutually supported modern protocol version after one retry")
				return
			}
			e.outcome = probeRetried
			return
		}
		e.failVersionLocked("no mutually supported protocol version")
	case CodeHeaderMismatch:
		e.failLocked(rejection("server rejected the modern probe headers"))
	case CodeMissingCapabilities:
		e.failLocked(rejection("server requires client capabilities this client does not declare"))
	default:
		e.selectLegacyLocked(nil)
	}
}

func (e *Era) selectLegacyLocked(candidates []string) {
	if e.outcome == probeFailed || e.outcome == probeModern {
		return
	}
	// A server that answered -32022 with a mutual modern revision is modern:
	// after the retry no outcome selects legacy (EI04, review amendment).
	if e.outcome == probeRetried {
		e.failVersionLocked("server rejected the mutually supported modern protocol version after one retry")
		return
	}
	version := e.highestLegacy(candidates)
	if version == "" {
		if candidates != nil {
			e.failVersionLocked("no mutually supported protocol version")
		} else {
			e.failVersionLocked("server does not support the modern protocol version and legacy fallback is disabled")
		}
		return
	}
	e.outcome, e.legacy = probeLegacy, version
}

func (e *Era) failVersionLocked(message string) {
	e.failLocked(rejection(message))
	e.versionF = true
}

func (e *Era) failLocked(cause error) {
	if e.outcome == probeFailed || e.outcome == probeModern || e.outcome == probeLegacy {
		return
	}
	e.outcome, e.cause = probeFailed, cause
}

// ProbeFailed records a probe that ended without a server reply: transport
// failure, end of input or an authorization refusal. It never selects legacy.
func (e *Era) ProbeFailed(cause error) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.discover) != 0 {
		e.failLocked(cause)
	}
}

// probeHTTPRejection classifies a non-2xx discover answer (EI03, EI11).
func (e *Era) probeHTTPRejection(status int, body []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// Only another 4xx is legacy evidence (EI03): redirects, authorization,
	// proxy authorization, timeouts, rate limits and server errors say
	// nothing about the era and are typed failures with no cache entry.
	switch {
	case status >= 300 && status < 400, status == 401, status == 403, status == 407, status == 408, status == 429, status >= 500:
		e.failLocked(&Error{Kind: ErrInterrupted, Message: fmt.Sprintf("HTTP %d during protocol probe", status)})
		return
	}
	var reply struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &reply) == nil && len(reply.Error) != 0 && string(reply.Error) != "null" {
		e.classifyRawErrorLocked(reply.Error)
		return
	}
	e.selectLegacyLocked(nil)
}

// timedOut records the EI08 bound: the only local outcome that selects legacy.
func (e *Era) timedOut(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.discover[key] {
		return false
	}
	delete(e.discover, key)
	e.retired[key] = true
	e.selectLegacyLocked(nil)
	return true
}

// discardLate reports, once, whether key names a probe the bound retired.
func (e *Era) discardLate(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	retired := e.retired[key]
	delete(e.retired, key)
	return retired
}

func (e *Era) permitInitializeLocked() error {
	if !e.legacyAllowed() {
		return rejection("legacy initialization is disabled by the protocol version narrowing")
	}
	if e.cached != "" {
		e.legacy = e.cached
		return nil
	}
	if !e.probing || e.outcome == probeLegacy {
		return nil
	}
	if e.cause != nil {
		return e.cause
	}
	return rejection("the protocol probe did not select a legacy revision")
}

// VersionFailure returns the probe's version-negotiation failure, if any.
func (e *Era) VersionFailure() error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.versionF {
		return e.cause
	}
	return nil
}

// ConfigureServer narrows the revisions a server connection admits.
func (e *Era) ConfigureServer(versions []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setVersions(versions)
}

// ConfigureClient narrows the admitted revisions and turns on the probe gate
// for one client connection: initialize is sent only after the probe selected
// legacy, or at a cached legacy revision. A positive timeout replaces the
// default server/discover bound.
func (e *Era) ConfigureClient(versions []string, timeout time.Duration, cached string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setVersions(versions)
	if timeout > 0 {
		e.timeout = timeout
	}
	e.cached, e.probing = cached, true
}

// Timeout returns the server/discover bound.
func (e *Era) Timeout() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.timeout
}

// rewriteInitialize sets the initialize request's revision to the probe's
// selection (the highest mutually supported legacy revision).
func (e *Era) rewriteInitialize(body []byte) ([]byte, error) {
	e.mu.Lock()
	version := e.legacy
	e.mu.Unlock()
	if version == "" {
		return body, nil
	}
	var frame map[string]json.RawMessage
	if err := json.Unmarshal(body, &frame); err != nil {
		return nil, err
	}
	var params map[string]json.RawMessage
	if err := json.Unmarshal(frame["params"], &params); err != nil {
		return nil, err
	}
	var current string
	if json.Unmarshal(params["protocolVersion"], &current) == nil && current == version {
		return body, nil
	}
	encoded, err := json.Marshal(version)
	if err != nil {
		return nil, err
	}
	params["protocolVersion"] = encoded
	if frame["params"], err = json.Marshal(params); err != nil {
		return nil, err
	}
	rewritten, err := json.Marshal(frame)
	if err != nil {
		return nil, errors.Join(err, rejection("initialize rewrite failed"))
	}
	return rewritten, nil
}
