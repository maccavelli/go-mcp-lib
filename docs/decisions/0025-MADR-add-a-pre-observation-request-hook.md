---
status: accepted
date: 2026-12-20
decision-makers: repository owner
consulted: "this repository at 9873368 (main, clean); mcp-server-magictools at 4544c76: 0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md (rows A1, A20, F7; section 9's grant rules; Appendix A.3; crypto review C11) and 0044-PLAN-build-hfsc-into-fleet-as-the-large-content-engine.md (Phase P0 pass 1, step 3 and finding 1); this repository's 0024 pair (accepted 2026-12-15, Phase 0 done, Phase 1 not started; amended and re-accepted 2026-12-15 under H26); owner ruling of 2026-12-15 on 0044 P0 finding 1; owner rulings of 2026-12-15 on H02, H12 and H26, and the acceptance; record probes PR-1 to PR-4 on a scratch clone of 9873368; the record review of 2026-12-15 and its source reads at 9873368 and go-sdk v1.8.0"
informed: "mcp-server-magictools (0044 P5 and hfscmcp wait on this record's release; 0044 A20's placement point is answered here; 0044 owns the value-based scrub of H12)"
---

# Add a pre-observation request hook so a per-call grant in `_meta` reaches the handler and no layer

## Context and Problem Statement

mcp-server-magictools'
`0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md` sends a
per-call HFSC grant to a child server in the `tools/call` request's params
`_meta`, under the key `io.github.maccavelli/hfscGrant` (row A1). Row A20
requires that the child's tool handler never sees that key in its
parameters, and section 9 ("Authorization: per-call grants", 0044 MADR
`:1168-1169` at `4544c76`) says the grant "is redacted from every log and frame
tap before formatting"; the child's `hfscmcp` package must still read the
grant, because the handler's ingest path authenticates with it.

0044's Phase P0 (its PLAN, pass 1, step 3 and finding 1) ran go-mcp-lib checks
at `23c8bca` and found where the key is visible. go-mcp-lib's receiving chain
nests observation, the mandatory gate, output validation, authorization,
admission, user middleware and dispatch, in that order. `Server.Observation`
takes a single link: a second install returns `mcp: observation already
installed` (`mcp/middleware.go:145-159`, the check at `:154-155`). So:

* a stripper in the first `UseMiddleware` link hides the key from later links
  and from the handler, but `Observation`, `Authorize` and `Admission` still
  see it;
* a stripper installed as the `Observation` layer hides it from every other
  layer, but takes the one slot an adopter would use for its own observation.

The scratch checks are in 0044 P0's scratch module (`checks_test.go`, tests
`TestA20MiddlewareView` and `TestA20ObservationStrip`), outside both trees.

The owner ruled on that finding on 2026-12-15, choosing the option worded "Ask
go-mcp-lib for a hook", verbatim:

> A go-mcp-lib change for multiple Observation layers or a pre-observation
> hook. Cleanest API; a new go-mcp-lib record/release, delaying HFSC P5.

This is that record. It decides the API shape, how the handler still receives
the grant once no layer can see it, the compatibility contract, the tests and
plants, and in which release it ships. The pause on go-mcp-lib work is lifted
for HFSC's needs only; this change is one of them, and nothing else rides on
it.

### Grounding facts (at `9873368`)

`9873368` changes only records since `23c8bca` (`git log --oneline
23c8bca..9873368`: two `docs(decisions)` commits), so every source citation
below holds at both.

| Fact | Evidence |
| :--- | :--- |
| `serverChain` holds `observe`, `user`, `auth`, `admit` and `validate`; its comment states the nesting "observation, mandatory ingress, final-output validation, authorization, admission, user links and SDK dispatch" and "Observation is trusted: it surrounds rejections as well as successful dispatch" | `mcp/middleware.go:16-26` |
| `wrap` builds, from the inside out: user links (first installed outermost), admission, authorization, output validation, the mandatory `enforce` gate, then observation if set | `mcp/middleware.go:39-59` |
| `Observation`, `Authorize` and `Admission` each accept one link and return an "already installed" error on a second call; `UseMiddleware` appends | `mcp/middleware.go:124-197` |
| The server's fields are `userChain []Middleware`, `observeChain`, `authChain`, `admitChain` (one `Middleware` each) | `mcp/server.go:151-154` |
| `chainSnapshot` copies the chain under `s.mu` for each request, so an install takes effect for requests that start after it | `mcp/middleware.go:199-211`; `mcp/dispatch.go:109` |
| The live path is one go-sdk receiving middleware, `liveReceiving`, installed before `modernOnlyInitialize` (which is outermost) | `mcp/server.go:246-249` |
| `liveReceiving` recovers panics, sets the server owner on the context, applies `legacyRequestView`, takes the snapshot, removes `observe` from it, and wraps `guarded` in observation; `guarded` runs `checkIngress`, `beginOperation`, then `snapshot.wrap(checkedDispatch)` | `mcp/dispatch.go:92-182` (`:105-108`, `:109-111`, `:112-158`, `:159-162`) |
| `checkedDispatch` is the innermost point: it checks the operation identity and the active operation context, then calls the go-sdk dispatch with a child context | `mcp/dispatch.go:128-147` |
| Every layer receives an owned view decoded from the go-sdk request (`middlewareRequest`), and forwards by cloning the go-sdk request with the parameters it was given (`cloneMiddlewareRequest`), so a layer that deletes a `_meta` key hides it from every layer inside it | `mcp/middleware_bridge.go:353-394` (`:356`, `:367`); `:121-143` |
| On a request that fails the owned decode, observation runs with an empty `RequestContext[p.JSONValue]` and the rejection, and the request is not dispatched | `mcp/middleware_bridge.go:396-422` (`:400-418`) |
| The tool handler's `ToolRequest.Params` is decoded from the go-sdk params by `sdkbridge.FromSDK` in the tool bridge | `mcp/tools.go:103-128` (`:122-127`) |
| Request headers are copied from the go-sdk request's `Extra.Header` into every layer's view and into the handler's `ToolRequest` | `mcp/middleware_bridge.go:59-63`; `mcp/tools.go:126` |
| Custom `_meta` members land in `RequestMetaObject.Additional map[string]jsontext.Value`; `progressToken` and the `io.modelcontextprotocol/*` members are typed fields | `protocol/owned.go:3686-3693` |
| The schema's `MetaObject` defines the `_meta` key grammar: an optional prefix of dot-separated labels (each starts with a letter, ends with a letter or digit, letters, digits or hyphens inside) followed by `/`; then a name that, unless empty, starts and ends with `[a-z0-9A-Z]`, with alphanumerics, `-`, `_` or `.` inside. "Any prefix where the second label is `modelcontextprotocol` or `mcp` is reserved", for example `io.modelcontextprotocol/`, `dev.mcp/`, `org.modelcontextprotocol.api/`, `com.mcp.tools/`; `com.example.mcp/` is not | `schema/inputs/2026-07-28/schema.json:2065` (`$defs.MetaObject`) |
| The transport's inbound raw check runs `codec.ValidateRaw`, which refuses a duplicate or escaped-equivalent member name with a message that quotes the name (cut at 80 bytes), never the value | `codec/codec.go:72-88`; 0024 MADR Grounding (`limits.raw`) |
| go-sdk's `Params` interface has `GetMeta() map[string]any` and `SetMeta(map[string]any)` | go-sdk `v1.8.0`, `mcp/shared.go:765-771` |
| go-sdk refuses params it cannot decode with `-32602` and a message that quotes the raw params with `%q` (`unmarshaling %q into a %T`), raised in `handleReceive` before the receiving middleware chain runs | go-sdk `v1.8.0`, `mcp/shared.go:349`, called from `:211-213` |
| go-mcp-lib never records that reply: it configures no go-sdk `Logger` and no `EventStore`, and emits no `Diagnostics` event for it | `git grep -n -E 'Logger\|EventStore'` over the production files of `mcp` and `internal/transporthandle` finds none (control: `ServerOptions` is found in five files); `mcp/diagnostics.go:9-18` |
| The broker's client gets that error back unchanged: `operationFailure` returns the operation's error as it is unless the transport recorded a failure | `mcp/transport_lifecycle.go:28-31`, `:64-68` |
| The sealed request-state digest deletes `_meta` before hashing, so `_meta` is not part of a state's request binding | `mcp/requeststate.go:347-369` (`:363`) |
| The library writes no log. Its only private reporting channel is the `Diagnostics` sink, which receives the context and a `Diagnostic{Event, Tool, Detail, Cause}` | `mcp/diagnostics.go:9-18`, `:41-48` |
| `docs/architecture.md` describes the chain: "Trusted observation wraps mandatory validation/capability checks, authorization, admission, user middleware and SDK dispatch" | `docs/architecture.md:104-110` |
| 0024 (accepted) adds exactly two exported names, `mcp.ResourceError` and `transport.StdioWithLimits` (its V01, V24); its Phase 0 is done and its Phase 1 has not started | 0024 MADR rows V01, V24; 0024 PLAN Execution Record |
| 0024's V21 pins A1, A20 (a wrapper around the tool handler deletes the key from the `ToolRequest`) and M12, and reports "what a middleware's `Parameters()` view shows" to 0044 | 0024 MADR row V21 |
| The grant's shape: `_meta` `io.github.maccavelli/hfscGrant` carries `grantId`, `secret` and `expiresAt`, all required; at mint, `grantId` is `hex(16 bytes)` (32 lowercase hex characters), `secret` is `RawURLEncoding(32 bytes)` (43 base64url characters), `expiresAt` an RFC 3339 time | magictools at `4544c76`, 0044 MADR Appendix A.3 `:2323`, grant lifecycle `:2398-2399`, ID format `:2257` |
| Grants are minted only for stdio children the broker spawned, never for a network transport | magictools at `4544c76`, 0044 MADR section 9 `:1161-1162` (crypto review C11) |
| Next record number at drafting | `python3 scripts/check_records.py --next` printed `0025` |

### Record probes (scratch clone of `9873368`, session host, package `./mcp` only)

Each probe was a throwaway in-package test in a scratch clone
(`<scratch>/gml-hook/clone`); the tree was not touched. Command: `env
GOWORK=off CGO_ENABLED=0 go test -count=1 -v -run 'TestProbe' ./mcp`, exit 0.
The strip in PR-1 is a prototype only: an extra go-sdk receiving middleware
added outermost in the test, which copies the request and its params and calls
`SetMeta` with a map lacking the key. It is not the decided site (H04).

| Probe | What ran | Result |
| :--- | :--- | :--- |
| PR-1 | `Observation`, `Authorize`, `Admission`, two `UseMiddleware` links and a tool handler each record whether they see the key, on an in-memory pair; once without a strip, once with the prototype strip, which also puts the value on the context | Without: the order is pre-site, observation, authorize, admission, user1, user2, handler, and every one sees `"grant-canary-probe"`. With: the prototype finds the value as a Go `string`; no layer and not the handler's `Params` see the key; the handler's other `_meta` is intact; the context value set at the strip site is visible in every layer's context and in the handler's |
| PR-2 | Raw legacy-era frames over `transport.IO` pipes, each carrying the key in `_meta`, with an `Observation` link that records the full error chain and a `Diagnostics` sink | `progressToken` an object, and `arguments` a string: wire `-32602` "mcp: protocol error: rejected before user middleware"; observation sees an empty view; no message, cause or diagnostic contains the value. Unknown tool: "Unknown tool: nosuchtool", value absent. **A frame whose params go-sdk itself cannot decode (`"name":5`, or `_meta` a string) is refused by go-sdk before any receiving middleware with `-32602` and a message that quotes the raw params, grant value included**; no go-mcp-lib layer runs. Aside, not judged: observation also records a rejection for the legacy `notifications/initialized` frame sent without params |
| PR-3 | `fmt` of a context holding a value under an unexported key | A `string` value prints: `context.Background.WithValue(mcp.key, grant-canary-probe)`. An unexported struct value prints its type only, with `%v` and `%+v`: `context.Background.WithValue(mcp.key, mcp.redacted)` |
| PR-4 | `_meta` values sent with `CallToolWithParams`; what go-sdk decodes and what the handler's `Params.Meta.Additional` holds today, with no strip | go-sdk decodes `_meta` into `map[string]any` with numbers as `float64`. `9007199254740993` reaches the handler as `9007199254740992`; `1.5e300` as `1.5e+300`; `{"b":1,"a":"<x>"}` as `{"a":"<x>","b":1}`; `null` as `null`; `"café <tag>"` as `"café <tag>"`. A sibling `progressToken` is intact in every case |

## Decision Drivers

* The owner's ruling of 2026-12-15: go-mcp-lib provides the mechanism, and
  HFSC does not take the adopter's `Observation` slot.
* 0044 A20 and section 9: no layer, no log and not the handler's parameters
  see the grant; the handler path still reads it (A1).
* `Observation` stays the trusted outermost layer that "surrounds rejections as
  well as successful dispatch" (`mcp/middleware.go:19`). No adopter code should
  run outside it.
* Additive only: with nothing registered, every existing behaviour and error is
  unchanged, including `Observation`'s second-install error.
* Few exported names, no go-sdk type reachable (magictools never imports
  go-sdk), no new dependency (go-mcp-lib keeps go-sdk).
* Concurrency safe per request, proven by repeat-race runs.
* Local first: three hosts (this macOS machine, the Linux machine, the Windows
  laptop in native Windows), never WSL. The owner commits, tags and pushes.
* HFSC P5's start, and 0024's tag, which P5 also waits for (0044 F7).

## Considered Options

* A. **Declarative pre-observation `_meta` redaction.** The server registers
  `_meta` keys; the library removes them from the request before every layer
  and hands their values only to the innermost dispatch context, where the
  handler reads them by key.
* B. **Pre-observation request hook.** An adopter function sees each request's
  `_meta` before any layer, may rewrite it and may return a new context.
* C. **Chained Observation layers.** `Observation` accepts more than one link;
  links nest in install order.

The three are compared in row H02 and in "Pros and Cons of the Options".

## Decision Outcome

Chosen option: "A", because it meets every driver: the library, not adopter
code, runs before `Observation`; the value never reaches a layer, neither in
the request view nor in the context; and it adds two exported names. The owner
ruled it on 2026-12-15, verbatim: "Declarative RedactMeta (Recommended)" (row
H02). B, the literal form of the ruling's "pre-observation hook", and C are not
built.

The owner also ruled H12 ("Broker scrubs by value (Recommended)") and H26
("Fold into v0.2.0 (Recommended)") on 2026-12-15. ~~No row is open.~~ *(Amended
2026-12-19: none of this record's rows is open; ~~0024's row V58, the tag push
and the `verify` run of C, is open and gates this record's tag push; see H35.~~
*ruled 2026-12-19:* 0024's row V58 is decided, verbatim: "Tag waits for green
verify (Recommended)"; this record's tag push follows it (H35). The
single-certification amendment is ruled and the front matter stays
`accepted`. 0024's row V63, added the same day, ~~is open there and gates the
joint tag push only when a `verify` run ends neither green nor red~~ *is ruled
there, verbatim: "One rerun if outside tests (Recommended)"; this record
follows it (H35); no row of this record is open.)* The owner
accepted this record and its PLAN on 2026-12-15, verbatim: "Accept all, commit
(Recommended)", given subject to a final delta check after this record pass.
Each PLAN phase waits for the owner's `do phase N`.

### State table

Each row is decided (outcome, the check that pins it), out of scope (reason),
or open. Plants are listed in the PLAN; each is seen failing on a scratch copy,
never in the tree.

| ID | Condition | Status and outcome | Check that pins it |
| :--- | :--- | :--- | :--- |
| H01 | The owner's ruling on 0044 P0 finding 1 | decided (owner ruling, 2026-12-15, option "Ask go-mcp-lib for a hook", verbatim: "A go-mcp-lib change for multiple Observation layers or a pre-observation hook. Cleanest API; a new go-mcp-lib record/release, delaying HFSC P5."): go-mcp-lib adds the mechanism under this record and releases it (H26); `hfscmcp` does not occupy the `Observation` slot | this record's acceptance; H26's release |
| H02 | API shape | decided (owner ruling, 2026-12-15, verbatim: "Declarative RedactMeta (Recommended)"): option A. The API is `(*Server).RedactMeta(keys ...string) error` and `RedactedMeta(ctx, key) (jsontext.Value, bool)`; rows H03 to H21 stand as written for A. Options B and C are not built: no hook type, no `PreObservation` method, and `Observation` keeps one link. The options as put, with a correction to (b)'s cost, are below | `TestOwnedPublicAPI`; the `go doc -all` comparison (H23); plant P11 |
| H03 | Exported names and signatures (option A) | decided: two exported names, in a new file `mcp/redact_meta.go`. `func (s *Server) RedactMeta(keys ...string) error` registers `_meta` keys to remove. `func RedactedMeta(ctx context.Context, key string) (jsontext.Value, bool)` returns a removed value. `jsontext` is `encoding/json/jsontext`, the type `protocol.RequestMetaObject.Additional` already uses. No new type is exported | `TestOwnedPublicAPI` with `RedactedMeta` registered (the method is reached through `Server`); the `go doc -all` comparison (H23) lists exactly these two from this record |
| H04 | Where the removal runs, and the order guarantee | decided: in `liveReceiving`, after the panic recovery and `legacyRequestView` (`mcp/dispatch.go:97-108`) and before `chainSnapshot` and the observation wrap (`:109-162`). So for every request it happens before `Observation`, the mandatory gate, `checkIngress`, `beginOperation`, `enforce`, output validation, `Authorize`, `Admission`, every `UseMiddleware` link and go-sdk dispatch. It runs once per received message, on that message's goroutine | `TestRedactMetaRunsBeforeEveryLayer` (new: every layer, on success and on a rejection, records that its view has no key); plant P1 |
| H05 | Which messages and which `_meta` | decided: every request and notification the server receives, every method, both eras. Only the params' top-level `_meta` object is examined; a `_meta` nested in arguments, content or results is not | `TestRedactMetaEveryMethod` (new: `tools/call`, `prompts/get`, `resources/read`, `completion/complete`, and `notifications/progress` sent as a raw frame; one case with the key nested inside `arguments._meta`, which stays); plant P15 |
| H06 | Registered key absent; `_meta` absent; params absent or null | decided: the message is forwarded as received, the same go-sdk request value, and `RedactedMeta` returns `(nil, false)` in the handler. *Amended 2026-12-20 (Phase 0 pass 1, the H16/H18 types row; folded in by the owner's ruling on H13, verbatim: "Split H13 into two eras (Recommended)"):* with params absent, go-sdk's `GetParams()` is a non-nil interface holding a typed-nil pointer for `ping`, `notifications/initialized` and `notifications/roots/list_changed`, and `GetMeta()` on it panics (nil dereference). The strip therefore tests params with `paramsAbsent` (`mcp/middleware_bridge.go:50-57`) before it reads `_meta`, and forwards such a message untouched. The `params-absent` case runs through installed layers, so it is green only once [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)'s Phase 6 (rows L1 to L17) has landed, which the phase order puts before this record's Phase 1 | `TestRedactMetaEveryMethod` cases `key-absent`, `meta-absent`, `params-absent` (a legacy `ping` without params); *added 2026-12-20:* case `params-absent-null` (`"params": null`), and in-package, the strip helper given a request whose `Params` is a typed nil returns it unchanged without panicking; plant P18 |
| H07 | Registered key present, with any JSON value (string, number, object, array, `true`, `null`); the key twice; the key spelled with an escape | decided: the key is removed from what every layer and the handler's `Params` receive. Every other `_meta` member is kept: `progressToken`, the `io.modelcontextprotocol/*` members, other `Additional` keys. Several registered keys present are all removed. Over `transport.IO`: the same key twice in one `_meta` is refused by the transport's raw check before any layer runs (duplicate member name, `codec.ValidateRaw`, `codec/codec.go:72-88`), and the refusal names the key, never the value; the key spelled with an escape (`"io.github.maccavelli\/hfscGrant"`) decodes to the registered key and is removed | `TestRedactedKeyNeverInLayers` (new: `Parameters()` of `Observation`, `Authorize`, `Admission` and two user links, and the handler's `Params`, have no key; `fmt.Sprintf("%+v")` of each view has no canary; the sibling members are intact; raw-frame cases over `transport.IO`: `duplicate-key`, refused with no layer run and no canary in the reply, and `escaped-key`, stripped); plant P2 |
| H08 | The grant's path to the handler (A1) | decided: the removed values are held per request and attached to the context only at the innermost dispatch point, `checkedDispatch` (`mcp/dispatch.go:128-147`), after every layer has run. `RedactedMeta(ctx, key)` returns `(value, true)` in a tool, prompt, resource or completion handler of that request, and `(nil, false)` in every layer's context, for an unregistered key, and for a context of another request. A layer that short-circuits never causes the values to be attached | `TestRedactedMetaReachesHandler` (new: tools, prompts, resources; `RedactedMeta` false in each layer, true in the handler); plant P3 |
| H09 | The bytes `RedactedMeta` returns | decided: exactly what `ToolRequest.Params.Meta.Additional[key]` holds for the same request when nothing is registered, which is today's A1 path. PR-4 shows that path is not the sent bytes: numbers pass through `float64` (`9007199254740993` arrives as `9007199254740992`), `<`, `>` and `&` are escaped, object members are sorted and whitespace is dropped. That projection is unchanged here. The grant's real shape (magictools 0044 Appendix A.3) is an object `{grantId, secret, expiresAt}`: `grantId` 32 lowercase hex characters, `secret` 43 base64url characters, `expiresAt` an RFC 3339 time ending `Z`. Sent with any member order and whitespace, it arrives as `{"expiresAt":…,"grantId":…,"secret":…}`, members sorted, no whitespace, and each member's value byte for byte, because none of those alphabets holds `<`, `>`, `&`, a non-ASCII character or a number (reported, More Information) | `TestRedactedMetaMatchesUnredactedProjection` (new; the first vector is the grant object sent as `{ "secret": "<43 base64url>", "grantId": "00112233445566778899aabbccddeeff", "expiresAt": "2026-12-15T10:00:00Z" }`, expected byte for byte as the sorted, whitespace-free object with each value unchanged; then `"café <tag>"`, `9007199254740993`, `1.5e300`, an array, `null`; each compared with the unredacted handler's bytes); plant P4 |
| H10 | The value printed through a context | decided: the holder on the context is an unexported struct, never a `string` or a `fmt.Stringer`, so `fmt` of a context that holds it prints the type, not the value (PR-3). This covers the handler's context and the context the `Diagnostics` sink receives on a handler panic | `TestRedactedMetaNotPrinted` (new: `%v` and `%+v` of the handler's context, and of the sink's context on a forced tool panic, contain no canary); plant P5 |
| H11 | Library errors, observation's rejection view, wire messages and `Diagnostics` events | decided: the removal precedes every library check, so no error, rejection view, wire message or diagnostic the library builds after it can contain the value. PR-2 shows that today's library rejections quote no `_meta` value either | `TestRedactMetaRejectionPaths` (new: canonical rejection with `progressToken` an object and with `arguments` a string, unknown tool, an input-schema failure, a tool panic; every observed error chain, wire message and `Diagnostic` has no canary) |
| H12 | go-sdk's own refusal of params it cannot decode, which quotes the raw params, grant included, in its `-32602` message (PR-2) | decided (owner ruling, 2026-12-15, verbatim: "Broker scrubs by value (Recommended)"): out of scope in go-mcp-lib; no code here. Verified: go-sdk `v1.8.0` quotes the raw params at `mcp/shared.go:349`, called from `:211-213` before any receiving middleware; go-mcp-lib never records the reply (no `Logger`, no `EventStore`, no `Diagnostics` event); the broker's client gets the error back unchanged (`mcp/transport_lifecycle.go:28-31,64-68`). magictools 0044 owns the mitigation: a value-based scrub of the grant, with a canary test. 0044's key-based redaction does not cover this reply: the value sits inside the error message, quoted and escaped, under no `_meta` key. The earlier claims that it does (the H12 options and More Information) are corrected below | `TestRedactMetaSDKPreDecode` (H13), characterization cases `reply-quotes-params` (the reply is `-32602` and its message contains the canary) and `reply-unchanged` (the client's error carries go-sdk's message as sent; no layer, observation or `Diagnostics` sink saw the frame); plant P12. *Amended 2026-12-20 (Phase 0 deviation D2, folded in by the owner's ruling on H13, verbatim: "Split H13 into two eras (Recommended)"):* the client's `err.Error()` is sanitized (`mcp: tool call error: request failed`) and carries no canary; go-sdk's message, canary included, is in the unwrapped chain only (`*fmt.wrapError`, then `*jsonrpc2.WireError`). `reply-unchanged` asserts on the chain: `errors.As` to the wire error, whose message equals go-sdk's as sent; it never asserts on `Error()`. Reported to magictools 0044: a value scrub of `err.Error()` alone sees nothing; one that formats the chain sees the canary |
| H13 | `_meta` that is not a JSON object | decided: ~~go-sdk refuses the request before any receiving middleware (PR-2), so the removal never runs and no layer runs. The reply is H12's~~ *amended 2026-12-20 (Phase 0 deviation D1; owner ruling, verbatim: "Split H13 into two eras (Recommended)"; record edit only, no code):* the removal never runs and no layer runs, in either era; what the peer sees differs by era. **Legacy session:** go-sdk refuses the request before any receiving middleware and answers `-32602`, its message quoting the raw params, canary included (PR-2; H12's reply). **Modern session:** the transport refuses the frame first (`transporthandle.Error("transport: missing or unsupported request revision")`) and ends the connection with no reply; no canary is in the recorded failure, and the client's chain is `calling "tools/call": EOF`. H11 and H12 hold in both eras | `TestRedactMetaSDKPreDecode` (new, characterization): ~~`_meta` a string and `name` a number, each answered `-32602` and seen by no layer~~ *amended 2026-12-20:* case `meta-string-legacy` (`-32602`, the message quotes the params, no layer ran); case `meta-string-modern` (no reply, the session ends, no layer ran, no canary in the session's recorded failure or the client's error chain); case `name-number`, both eras (`-32602`, no layer ran, the session stays open, as Phase 0 saw) |
| H14 | `RedactMeta` inputs | decided: each of these returns an error, and nothing from that call is registered: a nil server; no keys; an empty key; a key that is not valid UTF-8; a key outside the `_meta` key grammar of the schema's `MetaObject` (`schema/inputs/2026-07-28/schema.json:2065`), so `bad key`, `-x`, `x-`, `com./x`, `1com/x` and `/x` are rejected; a key whose prefix the schema reserves, any prefix whose second label is `modelcontextprotocol` or `mcp`, compared ASCII case-insensitively, so `io.modelcontextprotocol/x`, `dev.mcp/x`, `org.modelcontextprotocol.api/x`, `com.mcp.tools/x` and `dev.MCP/x` are rejected; and `progressToken` (read by the library and go-sdk for progress). `io.github.maccavelli/hfscGrant`, `com.example.mcp/x` (second label `example`), `x` and `com.example/` (a prefix with an empty name, which the grammar allows) are accepted. A key already registered, or repeated in one call, is accepted once | `TestRedactMetaRegistration` (new: one case per input above, rejected and accepted); plants P6, P13, P14 |
| H15 | When registration takes effect; removal of a key | decided: `RedactMeta` may be called before or after `Connect`. The registered set is copied per message under `s.mu`, as the chain is (`mcp/middleware.go:199-211`): a message whose `liveReceiving` began before the call returned uses the earlier set. A key cannot be unregistered | `TestRedactMetaRegistration` case `after-connect` (a connected pair; the next call is stripped; repeat race, H28) |
| H16 | Concurrency | decided: the received go-sdk request is never mutated: the removal copies the request and its params and sets a new `_meta` map (PR-1's prototype). The removed values are held per message, never in shared state. The registered set is read under `s.mu` | `TestRedactMetaConcurrentRequests` (new: 64 concurrent calls, each with its own grant, on stream and in-memory pairs; an `Admission` link holds every request at a barrier until all 64 have reached it, so every strip has run before any request is dispatched, then releases them; a barrier not reached within the test's bound is a FAIL line, not a hang; each handler reads its own grant; no layer sees any); `TestRedactMetaReceivedRequestUnchanged` (new, in-package: an outer go-sdk middleware's request still has the key after the call); repeat race (H28); plants P7, P8 |
| H17 | Ordering under concurrent requests | decided: per message, the removal happens before that message's `Observation` (H04); no cross-message order is promised or needed | `TestRedactMetaConcurrentRequests` records, per request, that observation's view has no key and that the handler's value is its own, under `-race -count=50` with `GOMAXPROCS=2` |
| H18 | The request cannot be copied (an unsupported go-sdk params representation) | decided: fail closed. The message is rejected as `ErrProtocol` "rejected before user middleware" through observation's rejection path (`mcp/middleware_bridge.go:400-418`): `Observation` receives the empty `RequestContext[p.JSONValue]{}` and the rejection, never the source request's view, and the message is never forwarded with the key | `TestStripMetaFailsClosed` (new, in-package: the strip helper takes its copy function as a parameter; an injected failing copy gives the rejection; the test asserts that observation's request equals `RequestContext[p.JSONValue]{}` and that `%+v` of the rejection's error chain has no canary); plants P9, P10 |
| H19 | Nothing registered | decided: `liveReceiving` forwards the received request value itself, unchanged; `Observation`, `Authorize`, `Admission` and `UseMiddleware` behave and fail as today (a second `Observation` still returns "already installed"); 0024 V21's A1, A20 and M12 tests are unchanged | `TestRedactMetaUnusedUnchanged` (new: the strip helper given an empty set returns the very request value it received, compared with `==`; layers see the key as today; a second `Observation` errors); `go test ./mcp` unchanged; plant P17 |
| H20 | Protocol eras and transports | decided: the same on legacy and modern sessions, on stream and HTTP JSON; on a legacy session the removal runs after `legacyRequestView` adds the protocol members | `TestRedactMetaBothEras` (new: raw legacy frames over `transport.IO`; modern in-memory and HTTP JSON pairs) |
| H21 | Input-required rounds and sealed request state | decided: `_meta` is outside the state digest (`mcp/requeststate.go:363`), so removing a key changes no binding; a second round may carry a different grant | `TestRedactMetaRequestStateUnaffected` (new, characterization: a state sealed on a round with one grant opens on a round with another) |
| H22 | Client side | out of scope: the library's client sends `Meta.Additional` unchanged (0024 V21, A1) and no client-side consumer needs redaction of server-to-client requests | none |
| H23 | Compatibility | decided: additive. No exported declaration of `mcp`, `protocol`, `transport` or `codec` is removed or changes signature; this record adds exactly `Server.RedactMeta` and `RedactedMeta`. With 0024 under H26, the names the joint candidate adds against 0024's Phase 0 HEAD output are exactly four: `mcp.ResourceError`, `transport.StdioWithLimits`, `(*Server).RedactMeta` and `RedactedMeta` | `go doc -all` of the four packages at the base and at the candidate, compared (PLAN Phases 0 and 4, the latter run as 0024's Phase 5 step 2); `TestOwnedPublicAPI`; plant P16 |
| H24 | go-sdk reachability | decided: neither name exposes a go-sdk type; `jsontext.Value` is standard library | `TestOwnedPublicAPI`'s reachability walk (`mcp/api_external_test.go:73-98`) |
| H25 | Dependencies | decided: none added, removed or re-versioned; go-sdk stays | `git diff` of both modules' `go.mod` and `go.sum` empty at the candidate |
| H26 | Release | decided (owner ruling, 2026-12-15, verbatim: "Fold into v0.2.0 (Recommended)"): this record ships in `v0.2.0` together with 0024: one candidate, ~~one gate pair~~ *(amended 2026-12-19, H35: one gate run, not a pair)*, one tag. 0024 is amended (dated; re-accepted 2026-12-15): its API list is four names (`mcp.ResourceError`, `transport.StdioWithLimits`, `(*Server).RedactMeta`, `RedactedMeta`); V01, V24, V31, V35 and its PLAN's Scope are updated; its Phase 5 step 2 expects the four names; its tag waits for this record's build (0024 row V57). Landing order: this PLAN's Phases 1 to 3 land after 0024's Phase 4 and before 0024's Phase 5; this PLAN's Phases 4 to 7 run as 0024's Phases 5 to 8, once. Shared files, in order: `mcp/api_external_test.go` (0024 Phase 2 registers `ResourceError`, then this PLAN's Phase 2 registers `RedactedMeta`); `tools/test-inventory.json` (0024 Phases 2 and 3, then this PLAN's Phase 2); `CHANGELOG.md` (0024 Phase 4 writes the `[0.2.0]` entry, then this PLAN's Phase 3 adds its Added item to that entry). A later edit adds to the earlier one and never rewrites it | 0024 Phase 5 step 2's comparison lists exactly the four added names; H31's check over both Scope lists; plant P16 |
| H27 | Docs and CHANGELOG | decided: godoc on both names states H04, H07, H08, H10 and H14; `docs/architecture.md:104-110` says the registered `_meta` keys are removed before trusted observation; `CHANGELOG.md` gains an Added item naming both, in the `[0.2.0]` entry 0024's Phase 4 writes (H26) | read back in full; `make docs-check`, `make markdownlint` exit 0 |
| H28 | Tests, repeat race and hosts | decided: single-package `go test ./mcp` may run on the session host; every suite, gate and `-race` run goes through `run-heavy` or `run-on-host`, one heavy run per host, nothing on WSL. The new tests that start goroutines (every test above except `TestStripMetaFailsClosed`; `TestRedactMetaRegistration` is included, because its `after-connect` case needs a connected pair) run `-race -count=50` with `GOMAXPROCS=2` on this macOS machine and the Linux machine before the commit (*amended 2026-12-21, owner verbatim "Fewer repeats on Linux": the Linux leg runs `-count=20`, in the pre-push preflight; the 4-CPU Linux machine's `-count=50` run hit its 100-minute cap with zero DATA RACE lines and no hung test, and the macOS `-count=50` run, exit 0 in 3367 s, stays the 50-repeat evidence; the `-count=20` Linux run passed, `ok` in 3021 s, no DATA RACE*). Each new test is added to `tools/test-inventory.json`; coverage stays at or above 80% | the run logs; `make inventory-check`, `make coverage-check` exit 0 |
| H29 | Gates, tag and proxy | decided: as 0024 V30, V39, V40, V29 and V34, run once for the joint candidate as 0024's Phases 6 to 8 (H26): three-host `make preflight`, `make vuln-evidence`, `make verify-receipt` and the disclosure guard before the `main` push ~~and again before the tag push~~ *(amended 2026-12-19, H35: one certification covers both pushes; the tag is cut before `verify-receipt`, which reads the `main` line and the tag line in one run)*; an annotated tag the owner cuts and pushes on an explicit ask; the version resolvable through the public proxy | PLAN Phases 5 to 7 |
| H30 | Identifiers | decided: committed text names no host, account or real-machine path; hosts are described, scratch paths are `<scratch>/…` | the global pre-push disclosure guard before each push |
| H31 | Scope of the lifted pause | decided: the build touches only the PLAN's Scope files; nothing else in go-mcp-lib moves under this record. For the joint candidate (H26), `git diff --name-only 23c8bca` names only files in the union of this PLAN's Scope and 0024's PLAN Scope (0024 V35). *Amended 2026-12-20 (owner ruling on 0027 N13, verbatim: "Skip the pin commit by SHA (Recommended)"):* the 0027 npm pin commit P lands on `main` first and is skipped by SHA, as 0024 V35 now says; ~~0019's Phase 6 commit is treated as 0019's open row L13 rules~~ *amended 2026-12-20 (owner ruling on 0019 L13, verbatim: "Skip it by SHA, like the pin commit (Recommended)"):* 0019's Phase 6 commit Q is skipped by SHA too, as 0024 V35 now says | `git diff --name-only` at the candidate, checked against both Scope lists together; *amended 2026-12-20:* `git diff --name-only 23c8bca P^` and `git diff --name-only P <candidate>` each within the union, and `git diff --name-only P^ P` equal to 0027's commit list (0024 P59); *amended 2026-12-20, 0019 L13:* the three ranges `23c8bca Q^`, `Q P^` and `P <candidate>` each within the union, `git diff --name-only Q^ Q` equal to 0019 Phase 6's list, `Q` an ancestor of `P` (0024 P60). *Amended 2026-12-21, recorded after the tag push (owner ruling, verbatim: "Skip F; record after tag push (Recommended)"):* the red-CI fix commit F (`bc047aa`, "fix(setup-ci-npm): install pinned npm into the resolved npm's prefix") is skipped by SHA like P and Q; the ranges become `23c8bca Q^`, `Q P^`, `P F^` and `F <candidate>` (empty when the candidate is F, as it was); `git diff --name-only F^ F` equals F's 7-file list (`scripts/gate_common.py`, `scripts/make_tasks.py`, `scripts/test_make_tasks.py`, and the 0027 and 0025 MADR and PLAN). It was recorded after the push so the certified candidate stayed F. |
| H32 | How `hfscmcp` uses it | out of scope here, 0044's P5: `hfscmcp` calls `RedactMeta("io.github.maccavelli/hfscGrant")` when it registers its tools and reads `RedactedMeta` in its handler wrapper; the facts are reported (More Information) | none here |
| H33 | A registered key's value sent as an HTTP request header | out of scope: `RedactMeta` covers params `_meta` only, and a header is not redacted. Headers reach every layer's view and the handler's `ToolRequest` (`mcp/middleware_bridge.go:59-63`, `mcp/tools.go:126`). HFSC grants travel on stdio only (magictools 0044 crypto review C11, section 9 `:1161-1162`), so no header carries one. A header-borne secret needs its own record | none |
| H34 | 0025's build stops after H26 joined the releases | decided (the H26 ruling's fallback, 2026-12-15): if this record's build stops (a blocker in its Phases 0 to 3) and the owner invokes this fallback, 0024 tags `v0.2.0` alone with its two names: its V01 and V24 expected set is two names again and its V35 check uses its own Scope only. Any 0025 commit already on `main` is reverted by the owner with a revert commit (no history rewrite) before 0024's Phase 5. This record moves to `v0.3.0`: its API base is `v0.2.0` (PLAN Phase 0 step 3), and its Phases 4 to 7 run on their own | if invoked: 0024 Phase 5 step 2 lists exactly `ResourceError` and `StdioWithLimits`; `git diff --name-only 23c8bca` names only 0024's Scope; this PLAN's Phase 4 then compares against `v0.2.0` |
| H35 | One certification for the `main` push and the tag (added 2026-12-19) | decided (owner ruling, 2026-12-19, verbatim: "do this, yes", to "Should I amend 0024 and 0025 so one three-host preflight certifies both the main push and the v0.2.0 tag (dropping P7's re-run), and let 0024 P4 and 0025 P0 run side by side?"): as 0024 rows V39, V40 and V59 to V61, run once for the joint candidate: no second preflight and no second `vuln-evidence`; the tag is cut at C, and one `verify-receipt` run reads the `main` line and the tag line (the receipt is keyed to the commit, the evidence is single use); both pushes fall inside the hour. ~~0024 V58, whether the tag push waits for `verify` on C, is **open** and is ruled there; this record's tag push waits for it~~ *Ruled 2026-12-19 (0024 V58, owner ruling verbatim: "Tag waits for green verify (Recommended)"):* the owner pushes `main`, the `verify` run of C finishes green, and only then is the tag pushed, inside the hour; past the hour, the three-host preflight and `vuln-evidence` run once more and `verify-receipt` reads the tag line alone; no red commit is tagged. A run neither green nor red is 0024 V63 (~~open~~ *ruled 2026-12-19, verbatim: "One rerun if outside tests (Recommended)"*): one `gh run rerun --failed` on C, only when no step named `Pre-add check`, `Coverage check`, `Race` or `Conformance` failed in `gh run view --json jobs`; a test-step failure, or a second non-green run, is red | PLAN Phases 5 and 6; 0024's plants P20, P21, P53, P54 *(and P55, 2026-12-19; P56 and P57, V63)* |
| H36 | Phase 0 beside 0024's Phase 4 (added 2026-12-19) | decided (the same ruling; 0024 row V62): Phase 0 may start once 0024's Phase 3 is committed (`5fe2224`). It writes no file in the tree and reads a scratch clone of the committed `HEAD`; its record entry waits for 0024's Phase 4 commit. Phase 1 still waits for that commit (both write `CHANGELOG.md` and docs). The only paths 0024's Phase 4 writes are `CHANGELOG.md`, `docs/README.md`, doc comments in source files, the 0016 and 0019 records and its own pair; this record's Phase 0 reads none of them from the working tree | PLAN Phase 0 step 1 (amended); `git status --porcelain` after Phase 0 lists no path it wrote |

### Ruled rows: options as put to the owner

Kept as they were put, with each ruling and any correction marked and dated.

**H02, API shape.** Each option is grounded in `liveReceiving`
(`mcp/dispatch.go:92-182`) and the chain (`mcp/middleware.go:16-59`).

*Ruled 2026-12-15, verbatim: "Declarative RedactMeta (Recommended)": option
(a). Row H02.*

* (a) **Declarative redaction, recommended.** Signatures: `func (s *Server)
  RedactMeta(keys ...string) error` and `func RedactedMeta(ctx
  context.Context, key string) (jsontext.Value, bool)`; two new exported
  names. Ordering: library code at H04's site, before `Observation`; values
  attached after the last layer (H08). Errors: only at registration (H14); a
  copy failure fails closed (H18). Concurrency: per-message copy and holder,
  registered set read under `s.mu` (H16). What it takes: one field on `Server`
  (`mcp/server.go:151-154`), the strip helper and the holder in
  `mcp/redact_meta.go`, a call in `liveReceiving` after `:105-108`, and the
  attach in `checkedDispatch` (`:128-147`). Cost: removal only, by exact key;
  an adopter cannot rewrite `_meta` or reject on it before `Observation` (that
  stays the job of `Authorize`, which sees the request without the key).
* (b) **Request hook.** Signatures: `type MetaHook func(ctx context.Context,
  method string, meta map[string]jsontext.Value) (context.Context,
  map[string]jsontext.Value, error)` and `func (s *Server)
  PreObservation(hook MetaHook) error`; two new exported names, hooks run in
  install order. Ordering: adopter code at H04's site, before `Observation`.
  Errors: a returned error rejects the message through observation's
  rejection path (`mcp/middleware_bridge.go:400-418`); a rewrite of
  `progressToken` or an `io.modelcontextprotocol/*` member needs a guard and
  its own error; a panic is recovered by `liveReceiving` as `-32603` and a
  `handler-panic` diagnostic, outside `Observation`. Concurrency: the hook
  runs concurrently for concurrent messages; the library copies the map in
  and the request out. Cost: adopter code runs outside the trusted
  observation layer (`mcp/middleware.go:19`), so a hook's failure is
  invisible to `Observation`; ~~the hook carries the grant to the handler on
  its returned context, which every layer then holds, and which `fmt` prints
  if the value is a `string` (PR-3);~~ each `hfscmcp` would re-implement H07
  to H10 itself. It is the most general form, and the literal reading of the
  ruling.
  *Corrected 2026-12-15, with the ruling:* the cost "the context reaches every
  layer" came from how (b) was drafted (a hook that returns a context), not
  from a hook as such; a hook could hand its values to the innermost point as
  (a) does. (b)'s real costs are adopter code running outside `Observation`,
  and every adopter re-proving H07 to H10.
* (c) **Chained Observation.** Signature unchanged: `func (s *Server)
  Observation(m Middleware) error`, with `observeChain` becoming a slice;
  zero new exported names. Ordering: the first link installed is outermost,
  so the order depends on whether the adopter or `hfscmcp` installs first.
  Errors: the second install, which errors today (`:154-155`), succeeds: a
  behaviour change for any caller relying on it. Concurrency: unchanged
  (snapshot per message). Cost: an adopter's observation installed before
  `hfscmcp`'s sees the grant, which no type or test in this repository can
  prevent; each extra link decodes its own owned view
  (`mcp/middleware_bridge.go:356`); the grant still travels to the handler by
  a context value every inner layer holds, as in (b).

**H12, go-sdk's pre-middleware refusal quotes the raw params.** PR-2: a
`tools/call` whose params go-sdk cannot decode is answered by go-sdk, before
`liveReceiving`, with `-32602` "handling 'tools/call': invalid params:
unmarshaling …" quoting the params, grant included. The reply goes only to the
peer that sent the frame; no go-mcp-lib layer, error or diagnostic sees it.

*Ruled 2026-12-15, verbatim: "Broker scrubs by value (Recommended)": option
(a), with its mitigation corrected below. Row H12.*

* (a) **Out of scope here, reported to 0044, recommended.** The sender is
  MagicTools' broker, which minted the grant~~, and 0044 section 9 already
  requires every log and frame tap to redact the grant before formatting~~.
  Cost: a JSON-RPC error reply that carries the grant crosses the wire back to
  the broker; this record's guarantee covers only what runs after go-sdk has
  decoded the request.
  *Corrected 2026-12-15, with the ruling:* 0044's key-based redaction does not
  cover this reply. The grant is quoted and escaped inside the error's message
  text (go-sdk `mcp/shared.go:349`), under no `_meta` key, and the broker's
  client returns that error unchanged (`mcp/transport_lifecycle.go:28-31,64-68`).
  go-mcp-lib records nothing of it (no `Logger`, no `EventStore`, no
  `Diagnostics` event). magictools 0044 owns the mitigation: a value-based
  scrub of the grant from anything it logs or forwards, with a canary test.
* (b) **Replace go-sdk's invalid-params message with a fixed text.** Before
  the reply is written, the library maps go-sdk's pre-middleware
  invalid-params errors to `-32602` "Invalid params". Cost: a change in the
  outbound path of `internal/transporthandle` for every such reply on both
  eras and every transport, a wire-message change in the CHANGELOG, new
  tests, and a wider lift of the pause.
* (c) **Remove only registered keys' values from that message.** Cost: string
  surgery on error text, which PR-2 shows is escaped twice in the message
  (`\\\"grant-canary-probe\\\"`), so a value can escape a literal match; the
  first form that slips through leaks.

**H26, release.** 0024's Phase 1 has not started, so folding in now costs no
test rework there.

*Ruled 2026-12-15, verbatim: "Fold into v0.2.0 (Recommended)": option (a).
Rows H26 and H34; 0024's amendment of 2026-12-15 (its row V57).*

* (a) **Ship in `v0.2.0`, holding 0024's tag; recommended.** 0024 is amended
  and re-accepted: V01 and V24's expected added set grows from two names to
  four, V31's CHANGELOG entry gains the Added item, V35's scope and its PLAN's
  Scope gain this record's files, and its Decision Drivers' "no new exported
  name beyond" sentence is annotated. This PLAN's Phases 4 to 7 run once,
  jointly with 0024's Phases 5 to 8: one certified commit, one gate pair, one
  tag. Cost to HFSC P5: it waits for one tag, later than 0024 alone by this
  record's Phases 0 to 3 (tests, code, docs, the repeat-race runs), with no
  second release cycle. Cost to 0024: its tag waits for this build, and it is
  amended and re-accepted.
* (b) **Ship in `v0.3.0` after `v0.2.0`; P5 waits for it.** 0024 is unchanged
  and tags first. Cost to HFSC P5: a second full cycle after `v0.2.0` (three
  host preflight twice, `vuln-evidence` twice, two pushes, the proxy check)
  before P5 starts, and `fleet/go.mod` moves twice. Cost to 0024: none.
* (c) **Ship in `v0.3.0`; P5 starts on `v0.2.0` with the Observation-slot
  stripper.** 0024 is unchanged. Cost to HFSC P5: none in time; but
  `hfscmcp` first ships taking the adopter's `Observation` slot, the
  placement the ruling rejected, and changes again when it moves to
  `v0.3.0`, which adopters see. Cost to 0024: none.

## Consequences

* Good, because the grant never reaches `Observation`, `Authorize`,
  `Admission`, user middleware, the handler's parameters, a library error or a
  diagnostic, and the handler still reads it.
* Good, because `Observation` stays the single trusted outermost layer, and
  the adopter keeps it.
* Good, because the change is additive: with nothing registered, nothing
  changes.
* Good, because two exported names, no go-sdk type, no dependency.
* Bad, because the handler's value is today's lossy projection (PR-4), not the
  sent bytes: an object's members are sorted and its whitespace dropped. The
  grant's object (H09) still arrives with each value byte for byte, because
  its values are ASCII strings without `<`, `>` and `&`.
* Bad, because a frame go-sdk cannot decode is answered with the grant quoted
  (H12), outside this record's reach; magictools 0044 must scrub the grant by
  value, not by key.
* Bad, because a value sent as an HTTP header is not redacted (H33).
* Bad, because 0024's accepted record is amended and its tag waits for this
  build (H26).
* Neutral, because 0024 V21's A20 wrapper test stays valid: a handler wrapper
  can still delete keys from its own `ToolRequest`.

### Confirmation

The build is confirmed when every decided row's test is green, plants P1 to P17
were each seen failing on a scratch copy, the repeat-race runs passed on two
hosts, and `make preflight` certified the joint candidate on three hosts. The
release is confirmed by H29's tag and proxy reads.

## Pros and Cons of the Options

### A. Declarative pre-observation `_meta` redaction

* Good, because only library code runs before `Observation`.
* Good, because the value is attached after the last layer, so no layer's
  context holds it, and its holder does not print (PR-3).
* Good, because H07 to H10 are proven once, in go-mcp-lib, for every adopter.
* Bad, because it can only remove exact keys; any other pre-observation need
  is a new record.

### B. Pre-observation request hook

* Good, because it is general: rewrite, reject, enrich the context.
* Bad, because adopter code runs outside trusted observation, and its
  failures are invisible there.
* Bad, because ~~the hook's context value reaches every layer and prints if it
  is a string (PR-3), and~~ each adopter re-proves H07 to H10. *(Corrected
  2026-12-15: the context cost came from the draft's shape of (b); see H02.)*

### C. Chained Observation layers

* Good, because it adds no exported name.
* Bad, because safety depends on install order between independent packages.
* Bad, because it changes `Observation`'s documented second-install error and
  adds one owned-view decode per extra link.

## More Information

* Plan:
  [0025-PLAN-add-a-pre-observation-request-hook.md](0025-PLAN-add-a-pre-observation-request-hook.md).
* Related:
  [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  (amended 2026-12-15 under H26 and re-accepted); mcp-server-magictools
  `0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md` rows A1,
  A20, F7, section 9, Appendix A.3 and crypto review C11, and its PLAN's
  Phase P0 finding 1.
* This is a new number, not an amendment to 0024, because the API is its own
  decision; H26 joined its release to 0024's.
* Owner rulings of 2026-12-15, each recorded as a decided row: H02
  ("Declarative RedactMeta (Recommended)"), H12 ("Broker scrubs by value
  (Recommended)"), H26 ("Fold into v0.2.0 (Recommended)", with the fallback
  H34). Acceptance, 2026-12-15: "Accept all, commit (Recommended)", given
  subject to a final delta check after this record pass. The record review's
  fixes are written into H05, H07, H09, H14, H16, H18, H19 and H28, and add
  H33.
* Facts for magictools' 0044 (not edited here):
  * Under option A, `hfscmcp` registers the grant key and reads
    `RedactedMeta` in its tool wrapper; A20's "the child tool handler never
    sees the key" holds for the handler's `Params` and for every layer, and
    the P0 placement question (finding 1) is answered.
  * The grant arrives as today's projection (PR-4): the object's members
    sorted (`expiresAt`, `grantId`, `secret`) and its whitespace dropped, and
    each value byte for byte (H09). A value with a number, `<`, `>`, `&` or a
    non-ASCII character would not arrive byte for byte.
  * go-sdk answers a frame it cannot decode with the grant quoted in the
    message (H12, PR-2). ~~0044's frame-tap redaction covers that reply under
    H12 (a).~~ *Corrected 2026-12-15:* 0044's key-based redaction does not
    cover that reply; the broker's client receives it unchanged. 0044 owns a
    value-based scrub of the grant, with a canary test (H12).
  * A grant sent as an HTTP header would not be redacted (H33); 0044 C11
    keeps grants on stdio.
  * `RedactMeta` refuses a key outside the `_meta` grammar or under a
    reserved prefix (H14); `io.github.maccavelli/hfscGrant` is accepted.
* Observed, not judged: on a legacy raw session, observation records a
  rejection for `notifications/initialized` sent without params (PR-2).
  Reported to the coordinator; no row here.
* Grounding is at `9873368` and is re-checked in the PLAN's Phase 0.

### Amendment: one certification, and Phase 0 beside 0024's Phase 4, 2026-12-19

The owner's ruling is quoted at row H35. The evidence (the receipt is keyed to
the commit, a tag line peels to it, the evidence is single use so both lines go
in one `verify-receipt` run, `verify.yml` has no tag trigger and no release
job) is in
[0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md),
its amendment of the same date. Rows H26 and H29 are amended (the struck text
stays); H35 and H36 are added. The cases the single certification could miss,
the tag before `main`, a rejected `main` push, CI red after the tag exists and
the hour lapsing between the pushes, are 0024's rows V58 to V61, which this
record follows. ~~Its open row V58 is the only open item; this record does not
restate it.~~ *(V58 and V63 are both ruled in 0024; this record does not restate
them.)*

*Ruled 2026-12-19.* The owner ruled 0024's V58, verbatim: "Tag waits for green
verify (Recommended)"; H35 is annotated to mirror it. The amendment is ruled in
full and this record keeps `accepted`. 0024's missing-case review added V63 (a
`verify` run that ends neither green nor red), ~~open in 0024 and followed
here~~ *ruled in 0024 the same day, verbatim: "One rerun if outside tests
(Recommended)", and followed here (H35).*

### Amendment: Phase 0 deviations D1 and D2, and the scope check, 2026-12-20

Phase 0 pass 1 (the PLAN's Execution Record) found one difference from this
record and one refinement:

* **D1.** `_meta` as a string on a modern session is not answered `-32602`:
  the transport ends the connection with no reply before any layer. No value
  leaks and no layer runs, so H11 and H12 hold; H13's wording and its test's
  expectation did not.
* **D2.** The client's `Error()` is sanitized; go-sdk's message is in the
  unwrapped chain only, so H12's `reply-unchanged` must assert on the chain.

The owner ruled, verbatim: "Split H13 into two eras (Recommended)". The option
read: "A record edit only: H13 and TestRedactMetaSDKPreDecode get a legacy case
(-32602, params quoted) and a modern case (connection ends, no layer runs).
Also fold in the chain-assertion and nil-guard notes." Rows changed: H13 (two
eras, three cases), H12's check (the chain assertion), H06 (the `paramsAbsent`
guard from the H16/H18 types row, a `null` case, an in-package typed-nil case
and plant P18; and its dependency on 0019's Phase 6). No code is changed by
this amendment.

The owner's ruling on 0027 N13, verbatim: "Skip the pin commit by SHA
(Recommended)", amends H31's check to the ranges on either side of the npm pin
commit, mirroring 0024 V35. 0019's outbound half (owner ruling "Fix in v0.2.0
via a 0019 phase (Recommended)") lands before this record's Phase 1: the phase
order is in 0024's PLAN Prerequisites. Phase 0's N1 note is corrected in the
PLAN: a legacy param-less `ping` is refused only when a link is installed, the
outbound half that 0019's Phase 6 fixes.

The amendment is ruled in full; no row is open, and this record keeps
`accepted`.
