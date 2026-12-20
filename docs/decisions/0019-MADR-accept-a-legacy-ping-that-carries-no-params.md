---
status: accepted
date: 2026-12-20
decision-makers: repository owner
consulted: "this repository at 2773211 and at the v0.1.0 tag; the live logs of the mcp-server-magictools gateway of 2026-12-10; a scratch copy of both trees (nothing written to either); record pass of 2026-12-19 for the v0.1.1 patch release: this repository at 5fe2224 and at v0.1.0, a scratch git-archive copy of the cherry-pick of 53010eb onto v0.1.0, the Go module proxy (read only), the GitHub API for releases, rulesets and immutable releases (read only), mcp-server-magictools tag fleet/v0.2.0, mcp-server-duckduckgo go.mod; record pass 2 of 2026-12-19: two scratch clones of this repository (v0.1.0 with 53010eb and 9695072 cherry-picked without commit; plain v0.1.0), the 0020 pair and commits, 0016's PLAN at v0.1.0; record pass 4 of 2026-12-20: a scratch clone of Phase 5 pass 2's build clone (3252e76 cherry-picked onto 9ffb7bb and simulated onto b131699, without commit), pass 2's three gate logs and its R27 log, 3252e76, 0eacc8d, 5856e12 and 6927f9b, 0016's MADR and PLAN at main, mcp-server-duckduckgo at HEAD (read only), this macOS machine's npm; record pass 5 of 2026-12-20: the owner's ruling to switch to v0.2.0, Phase 5 pass 2's build clone and gate logs, record pass 4's scratch evidence, `main` (ancestry of the eight fix commits), the Go module proxy's version list and `origin`'s tags (read only); record pass 6 of 2026-12-20: the owner's ruling on the outbound half, the coordinator's link probe at 93a5d1f, a scratch git-archive copy of 93a5d1f with two throwaway in-package probe tests (nothing written to the tree), mcp-server-duckduckgo's server wiring (read only); record pass 7 of 2026-12-20: the owner's rulings on L10 and L13, pass 6's probe logs of 93a5d1f (read only), 0024's and 0025's check texts (V35, H31), 0027's pair"
informed: "consumers of go-mcp-lib: mcp-server-duckduckgo, and any gateway that health-checks a sub-server with ping; go-mcp-lib's 0024 release stream"
---

# Accept a legacy ping whose params are absent or null

## Context and Problem Statement

A gateway (`mcp-server-magictools`) health-checks each sub-server with a
`ping` every ten seconds. For the sub-server `mcp-server-duckduckgo`, built on
go-mcp-lib `v0.1.0`, every one of those pings fails in 2 to 6 ms with
`mcp: protocol error: canonical request rejected`. Three consecutive failures
make the gateway restart the healthy sub-server, which then fails the next
three pings. The sub-server answered tool calls normally throughout. The
gateway-side half of this (a restart loop that never backed off) is recorded in
that repository, in its record 0040.

The cause is in this library, and it is reproducible without the gateway.
Pinned at `2773211` (the same code is in `v0.1.0`, where the line numbers are
two higher):

* `checkIngress` (`mcp/dispatch.go:216-222`) calls `middlewareRequest` and
  turns any error into `canonical request rejected`, code `-32602`.
* `middlewareRequest` (`mcp/middleware_bridge.go:41-89`) has no case for
  `ping`; it reaches the `default` branch, which binds the request's params as
  the opaque `p.JSONValue` through `ownedMiddlewareRequest`.
* `ownedMiddlewareRequest` (`mcp/middleware_bridge.go:16-22`) encodes
  `source.GetParams()` and decodes it as the owned type. A `ping` that sends no
  `params`, or `"params": null`, has no value to bind, and the decode fails.
  This is the inferred mechanism; the observed behaviour below does not depend
  on it.

Observed on a server built from `2773211` and from the `v0.1.0` tag, over a
newline-framed stdio pipe, after a legacy `initialize` at `2025-06-18`:

| Request | `v0.1.0` and `2773211` |
| :--- | :--- |
| `{"method":"ping"}` (no `params`) | `-32602 canonical request rejected` |
| `"params":null` | `-32602 canonical request rejected` |
| `"params":{}` | `{}` (success) |
| `"params":{"_meta":{"progressToken":"t"}}` | `{}` (success) |
| `"params":"x"` and `"params":[1]` | the connection is terminated (EOF) |

The 1.6.1 and 1.8.0 SDK clients both send a `ping` with no `params` for
`Ping(ctx, nil)` (the 1.8.0 frame was captured on the wire; the 1.6.1 outcome
is the gateway's live failure), so the common case of a ping is the one the
library refuses. A `ping` is an ordinary legacy-era request; the 2026-07-28
revision removes it, so this concerns legacy-negotiated sessions only.

*Amendment 2026-12-10 (owner asked for S5 to be scoped in and for the
schema question):*

* The upstream schemas for revisions `2025-06-18` and `2025-03-26` both define
  `PingRequest` with `required: ["method"]` and `params` of `type: object`.
  So an absent `params` **must** be accepted, and `params`, when present, must
  be an object. `"params": null` is not an object: accepting it (S2) is a
  tolerance for lenient peers, not a protocol requirement.
* The library's schema input is the single upstream file
  `schema/inputs/2026-07-28/schema.json`, which has no `Ping` definition
  because that revision removes `ping`. The generated `protocol` package
  therefore has no ping type, which is why `ping` binds as `p.JSONValue`.
  Legacy-revision schemas are not vendored. I did not read the generator to
  confirm it is single-revision; the generated headers and the single input
  directory point that way.
* The termination in the last row of the table above is not specific to
  `ping`. `internal/transporthandle/era.go:207-213` (`check`) decodes every
  inbound frame into the `envelope` of `internal/transporthandle/policy.go:70-77`,
  whose `Params` is `map[string]json.RawMessage`. A string or an array does
  not decode into it, the frame is rejected as `invalid JSON-RPC object`, and
  the connection ends. Reproduced on `2773211` for `ping`, `tools/list` and an
  unknown method alike.

`recall`, built on the SDK alone, answers the same ping in 1 ms. The difference
is the library's extra ingress validation, which the SDK server does not have.

## Decision Drivers

* A conformant legacy client's ping must be answered. A health check that the
  library itself fails is a defect of the library, not of the client.
* Keep the validation that protects the other methods: this is a ping fix, not
  a loosening of the canonical-request gate.
* No new dependency, no change to the generated `protocol` package.
* Whatever changes is pinned by a test that fails on the old code.

## Considered Options

* Give `ping` its own case in `middlewareRequest`, tolerating absent or null
  params
* Tolerate absent or null params for the whole `default` branch
* Leave the library as it is and have each consumer send `"params": {}`
* Add a standard ping schema to the generated `protocol` package

## Decision Outcome

Chosen option: "Give `ping` its own case in `middlewareRequest`, tolerating
absent or null params", because it fixes exactly the observed defect, leaves the
validation of every other method untouched, and needs no change outside
`mcp/middleware_bridge.go`. The other options either widen the loosening to
methods nobody has reported (option 2), or push a library defect onto every
client, including ones the owner does not control (option 3).

The schema option is rejected for now. The only vendored input is the
`2026-07-28` schema, which has no ping, so a ping schema is either a hand-written
type in a package marked `DO NOT EDIT`, or a second vendored upstream revision
and generator support for it. Either is a larger change than the defect, and the
legacy schema it would encode is `params: {additionalProperties: {}, type:
object}` with an optional `_meta.progressToken`, which validates almost nothing
that the fix does not already accept. Revisit it if the library starts vendoring
legacy-revision schemas for other legacy-only methods; ping would then come
with them.

The state table below is the contract. Rows S1 and S2 are the fix; the others
pin what must not change.

| ID | Condition | Outcome | Test | Plant |
| :--- | :--- | :--- | :--- | :--- |
| S1 | legacy `ping`, `params` absent | decided: answered with `{}` | `TestLegacyPingWithoutParams` | remove the `ping` case |
| S2 | legacy `ping`, `"params": null` | decided: answered with `{}`. **Amended 2026-12-10:** this is a tolerance, not a protocol requirement (the upstream schemas make `params` an object when present); **owner ruling 2026-12-10: accept** | `TestLegacyPingWithNullParams` | remove the `ping` case |
| S3 | legacy `ping`, `"params": {}` | decided: unchanged, answered with `{}` | `TestLegacyPingWithEmptyParams` | none (characterization; passes before and after) |
| S4 | legacy `ping`, `"params": {"_meta": {"progressToken": …}}` | decided: unchanged, answered with `{}` | `TestLegacyPingWithMetaParams` | none (characterization) |
| ~~S5~~ | **Moved 2026-12-19 to [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md)** (owner ruling on R19, 2026-12-19, verbatim: "Move S5 to a new pair 0026 (Recommended)"); no longer a row of this record. As it stood: ~~legacy `ping`, params that are neither an object nor null (`"x"`, `[1]`)~~ **amended 2026-12-10:** any request, of any method, whose `params` is neither an object nor null (`"x"`, `[1]`) | *Moved to 0026, where it keeps the ID S5, 2026-12-19; the text below is kept for history.* **owner ruling 2026-12-10: option (b).** Today the connection is terminated, in `v0.1.0` and `2773211` (a library-wide strict wire policy, not a ping defect). Options: (a) keep terminating, and document it; (b) answer a frame that has an `id` with `-32602 Invalid params` and keep the connection, dropping a notification silently. (b) was recommended and chosen: JSON-RPC 2.0 defines the error response for exactly this, and one malformed request should not cost the session. (b) is feasible but is a transport-core design change, not a small edit: see the S5 design below. **Phase 4 step 1 result, 2026-12-10:** the reader can reach `Failure.Emit`; the pieces it lacks are listed below. No transport code is written until the owner approves that design | `TestMalformedParamsKeepTheConnection` (written only once the ruling is made) | none yet |
| S6 | a method other than `ping` with absent params *(amended 2026-12-20, L10 ruled (a), L18: other than `ping`, `notifications/initialized` and `notifications/roots/list_changed`)* | decided: unchanged (`logging/setLevel` stays `-32600 missing required "params"`; an unknown method stays `-32601`) | `TestAuxiliaryMethodsKeepRejectingAbsentParams` (wire) and `TestMiddlewareRequestAbsentParams` (function; **amended 2026-12-10:** the wire test alone cannot catch a widened tolerance, because the methods that reach the default branch are rejected by an earlier layer when their params are absent) | apply the tolerance to the whole `default` branch (caught by the function test only) |
| S7 | `ping` on a modern-negotiated session | out of scope: the 2026-07-28 revision removes `ping`; behaviour on that path is unchanged | none | none |
| S8 | `ping` before `initialize` completes | out of scope: ordering is enforced by the SDK layer, which this record does not touch | none | none |

### S5 design (proposed 2026-12-10, Phase 4 step 1; every row open until the owner approves it)

*Moved 2026-12-19 (owner ruling on R19, verbatim: "Move S5 to a new pair 0026
(Recommended)").* This design and its rows are now
[0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md),
which keeps the IDs S5 and S5a to S5g and carries the rows word for word. The
section is kept for history; its IDs are struck here and none of them is a row
of this record.

Where the behaviour lives. `transporthandle.IO` builds its reader with
`newFrameReader` (`internal/transporthandle/stream.go`); the same reader serves
the stdio, command and HTTP/SSE paths. `frame()` runs `limits.check` on each
inbound line, and `Read` turns any error into `r.failure.Fail(err)`, which ends
the connection. The writer guard's `emit` is bound to the failure with
`BindEmitter` (`internal/transporthandle/io.go:49`) and reaches the peer through
`Failure.Emit` (`internal/transporthandle/emission.go:51`), so a reply is
reachable from the reader. What is missing:

* `check` returns one generic `rejection("invalid JSON-RPC object")` for every
  envelope decode failure, so a non-object `params` cannot be told apart from a
  frame that is not JSON-RPC at all. A distinct, non-fatal rejection class is
  needed.
* The frame's `id` is needed for the reply, and the failed decode does not
  produce one. A second, lenient decode of `jsonrpc`, `id` and `method` only
  would supply it.
* `Failure.Emit` is documented and used for notifications, and the writer's
  `emit` validates the body with `limits.message` (the strict, era-less check).
  Whether that check admits an error response on a legacy session is unverified.
* `frame()` is shared with the client direction and with HTTP/SSE. The change
  must be scoped to inbound requests on a server connection.

| ID | Condition | Proposed outcome | Test |
| :--- | :--- | :--- | :--- |
| ~~S5a~~ | inbound request with an `id` and `params` that is a string, number or boolean | reply `-32600 Invalid Request` (JSON-RPC 2.0 section 4.2: `params` must be structured); keep the connection; do not deliver the frame to the SDK | `TestMalformedParamsKeepTheConnection` |
| ~~S5b~~ | inbound request with an `id` and `params` that is an array | reply `-32602 Invalid params` (structured, but MCP params are objects); keep the connection | `TestMalformedParamsKeepTheConnection` |
| ~~S5c~~ | inbound frame with no `id` (a notification) and malformed `params` | drop it; keep the connection; reply nothing | `TestMalformedNotificationParamsAreDropped` |
| ~~S5d~~ | a frame whose `id` cannot be recovered (not JSON, truncated) | unchanged: the connection ends | existing behaviour, pinned by a characterization test |
| ~~S5e~~ | every other rejection class (mixed request and response, era and revision violations, limits) | unchanged: the connection ends | existing contract tests stay green |
| ~~S5f~~ | client-direction reader and HTTP/SSE reader | unchanged | existing contract tests stay green |
| ~~S5g~~ | the reply passes the writer's `limits.message` check on a legacy session | open: verify before code; if it does not, the reply is emitted through a path that does not need it | decided by the feasibility probe in the plan |

### Amendment, 2026-12-19: patch release `v0.1.1` (record pass; proposed)

Owner ruling, 2026-12-19, verbatim: "Cut go-mcp-lib v0.1.1 now (Recommended)".
The option as put to the owner read: "Release branch from v0.1.0 plus 53010eb,
tagged v0.1.1 on your word. Amends go-mcp-lib's open 0019 pair and ddg 0019
(replaces D2; ddg Phase 2 takes v0.1.1, and v0.2.0 comes later in its own pass).
Cost: about a day of records plus one build. ddg then waits only on
go-selfupdate-lib 0048."

Why. `mcp-server-duckduckgo` is still restarted every 30 seconds by the
gateway's ping check (its record
`docs/decisions/0019-MADR-move-fleet-to-magictools-and-adopt-go-mcp-lib-v0-2-0.md`).
The fix here (`53010eb`, rows S1 to S4 and S6) is published today only by
[0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
row V28, and `v0.2.0` is days of builds away. This amendment adds a Phase 5 to
the plan, rows R1 to R23 below, and four open questions. It changes no row
S1 to S8 and nothing in 0024's state table.

*Record pass 2, 2026-12-19.* The owner ruled the four questions, each quoted
at its row and under its question below: R6 "Tag only (Recommended)", R8
"Backport the 1.27.5 pin move (Recommended)", R19 "Move S5 to a new pair 0026
(Recommended)". R10 is the coordinator's default, stated to the owner with no
objection; it is not an owner ruling. R6's ruling replaces the "Release branch"
of the first ruling's option text: no branch is pushed, and the tag is the only
ref the release adds to `origin`. R8's ruling reopens R1 and R7, which are
re-decided below. A scratch-clone check of 0020's pin move (facts below) found
that it does not cherry-pick cleanly onto `v0.1.0`, so how it is isolated is
the new open row R24. The missing-case review of this pass added R25 to R29;
R29 (a fresh clone lacks `v0.1.0`'s git-ignored generator output) is open.
S5 left this record for
[0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md).
~~Open after this pass: R24 and R29.~~

*Record pass 3, 2026-12-19.* The owner ruled R24, verbatim: "One adapted
backport commit (Recommended)", and R29, verbatim: "Backport 494cf94's fix
(Recommended)". Each is quoted at its row and under its question. R24 now
lists the adapted commit's exact 21 paths with a byte-for-byte check and a
no-CI-file check, each with a plant; R29 names the fresh-clone generator check
and its plant; R1 fixes the commit order (`53010eb`, the adapted `9695072`,
`494cf94`'s fix, the `[0.1.1]` `CHANGELOG.md` entry). No row of this record is
open: ~~all 29 rows R1 to R29 are decided~~ *(corrected 2026-12-19, text-only
fix pass, owner ruling "Text-only fix, I re-check (Recommended)": R18 is out of
scope, so 28 rows are decided and one is out of scope; no row's decision
changes)*. Owner rulings are quoted at R6, R8,
R19, R24 and R29 (R1 and R7 follow from R8's); R10 is the coordinator's default
and R25 to R28 are the writer's, for the owner's confirmation at acceptance.
Acceptance is the owner's call.

*Record pass 4, 2026-12-20.* Phase 5 pass 2's gates failed on all three hosts
for reasons the backport did not cause (the PLAN's deviation 6). The owner
ruled, verbatim: "Backport all of 3252e76". The amendment below adds a fifth
commit (rows R30 to R33, decided), re-decides R1's order and R10's text, and
amends R2's check. Three failures that `3252e76` does not fix, and this
macOS machine's npm, are the open rows R34 to R36. **The record returns to
`proposed` until they are ruled.**

*Record pass 5, 2026-12-20: `v0.1.1` is withdrawn.* The owner ruled,
verbatim: "Switch to v0.2.0 (Recommended)". The patch release stops: Phase 5
ends at pass 2, no `v0.1.1` tag exists or will be made, and the ping fix
(`53010eb`, rows S1 to S4 and S6) reaches consumers in `v0.2.0`, as
[0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
row V28 decided before this amendment existed. R34 and R35 are closed without
a ruling of their own (the withdrawal makes them moot); R36 is closed by the
owner's separate ruling to move the npm pin on `main`, recorded in
[0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md).
Rows R1 to R33 are superseded. The section "Withdrawal of `v0.1.1`" below
gives the reason and the evidence. **No row of this record is open; it is
`accepted` again.**

*Record pass 6, 2026-12-20: the outbound half.* With a link installed, the
fix of S1 and S2 does not hold: a legacy `ping` with absent or null params
reaches the first link and is then refused when that link forwards it. The
owner ruled, verbatim: "Fix in v0.2.0 via a 0019 phase (Recommended)". The
section "Amendment, 2026-12-20: the outbound half" below adds rows L1 to L17
(L17 from this pass's missing-case review) and the PLAN's Phase 6. Two rows are open, L10 (two legacy notifications the
inbound fix never covered) and L13 (how 0024's scope check treats this
phase's commit). **The record returns to `proposed` until they are ruled.**
Rows S1 to S4 and S6 stand: the inbound tolerance is correct and stays; it is
incomplete without L1.

*Record pass 7, 2026-12-20: L10 and L13 ruled.* The owner ruled L10, verbatim:
"Cover both in Phase 6 (Recommended)". The option as put read: "Both
notifications get the same absent/null handling as ping. Phase 6's test matrix
grows from 16 to 48 cells. v0.2.0 then logs no false rejections." The owner
ruled L13, verbatim: "Skip it by SHA, like the pin commit (Recommended)".
L10 is decided (option (a)), and rows L18 to L20 carry what it adds: the
inbound cases, the 32 notification cells, and the plants. L13 is decided
(option (a)): 0024 V35 and 0025 H31 carry the amended check, dated. **No row of
this record is open: L1 to L5 and L8 to L20 are decided, L6 and L7 are out of
scope. The record stays `proposed` and awaits the owner's
acceptance.**

#### Facts grounded on 2026-12-19

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| What lies between the tag and the fix | `53010eb` is the 12th commit after `v0.1.0`; it touches `mcp/middleware_bridge.go`, `mcp/ping_params_test.go`, `docs/README.md` and this pair | `git log --oneline v0.1.0..53010eb` (12 lines); `git show --stat 53010eb` |
| The cherry-pick | conflicts in `docs/README.md` only (v0.1.0 lacks the 0018 row above the two 0019 rows) | `git merge-tree --write-tree --merge-base 53010eb^ v0.1.0 53010eb`: exit 1, tree `411b05c`, one `CONFLICT (content)` line |
| Exported API | unchanged: the diff adds the unexported `ownedOptionalMiddlewareRequest`, `ownedMiddlewareRequestWith` and `paramsAbsent` and a `case "ping"` | `git diff v0.1.0 411b05c -- mcp/middleware_bridge.go` |
| Red and green on a scratch copy | `v0.1.0` plus only `mcp/ping_params_test.go`: `TestLegacyPingWithoutParams` and `TestLegacyPingWithNullParams` fail with `ping rejected: code -32602: mcp: protocol error: canonical request rejected`, `TestMiddlewareRequestAbsentParams` fails with `ping with absent params: mcp: protocol error: middleware parameters`, the other three pass (exit 1). The cherry-pick: all six pass (exit 0) | `go test -count=1 -run 'TestLegacyPing\|TestAuxiliaryMethodsKeepRejectingAbsentParams\|TestMiddlewareRequestAbsentParams' -v ./mcp/` with `GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly`, go1.27.5, on `git archive` copies |
| Records on the cherry-picked tree | with the conflict resolved as R1 says, `v0.1.0`'s `scripts/check_records.py --check-all` exits 0 (a planted broken link makes it exit 1, `broken relative link: docs/README.md:46`); `markdownlint-cli2@0.23.2`: `0 issues in 0 files`, 49 files | scratch copy |
| Tags and releases | `v0.1.0` and `fleet/v0.1.0`, both lightweight on `e63626a`; no GitHub Release exists | `git for-each-ref` (object type `commit`); `gh release list` (empty) |
| Workflows a push would run | none: `v0.1.0` has no `.github/` directory. `verify.yml` arrived later (`494cf94`) and runs on `pull_request` and pushes to `main` only. A push of the release branch or of the `v0.1.1` tag therefore starts no workflow and creates no GitHub Release | `git ls-tree -r --name-only v0.1.0 .github` (empty); `verify.yml` `on:` block at HEAD |
| Rulesets and immutable releases | no ruleset; immutable releases off. What fixes the tag's content once published is the Go checksum database | `gh api repos/maccavelli/go-mcp-lib/rulesets` (`[]`); `.../immutable-releases` (`{"enabled":false,...}`) |
| Pins at `v0.1.0` | `go.mod`: `go 1.27.0`, `toolchain go1.27.4`. `tools/versions.json`: `go.toolchain` `go1.27.4`, golangci-lint `2.15.0` `built-with-go` `1.27.4`. `scripts/gate_common.py` forces `GOTOOLCHAIN=local`; `linter()` and `revive()` refuse tools not built with go1.27.4; `scripts/prepare.py` (`make setup`) asserts `go version` is go1.27.4 | `git show v0.1.0:go.mod`, `:tools/versions.json`, `:scripts/gate_common.py`, `:scripts/prepare.py` |
| This macOS machine | `go version go1.27.5`; `golangci-lint` 2.15.0 `built with go1.27.5`; go1.27.4 is in the module cache and runs with `GOTOOLCHAIN=local` | `go version`; `golangci-lint --version`; `$GOMODCACHE/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go version` |
| Vulnerabilities on the cherry-picked tree | at go1.27.5: exit 0, no called vulnerability; 3 in required modules not called: GO-2026-6629 and GO-2026-5970 (`golang.org/x/text@v0.14.0`), GO-2026-5024 (`golang.org/x/sys@v0.41.0`), the same versions as `main` (0020's follow-ups). At go1.27.4: exit 3, GO-2026-7052, -7051, -7049 and -7038 called, each fixed in go1.27.5 | `govulncheck ./...` and `-show verbose`, scratch copy |
| Consumers | magictools `fleet/go.mod` at `fleet/v0.2.0` requires `github.com/maccavelli/go-mcp-lib v0.1.0` and says `go 1.27.5` (the proxy's `.mod` is the same, HTTP 200). duckduckgo requires `golang.org/x/sys v0.50.0` and `golang.org/x/text v0.44.0` (`go.mod:21,63`). A consumer inherits a library's `go` line, never its `toolchain` line (0020, "Facts verified") | `git show fleet/v0.2.0:fleet/go.mod` in magictools; the proxy; duckduckgo `go.mod` |
| The proxy today | `@v/list` is `v0.1.0`; `@v/v0.1.1.info` answers 404 `unknown revision v0.1.1`. This record pass made that request, so the proxy may answer from a cached not-found for a while after the tag exists | `curl` of both URLs, 2026-12-19 |
| The live clone | in use by the 0024 and 0025 build stream: `main` at `5fe2224`, one commit ahead of `origin/main` | `git status -b` |
| Release-branch convention | none: no branch but `main`; no record names one; 0024's option C was rejected partly because it "needs a backport process this repository does not have". The branch-gate skill recommends `feature/<slug>` and another prefix only when the owner names it, and never `git worktree` | `git branch -a`; 0024 Pros and Cons, option C; `sysadmin-git-branch-gates` |

#### Facts grounded on 2026-12-19, record pass 2 (0020's pin move)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| 0020's commits | `9695072` ("build(go): raise Go floor and toolchain pin to 1.27.5", 33 files) is the pin move. `69a9b9c` (0020 Phase 4: the A13 budget-exhaustion test, `cmd/mcpgen/cli_publication_test.go` and `tools/test-inventory.json`) is a test-harness change made during 0020's runs, not part of the pin; both of its files changed after `v0.1.0`, so it would not apply cleanly either. `b42289e`, `8df5892`, `16a5623`, `d22ae9b` and `b647f88` touch records only | `git log -- docs/decisions/0020-PLAN-move-go-toolchain-pin-to-1-27-5.md`; `git show --stat` of each; `git diff --stat v0.1.0 69a9b9c^ -- <its two files>` |
| What `9695072` changes | the three `go.mod` files: `go 1.27.5`, the `toolchain` line dropped; in the root, `golang.org/x/sys v0.41.0` and `github.com/yosida95/uritemplate/v3 v3.0.2` move from indirect to direct (tidy; no version is raised, `x/text` stays `v0.14.0`). `tools/versions.json`: floor and toolchain `1.27.5`, golangci-lint `2.15.0` now `built-with-go` `1.27.5` (no linter version changes). The generator identity chain (0020 S24): `schema/generation-profile.json`, `schema/sdk-map.json`, `protocol/api.json`, `protocol/generated-manifest.json`, `cmd/mcpgen/internal/profile/pins.go`, `tools/r2-candidate-migration.json`, and a new archive `tools/r2-candidate-migration-pre-0020.json`. A new `scripts/refresh_generation_pins.py` and its test. Fixture strings in `scripts/test_gate.py` and `scripts/test_make_tasks.py`; `scripts/test_r5_review.py` reads R5 from `be8bbcf` (0020 S25; `be8bbcf` is an ancestor of `v0.1.0`). `scripts/probe_output_retention.py`. CI files. A Changed item under `CHANGELOG.md` `[Unreleased]`. The 0020 pair, a note in 0002's MADR, two `docs/README.md` rows | `git show --stat 9695072`; `git show 9695072 -- <files>`; `git merge-base --is-ancestor be8bbcf v0.1.0` (exit 0) |
| The pin's inputs at `v0.1.0` | `go.mod`, `go.sum`, `tools/versions.json`, `schema/`, `cmd/mcpgen/go.mod`, `cmd/mcpgen/internal/profile/`, `fleet/go.mod` and `tools/r2-candidate-migration.json` are byte-identical at `v0.1.0` and at `53010eb`, so `9695072`'s hunks on them give `v0.1.1` the same bytes as `main` had after 0020. `protocol/coverage.json` differs, but at `v0.1.0` it is git-ignored (`.gitignore:17`, `coverage.*`) and tracked only from `494cf94` | `git diff --stat v0.1.0 53010eb -- <those paths>` (only `protocol/coverage.json` among them) |
| Cherry-pick of `9695072` onto `v0.1.0` plus `53010eb` | not clean: exit 1, 12 conflicts. Ten are modify/delete on files `v0.1.0` lacks (they arrived with `494cf94` and later): `.github/workflows/verify.yml`, `scripts/ci_summary.py`, `scripts/cicd_cell.py`, `scripts/cicd_profile.py`, `scripts/test_ci_summary.py`, `scripts/test_cicd_contract.py`, `scripts/test_cicd_receipt.py`, `scripts/test_verify_workflow.py`, `scripts/verify_workflow.py`, `tools/cicd-profile.json`. Two are content conflicts: `CHANGELOG.md` (`v0.1.0` has no `[Unreleased]` section, and the hunk's context carries the post-`v0.1.0` Fixed items) and `scripts/make_tasks.py` (`v0.1.0` has no `SELFTESTS` constant; its selftest list is a literal tuple at `scripts/make_tasks.py:102-103`). One merges without a conflict and is broken: `scripts/probe_output_retention.py` now imports `compiler_versions` from `cicd_profile`, which `v0.1.0` lacks (`import probe_output_retention` exits 1, `ModuleNotFoundError: No module named 'cicd_profile'`); no Make target at `v0.1.0` runs it (only `scripts/qualify_output_retention.py` does). With the ten dropped and `v0.1.0`'s side of the two content conflicts, `v0.1.0`'s `scripts/check_records.py --check-all` exits 0 on the tree with the 0020 pair and rows, and `import refresh_generation_pins` exits 0 | scratch clone of this repository, detached at `v0.1.0`; `git cherry-pick --no-commit 53010eb` (README resolved, tree `2910408`), then `git cherry-pick --no-commit 9695072` |
| What `v0.1.0`'s gates run | `make pre-add-check` is fmt, vet, test and lint only (`scripts/make_tasks.py:17-18` at `v0.1.0`). The generator identity check (`make generate-check`: `go run . check` in `cmd/mcpgen`) and the selftests (`make gate-selftest`: six named scripts, not `test_r5_review.py` or the refresher's test) are separate targets. In a fresh scratch clone, `go run . check --repo ../.. --format json` exits 1 with `prior output missing or changed: coverage.json` at plain `v0.1.0` and on the pin-move tree alike, so the failure predates the pin move; whether `make setup` produces the file first is not checked | `git show v0.1.0:scripts/make_tasks.py`; two scratch clones, go1.27.5, `GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local` |

#### Facts grounded on 2026-12-20, record pass 4 (`3252e76` and the pass 2 gate failures)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| `3252e76` | "fix(mcp): keep completed operation results after transport failure", 2026-11-30, child of `494cf94` (the CI contract); 23 files, +634 −64. Not an ancestor of `v0.1.0`; `v0.1.0..3252e76` is `7a23e03`, `494cf94`, `3252e76` | `git show --stat 3252e76`; `git log v0.1.0..3252e76` |
| Client behaviour change | Each `ClientSession` operation's deferred classifier changes from `transportFailure` to the new unexported `operationFailure`: `Probe`, `ListTools`, `ListResources`, `ReadResource`, `Subscribe`, `Unsubscribe`, `CallTool` (`mcp/client.go`), `ListPrompts`, `ListResourceTemplates`, `GetPrompt`, `GetPromptWithParams`, `CallToolWithParams`, `ReadResourceWithParams`, `Complete`, `Discover` and `NotifyProgress` (`mcp/operations.go`). Before: once the session's failure state held any cause, every one of them replaced its outcome with `typed(<kind>, "connection terminated", cause)` and a nil result, even when the peer's response had arrived (a `transport.Command` child that answers and then exits). After: a nil error stays nil and the result is returned; a non-nil error is reclassified by the retained cause exactly as before (kind `ErrTransport`, `ErrProtocol`, `ErrResourceLimit` or `ErrCancelled`; message "connection terminated"). Unchanged: `Close`, `Capabilities` (its doc comment gains two lines), `Wait` and `Err` still report the session's failure | `git show 3252e76 -- mcp/`; `mcp/transport_lifecycle.go` at `9ffb7bb` (`transportFailure` returns the typed error whenever `failure.Err()` is non-nil) |
| Server behaviour change | The same change in `ServerSession.NotifyProgress`, `NotifyProgressWithParams` and `Elicit` (`mcp/session.go`); `ServerSession.Wait` and `Err` unchanged | `git show 3252e76 -- mcp/session.go mcp/transport_lifecycle.go` |
| Exported API | No declaration is added, removed or changed. `go doc -all ./mcp` differs only by the two `Capabilities` comment lines (R2) | scratch copy of `9ffb7bb` plus `3252e76`'s four `mcp/` sources: `diff` printed `261a262,263` |
| What consumers see | Only after a transport failure: a call answered before it now returns its result instead of "connection terminated"; `Err`, `Wait` and `Close` report the failure as before. duckduckgo's production code calls none of the changed methods; its contract tests call `ClientSession.CallTool` over in-process pairs (`internal/handler/contract_test.go:230`, `internal/handler/search/schema_contract_test.go:143` and others), where no transport failure is injected | `git grep` in mcp-server-duckduckgo at `HEAD` |
| `3252e76`'s other parts | the contracttest `exit-later` child exits right after writing its answer, not on a 50 ms timer (`internal/contracttest/command_test.go`); `.golangci.yml` `run.allow-serial-runners: true`, with `TestRepairA11LintRunnersSerialize` and its unix and windows lock helpers; `TestFailedWriteCleanupSparesAReplacedFile` split into after-close and while-open cases per platform; the windows descriptor-leak check counts file-object handles only; per-module `go test` bounds in `scripts/gate_common.py` (runtime 600 s, generator 1800 s, fleet 300 s; race bounds; 60 s grace); `setup.markdown` replaced by a fetch step and an offline run in `scripts/make_tasks.py`; their Python tests; two required tests in `tools/test-inventory.json`; a 0016 PLAN entry; a `CHANGELOG.md` `[Unreleased]` item; and the CI profile, ledger check and contract test (`scripts/cicd_profile.py`, `scripts/test_cicd_contract.py`, `tools/cicd-profile.json`) | `git show 3252e76` read in full |
| Cherry-pick onto `9ffb7bb` | not clean: `git merge-tree` exit 1 and `git cherry-pick --no-commit` exit 1, seven conflicts: content in `CHANGELOG.md`, `docs/decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md`, `scripts/gate_common.py`, `scripts/test_make_tasks.py`; modify/delete on `scripts/cicd_profile.py`, `scripts/test_cicd_contract.py`, `tools/cicd-profile.json` (absent on this line, R24). `scripts/make_tasks.py` and `scripts/test_gate.py` merge cleanly | scratch clone, `git merge-tree --write-tree --merge-base 3252e76^ 9ffb7bb 3252e76`; `git cherry-pick --no-commit 3252e76` |
| Onto `b131699` (commit (3), where R1 now puts it) | the same six without `CHANGELOG.md`, which merges by adding an `[Unreleased]` section (R10 keeps it off this line) | `git merge-tree --write-tree --merge-base 3252e76^ b131699 3252e76`: exit 1 |
| The conflicts' cause | `494cf94`, `3252e76`'s parent, is not on this line. `gate_common.py`: `494cf94` added `race_module`, `_outcome`, `repository_of` and the `outcomes` parameter of `test_module`, which `3252e76`'s hunks edit; `v0.1.0` has no race leaf (`scripts/make_tasks.py` `LEAF_GOALS`). `test_make_tasks.py`: the hunk's context is `494cf94`'s `TestDedicatedRunnerDispatch`. 0016 PLAN: the entry follows `494cf94`'s entries | the conflict hunks, `git diff` in the scratch clone |
| Paths taken whole | 14 paths have the same blob at `3252e76^` and at `b131699`, so the pick gives them `3252e76`'s bytes: `.golangci.yml`, `cmd/mcpgen/internal/publish/journal_test.go`, `cmd/mcpgen/lint_runner_test.go`, `cmd/mcpgen/lint_runner_unix_test.go`, `cmd/mcpgen/lint_runner_windows_test.go`, `internal/contracttest/command_test.go`, `internal/transporthandle/command_test.go`, `internal/transporthandle/command_windows_test.go`, `mcp/client.go`, `mcp/completed_outcome_test.go`, `mcp/operations.go`, `mcp/session.go`, `mcp/transport_lifecycle.go`, `tools/test-inventory.json` | a one-off Python script comparing `git rev-parse <rev>:<path>` per path |
| Red and green | `9ffb7bb` plus only `mcp/completed_outcome_test.go`: `TestCompletedOperationKeepsItsOutcome` fails, `FAIL answered call lost its result to a later transport failure: <nil> mcp: transport error: connection terminated` (exit 1). With `3252e76`'s four `mcp/` sources added: it passes, and so do the six ping tests and `TestTransportFailureIsObservable` (exit 0) | `go test -count=1 -run … -v ./mcp/`, go1.27.5, `GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`, scratch copy |
| Pass 2 failures `3252e76` fixes | `setup.markdown` on all three hosts (the `--help` probe exits 2 by design; the hunk's base line is `v0.1.0`'s). Linux `unit.runtime`'s nested `TestCommandExitMidCall/idle` inside `TestRepairA11ActualProduct` ("FAIL exit-later: mcp: transport error: connection terminated"): 0016's PLAN entry in `3252e76` names two causes, the classifier (product) and the child's timer (test), both fixed there. Linux `unit.generator` "go test exit 124": `v0.1.0`'s `gate_common.run` default `timeout=600` killed the module run ("command timed out") while `TestRepairA13Recovery/cleanup-restore` was starting; `3252e76`'s generator bound is 1800 s. The Windows `TestFailedWriteCleanupSparesAReplacedFile` "Access is denied" (windows refuses a rename over an open handle) | `logs/gate-*.log` of pass 2; `gate_common.py` at `9ffb7bb` (`run(..., timeout: int = 600)`; `code = 124 if failure == "command timed out"`); 0016 PLAN at `3252e76`, "Phase 7 pass 2" table |
| Linux `TestEraClientLegacyHTTP` | `era_test.go:237`: `session.Close()` returns "mcp: cancelled: connection terminated". `Close` keeps `transportFailure` in `3252e76`, so `3252e76` does not fix it: GitHub run 3 at `7eb634a`, which contains `3252e76`, failed this test on Linux (0016 MADR, Legacy GET Stream Amendment). The cause is 0016's FA38: a legacy POST's SSE stream that ends after its response fails the whole session. Not `0eacc8d`: its `stream.go` change exempts only reopened GET streams (`r.reopened`), and the FA37 stream reproduced the symptom with FA37 in place. Fixed by `5856e12` ("An HTTP response stream that ends cleanly after the response arrives no longer fails the session"; `stream.go` `request` and `complete` branch; `TestClientLegacyPostStreamEndsAfterResponse` first appears there). `5856e12` builds on `0eacc8d`'s `frameReader` fields, and `6927f9b` fixes two tests `5856e12` committed red | 0016 MADR at `main`, lines 417–427; `git show 0eacc8d 5856e12 -- internal/transporthandle/stream.go`; `git grep -c TestClientLegacyPostStreamEndsAfterResponse 0eacc8d 5856e12`; 0016 PLAN at `main`, pass 4 |
| That chain onto `b131699` | `git merge-tree --merge-base 3252e76 b131699 6927f9b` (the range `7eb634a`, `0eacc8d`, `5856e12`, `6927f9b`; 45 files, +3689 −94): exit 1, conflicts only in `.github/workflows/verify.yml`, `CHANGELOG.md`, the 0016 PLAN, `scripts/make_tasks.py`, `scripts/test_cicd_contract.py`, `scripts/test_verify_workflow.py`, `scripts/verify_workflow.py` and `tools/test-inventory.json`; every Go file merges | scratch clone |
| Windows `test_make_tasks.py` | five errors `RuntimeError: Could not determine home directory.` from `Path.home()` at `scripts/make_tasks.py:133`, and one failure (`run.assert_called_once`, called 0 times) that the first subtest's error leaves behind. The tests clear the environment themselves (`patch.dict(os.environ, {}, clear=True)`, `scripts/test_make_tasks.py:62`, `:80`, `:139` at `9ffb7bb`). On windows `pathlib` finds home only through `USERPROFILE` or `HOMEDRIVE` and `HOMEPATH`; on unix it falls back to the password database, so this macOS machine and the Linux machine pass. No `run-on-host` setting reaches the test. Not fixed later: `main` has the same calls (`scripts/make_tasks.py:190`, `scripts/test_make_tasks.py:60`, `:79`, `:244`), and `git log -S Path.home v0.1.0..main -- scripts/` names only `494cf94` and `23c8bca` | `logs/gate-windows.log` lines 356–439 (Python 3.14, `pathlib/__init__.py` line 1261); `git grep` at `main` |
| npm on this macOS machine | `npm --version` is 12.2.3. `/opt/homebrew/bin/npm` links to `../lib/node_modules/npm/bin/npm-cli.js`; the link's time is 2026-12-20 07:32, so the global npm was replaced in place that morning (step 0 read 11.20.0 on 2026-12-19). `scripts/prepare.py:209-217` at `9ffb7bb` runs `npm --version` by name and requires exactly `tools/versions.json:56` (`11.20.0`); `setup.conformance` then fails for want of that identity, and the conformance build calls `npm ci` and `npm run build` by name (`prepare.py:110`, `:112`), with no `npx` indirection. `main` has the same pin and check (`prepare.py:252`, `versions.json:56`), so no later pin handling exists to backport, and `main`'s own gates fail the same way on this machine | `npm --version`; `ls -la /opt/homebrew/bin/npm`; `git grep` at `9ffb7bb` and `main` |

#### Withdrawal of `v0.1.1`, 2026-12-20 (record pass 5)

Owner ruling, 2026-12-20, verbatim: "Switch to v0.2.0 (Recommended)". The
option as put read: "Stop v0.1.1 and record why. Drive go-mcp-lib 0024 P4 and
0025 P0–P3 now, then the joint gates and tag. ddg 0019 is re-amended so Phase 2
takes v0.2.x (one small record pass). ddg stays broken until v0.2.0, about a
day, unless you turn off ddg-search meanwhile." The question it answered put
the patch line's growth beside `v0.2.0`'s remaining path (Phase 4 docs, 0025
P0 to P3, local gates, one three-host preflight, the tag), which also unblocks
magictools' HFSC Gate R.

Why. Each build pass of Phase 5 found that `v0.1.0`'s own gates fail for
reasons the backport did not cause, and each fix for them is a further commit
of `main` carried back by hand:

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| `v0.1.0`'s gates on the three hosts | pass 2 at tip `9ffb7bb`: exit 2 on this macOS machine (`setup.npm`, `setup.conformance`, `setup.markdown`), on the Linux machine (`setup.markdown`, `TestEraClientLegacyHTTP`, the nested `TestCommandExitMidCall/idle`, generator `go test` exit 124) and on the Windows laptop (`setup.markdown`, `TestFailedWriteCleanupSparesAReplacedFile`, six `test_make_tasks.py` errors and failures). The same `setup.*` failures at plain `v0.1.0` on this macOS machine (R27). None of the failing files is in the backport's diff | the PLAN's pass 2 entry and deviation 6; pass 2's three gate logs and its R27 log |
| What a passing patch line would need | the five commits of R1 (43 paths), then the FA37 and FA38 chain for R34 (`7eb634a`, `0eacc8d`, `5856e12`, `6927f9b`: four commits, 45 files, +3689 −94, 41 paths without its CI files), then a fix for R35 written on `main` first and carried back: about ten commits, and 78 distinct paths before that last fix (the estimate put to the owner was about 8 commits and ~100 files). Legacy HTTP clients would meet real behaviour changes (R34 (a)), and the build would need a third pass, itself a deviation | record pass 4's facts; a read-only count of `git diff --name-only` over pass 2's tip, R30's 18 paths and `3252e76..6927f9b` |
| `v0.2.0` holds those fixes | `53010eb`, `9695072`, `494cf94`, `3252e76`, `7eb634a`, `0eacc8d`, `5856e12` and `6927f9b` are each an ancestor of `main` (`git merge-base --is-ancestor`, exit 0 for all eight), and `v0.2.0` tags `main` (0024 V28). The one failure no commit fixes yet is R35's Windows test defect, which is on `main` too (record pass 4's facts) | `git merge-base --is-ancestor <sha> main`, 2026-12-20 |
| What was published | nothing: `origin` holds only `v0.1.0` and `fleet/v0.1.0`, and the proxy's `@v/list` is `v0.1.0` only. Neither build clone was tagged (pass 1 and pass 2 each stopped before step 8); the only `v0.1.1` tags ever made were in pass 1's throwaway clone for the tag-message probe (deviation 2). The scratch clones are disposable; the live clone and `main` were never changed by Phase 5 (R5) | `git ls-remote --tags origin`; `https://proxy.golang.org/github.com/maccavelli/go-mcp-lib/@v/list`, both 2026-12-20 |

What follows from it:

* Phase 5 stops at pass 2. No further pass, no tag and no push. R16's later
  patch tags and R17's ordering never arise.
* The ping fix ships in `v0.2.0` under 0024 V28, as that row was written. The
  three statements R18 put aside (V28 and the O4 discussion, V31's Fixed item,
  0016 FR40's annotation) are true again as written, so 0024 needs no
  reconciliation; it gets a dated pointer note only.
* mcp-server-duckduckgo's 0019 is re-amended in that repository so its Phase 2
  takes `v0.2.x`; the gateway keeps restarting it until then, about a day.
* R36's npm difference is not a `v0.1.1` matter any more: the owner ruled,
  verbatim, "Move the pin to npm 12.2.3", recorded in
  [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md).
* R35's Windows test defect remains on `main` and meets `v0.2.0`'s own gates on
  the Windows laptop. No record owns its fix yet; it is reported to the
  coordinator, not decided here. *(Note, 2026-12-20, record pass 6: the owner
  ruled, verbatim, "Into 0024 Phase 4/5"; the fix is
  [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  row V64, built in that PLAN's Phase 4.)*

#### State table for the patch release

*Superseded 2026-12-20 (record pass 5, owner ruling "Switch to v0.2.0
(Recommended)").* `v0.1.1` is withdrawn, so every row R1 to R33 is superseded
and is marked so at its ID; R34 to R36 are closed as their cells say. The rows
are kept as history. None is open.

Each row is decided (outcome and the check that pins it), out of scope
(reason), or open. Plants are applied on a scratch copy, never in a tree.

| ID | Condition | Outcome | Check | Plant |
| :--- | :--- | :--- | :--- | :--- |
| R1 *(superseded 2026-12-20)* | what `v0.1.1` contains | decided (owner ruling 2026-12-19): ~~`v0.1.0` (`e63626a`) plus `53010eb`, cherry-picked; no other commit of `main`.~~ The `docs/README.md` conflict keeps the `v0.1.0` side and adds only the two 0019 rows (the 0018 report is not on the branch). ~~R10 may add `CHANGELOG.md`; nothing else~~ *Re-decided 2026-12-19, record pass 2 (R8's ruling, verbatim: "Backport the 1.27.5 pin move (Recommended)"; R10's default):* `v0.1.0` (`e63626a`) plus, in this order: `53010eb`, cherry-picked; 0020's pin move from `9695072`, ~~in the form R24 decides (open)~~ in the form R24 decided; the `[0.1.1]` `CHANGELOG.md` entry (R10). No other commit of `main`, and `69a9b9c` is not taken. *Pass 3, 2026-12-19 (R24 and R29 ruled):* ~~the commit order is fixed at four commits: (1) `53010eb`; (2) the one adapted backport of `9695072` (R24's 21 paths); (3) `494cf94`'s fix, `.gitignore` and `protocol/coverage.json` only (R29); (4) the `[0.1.1]` `CHANGELOG.md` entry (R10), last because its date is the committer date of the tagged commit.~~ The order is required by evidence only at ~~step (4)~~ *the `CHANGELOG.md` step*; steps (2) and (3) touch disjoint paths and the manifest's `coverage.json` hash is the same at `v0.1.0` and at `9695072`, so either order passes the same checks, and this one keeps the pin move next to its source. *Re-decided 2026-12-20, record pass 4 (owner ruling, verbatim: "Backport all of 3252e76"; the four-commit order above is struck):* the commit order is five commits: (1) `53010eb`; (2) the one adapted backport of `9695072` (R24's 21 paths); (3) `494cf94`'s fix, `.gitignore` and `protocol/coverage.json` only (R29); (4) the adapted backport of `3252e76` (R30's 18 paths); (5) the `[0.1.1]` `CHANGELOG.md` entry (R10), last because its date is the committer date of the tagged commit. Step (4) follows (3) because `3252e76` is the newest source, and it precedes (5) because the entry describes it. The tip's name list is 43 paths: pass 2's 28 and R30's 18, three of them shared (`scripts/make_tasks.py`, `scripts/test_gate.py`, `scripts/test_make_tasks.py`) | `git diff --name-only v0.1.0 <tip>` names exactly the five files of `53010eb`, R24's list for the pin move, R29's two paths (`.gitignore`, `protocol/coverage.json`), *R30's 18 paths (added 2026-12-20)* and `CHANGELOG.md`; ~~`git diff v0.1.0 <tip> -- mcp/` equals `git diff 53010eb^ 53010eb -- mcp/`~~ *amended 2026-12-20 (R30 adds five `mcp/` paths): `git diff v0.1.0 <tip> -- mcp/middleware_bridge.go mcp/ping_params_test.go` equals `git diff 53010eb^ 53010eb -- mcp/`, and the other `mcp/` paths are R31-A's five, byte-equal to `3252e76`; no other `mcp/` path changes*; the execution record maps each new commit to its source commit (`53010eb`, `9695072`, `494cf94` *(`494cf94` added 2026-12-19, text-only fix pass: the third commit is `494cf94`'s two paths, R29)*, *`3252e76` (added 2026-12-20)*) | in a scratch clone also cherry-pick `2773211`; the name check fails |
| R2 *(superseded 2026-12-20)* | exported API of the root module | decided: no exported declaration of `mcp`, `protocol`, `transport` or `codec` is added, removed or changed against `v0.1.0` | `go doc -all` of each package at `v0.1.0` and at the tip, compared: identical. *Amended 2026-12-20, record pass 4 (R30):* `3252e76` adds two lines to the doc comment of `ClientSession.Capabilities` and changes no declaration, so the comparison is: identical for `protocol`, `transport` and `codec`; for `mcp`, the only difference is those two added comment lines ("It is not an operation with a response, so a failed session reports its" / "transport failure here, as Wait and Err do."). Seen 2026-12-20 on a scratch copy of `9ffb7bb` with `3252e76`'s four `mcp/` sources: `diff` of the two `go doc -all ./mcp` outputs printed `261a262,263` and those two lines only | add an exported function on a scratch copy; the comparison differs |
| R3 *(superseded 2026-12-20)* | the ping rows on the branch | decided: S1, S2 and S6's function test fail at `v0.1.0` and pass at the tip; S3, S4 and S6's wire test pass at both | the six tests on a scratch `v0.1.0` plus the test file (three fail) and at the tip (six pass); the Phase 3 plants re-run on a scratch copy of the tip | remove the `ping` case; widen the tolerance to the `default` branch (Phase 3's two plants) |
| R4 *(superseded 2026-12-20)* | the records on the branch | decided: this pair is carried as it stood at `53010eb` and is not amended on the branch; the pair on `main` is the authority. `v0.1.0`'s record check and Markdown lint pass on the tip | `make check-records` and `make markdownlint` at the tip exit 0 | a broken link in a scratch copy: record check exit 1 (seen 2026-12-19) |
| R5 *(superseded 2026-12-20)* | where the branch is built | decided: in a scratch clone of the repository; the live clone's `HEAD` is never switched (the 0024 and 0025 stream works there) and `git worktree` is never used (branch gates). Pushes name the GitHub remote URL. Afterwards the live clone only fetches. *Amended 2026-12-19, record pass 2 (R6):* the commits are made on a detached `HEAD` at `v0.1.0` in that clone; no branch is created, locally or on `origin`. The clone is kept until R13 and R14 pass | the live clone's `git branch --show-current` (`main`) and `git status --porcelain` are the same before and after Phase 5; in the scratch clone `git branch --show-current` prints nothing and `git branch --list` lists only the clone's default branch | — |
| R6 *(superseded 2026-12-20)* | ~~the release branch's name~~ *amended:* how `v0.1.1` is carried on `origin` | ~~**open** (question R6 below). Whatever the name, it must not exist on `origin` before the push; if it does, the phase stops~~ **decided (owner ruling 2026-12-19, verbatim: "Tag only (Recommended)"; option (c) of question R6):** an annotated `v0.1.1` tag on the gated tip, built and gated in a scratch clone (R5, R9); `main` stays the only line; only the tag push needs the owner's word (R12). No release branch is pushed. If a `v0.1.2` is ever needed, a branch is cut from the tag then, through an amendment (R16). Neither route starts CI: `v0.1.0` has no `.github/` | before the push, `git ls-remote --tags origin refs/tags/v0.1.1` prints nothing (if it prints a line, the phase stops); after it, `git ls-remote --heads origin` lists `main` only, as before | **Plant R6 (added 2026-12-19, text-only fix pass):** a scratch bare repository standing in for `origin`, already holding `refs/tags/v0.1.1`: `git ls-remote --tags <scratch> refs/tags/v0.1.1` prints one line, so the gate "prints nothing" fails and the phase stops; and a second scratch bare repository holding `main` and a branch `release/v0.1`: `git ls-remote --heads <scratch>` lists two heads, so the gate "lists `main` only" fails |
| R7 *(superseded 2026-12-20)* | the `go`, `toolchain` and `golang.org/x/` lines | ~~decided (the ruling's "v0.1.0 plus 53010eb"): unchanged, `go 1.27.0`, `toolchain go1.27.4`, `x/text v0.14.0`, `x/sys v0.41.0`. No consumer is affected: the `toolchain` line is not inherited, the `go` line is a floor (duckduckgo and magictools' fleet say `go 1.27.5`), and minimal version selection keeps a consumer's higher `x/` versions. Reopened only if the owner picks R8 (c)~~ *Re-decided 2026-12-19, record pass 2 (owner ruling on R8, verbatim: "Backport the 1.27.5 pin move (Recommended)"):* the three modules say `go 1.27.5` with no `toolchain` line, as on `main` after 0020; `x/text v0.14.0` and `x/sys v0.41.0` are unchanged, `x/sys` and `uritemplate` move to direct requirements (0020's tidy), and no module version is raised. A consumer must be at `go 1.27.5` or above (R28); minimal version selection keeps its higher `x/` versions. The tag names no vulnerable toolchain | `git diff v0.1.0 <tip> -- go.mod go.sum cmd/mcpgen/go.mod fleet/go.mod tools/versions.json` equals `git diff 9695072^ 9695072 --` the same paths; `govulncheck ./...` at go1.27.5 on the tip exits 0 (the three uncalled findings of the facts table may remain) | raise `x/text` in a scratch `go.mod`; the diff check fails |
| R8 *(superseded 2026-12-20)* | the Go the branch's gates run under | ~~**open** (question R8 below). The branch's own gates require go1.27.4-built linters and, for `make setup`, go1.27.4 itself; the hosts run go1.27.5~~ **decided (owner ruling 2026-12-19, verbatim: "Backport the 1.27.5 pin move (Recommended)"; option (c) of question R8):** `v0.1.1` carries 0020's pin move, so its own gates name go1.27.5 and linters built with it, and they run on the hosts' go1.27.5. `make setup-network` in each scratch clone prepares golangci-lint `2.15.0` and Revive built with go1.27.5 inside the clone; nothing is installed on a host. How the move is carried onto `v0.1.0` is R24 | `go version` on each host prints go1.27.5 (Phase 5 step 0); `make setup-network` exits 0 in each clone; R9's logs | — |
| R9 *(superseded 2026-12-20)* | the gates before any push | decided: at the tip, under R8's answer, the repository's own targets as they exist at `v0.1.0`: `make pre-add-check` (gofmt, vet, test with inventory accounting and lint, for the three modules), `make check-records`, `make markdownlint`, on this macOS machine, the Linux machine and the Windows laptop in native Windows; never WSL. *Amended 2026-12-19, record pass 2 (R8):* the pin move changes the generator identity chain and the selftest fixtures, which `pre-add-check` does not run, so each host also runs `make setup-network` first, and `make generate-check` and `make gate-selftest`; this macOS machine also runs `python3 -B scripts/test_r5_review.py` and, if R24 carries it, `python3 -B scripts/test_refresh_generation_pins.py`, which no `v0.1.0` target runs. The fresh-clone `coverage.json` failure is R29; any other failure not caused by the backport is R27. `make_tasks.py` queues heavy goals through `run-heavy` itself, so on this macOS machine the target is not wrapped again; remote legs go through `run-on-host` (`--need linux --no-wsl --with-git`; `--need windows --with-git`). The six ping tests also run `-race -count=50` with `GOMAXPROCS=2` on this macOS machine and the Linux machine (`--race`). *Amended 2026-12-20, record pass 4 (R32):* so do `TestCommandExitMidCall` and `TestCompletedOperationKeepsItsOutcome`. Pass: exit 0 and no line beginning `FAIL` in each log | the logs, exit statuses captured before any filter | the plants of R3 |
| R10 *(superseded 2026-12-20)* | the `CHANGELOG.md` entry | ~~**open** (question R10 below)~~ **decided 2026-12-19 as the coordinator's default, not an owner ruling** (option (a) of question R10, stated to the owner with no objection): the `v0.1.1` commit set holds one docs commit adding `## [0.1.1] - <committer date of the tagged commit>` above `## [0.1.0]`, with a Fixed item for the ping tolerance (S1, S2) and, with R8's ruling, a Changed item for the Go 1.27.5 floor of every module and the two requirements made direct (R7). No `[Unreleased]` section is added on this line. `main`'s `CHANGELOG.md` is not changed by Phase 5; 0024's `[0.2.0]` entry reconciles with `[0.1.1]` in 0024's own pass (R18). *Amended 2026-12-20, record pass 4 (owner ruling "Backport all of 3252e76"):* the Fixed list gains `3252e76`'s one user-visible item, its five lines copied verbatim from that commit's `[Unreleased]` hunk ("An operation whose response arrived keeps its result when the transport fails afterwards, …; `Wait` and `Err` still report the session's failure."), after the ping item. `3252e76`'s other changes are tests, lint configuration and gate scripts, with no user-visible effect, and get no item. The entry is commit (5) (R1) | the section read back; its date equals `git show -s --format=%cs <tip>`; `make markdownlint` exits 0 at the tip; *(added 2026-12-20)* a one-off Python script asserts that the five added lines of `git diff 3252e76^ 3252e76 -- CHANGELOG.md` under `### Fixed` appear verbatim, in order, inside the `[0.1.1]` section, and that the file has no `[Unreleased]` heading | a scratch `CHANGELOG.md` with another date: the date comparison reports the mismatch; *(added 2026-12-20)* a scratch `CHANGELOG.md` with the `3252e76` item removed, and another with an `## [Unreleased]` heading added: the script reports each |
| R11 *(superseded 2026-12-20)* | the tag | decided: an annotated tag `v0.1.1` on the tip that passed R9, made in the scratch clone and pushed by the coordinator only on the owner's word in that turn; never moved or deleted after the push (the checksum database keeps its first content). No `fleet/*` tag (0024 V32). No GitHub Release is created; none is needed for the Go module | `git ls-remote --tags origin refs/tags/v0.1.1 'refs/tags/v0.1.1^{}'` prints two lines and the peeled SHA is the gated tip; `git cat-file -t v0.1.1` says `tag`; `gh release list` still empty | — |
| R12 *(superseded 2026-12-20)* | ~~the two pushes~~ *amended 2026-12-19 (R6):* the one push, the tag's | *Amended 2026-12-19, record pass 2 (R6, "Tag only (Recommended)"):* there is no branch push; only the tag push, and it needs the owner's word in that turn; no session grant covers it. As first written, with the branch push now void: decided: ~~the branch push and~~ the tag push ~~each need~~ needs the owner's word in that turn (CLAUDE.md, branch gates G6: the tag publishes a module version). Before asking, the global disclosure guard runs over the outgoing commits and the identifier scan of the tip finds no hostname, account name or real-machine path. A refused push (the name or tag already on `origin`) stops; no force | the guard's exit status; the push output | — |
| R13 *(superseded 2026-12-20)* | the tag is pushed but the proxy does not serve it yet | decided (0024 V34's form): in an empty scratch module with `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB` empty, `GOFLAGS=-mod=mod` and `GOWORK=off`: `go list -m github.com/maccavelli/go-mcp-lib@v0.1.1` prints exactly that; `go list -m -retracted -json` of it has no `Retracted`; `@v/v0.1.1.info` has `Origin.Ref` `refs/tags/v0.1.1` and `Origin.Hash` equal to the peeled SHA. A 404 or a cached not-found gets one bounded 300-second wait and one more read; stale twice stops for the owner. No `GOPROXY=direct`, `GONOSUMDB` or `GOFLAGS=-insecure` route | the reads | the same command at `v0.1.9` fails naming `v0.1.9` |
| R14 *(superseded 2026-12-20)* | the checksum database lags or disagrees | decided: `go mod download -json github.com/maccavelli/go-mcp-lib@v0.1.1` in that module exits 0 with `Sum` and `GoModSum`. A lag gets R13's one bounded wait; a verification error (`SECURITY ERROR`, `verifying module`) stops for the owner and the tag is not moved (R11) | the read | — |
| R15 *(superseded 2026-12-20)* | `@latest` | decided: names `v0.1.1` until `v0.2.0` is tagged, then `v0.2.0` (0024 V34 reads it then); neither is a defect | read once after R13 | — |
| R16 *(superseded 2026-12-20)* | `v0.1.1` is found defective after the push | decided: no tag deletion or move. A fix is a later patch tag ~~on the release branch~~ (`v0.1.2`) *(amended 2026-12-19, R6: on a branch cut from `v0.1.1` at that time, named then)*, and a retraction, if the owner rules one, is a `retract v0.1.1` directive in a later version's `go.mod`, each through an amendment and the owner's word. duckduckgo's selection skips a retracted version (its Q12) | — (rule) | — |
| R17 *(superseded 2026-12-20)* | `v0.2.0` is tagged before `v0.1.1` | decided (the ruling: duckduckgo "takes v0.1.1, and v0.2.0 comes later in its own pass"): Phase 5 still runs; Go orders `v0.1.1` below `v0.2.0`, so `@latest` stays `v0.2.0` | step 0 records the proxy's list | — |
| R18 *(superseded 2026-12-20)* | statements elsewhere that this release makes untrue | out of scope for this pass: 0016 FR40 ("0019's fix stays unpublished") and 0024 V28 and V31 (`v0.2.0` as the release that first carries the tolerance). 0024 gets a dated More Information note only; its rows and 0016 are annotated in their own passes (0024 V28 already plans the 0016 annotation) | 0024's note read back | — |
| R19 *(superseded 2026-12-20)* | building Phase 5 while S5 keeps this record `proposed` | ~~**open** (question R19 below): the global rules allow mutation only under an `accepted` MADR~~ **decided (owner ruling 2026-12-19, verbatim: "Move S5 to a new pair 0026 (Recommended)"; option (a) of question R19):** S5 and its design (S5a to S5g) move, with their IDs, test names and Phase 4, to [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md) and its PLAN; S5 is struck here with a pointer. 0024 V35's pause of "0019 Phase 4 (S5)" now names 0026, by a dated note there. This record then has ~~no open row but R24 and R29 (both found in record pass 2); once they are ruled~~ *no open row (R24 and R29, found in record pass 2, were ruled in pass 3)*; the owner can accept it, and Phase 5 runs only after that acceptance | this record's state tables read back: ~~no row open but R24 and R29~~ no row open; 0026's table carries S5 and S5a to S5g; `make check-records` exits 0 with the 0026 rows in `docs/README.md` | — |
| R20 *(superseded 2026-12-20)* | a `v0.1.0` test fails on a host for a reason fixed later on `main` (for example `3f66ba2`, `5856e12`, `0eacc8d`, `6927f9b`, `3252e76`) | decided: Phase 5 stops for the owner with the log. A backport widens R1 and needs an amendment and the owner's word | the gate logs | — |
| R21 *(superseded 2026-12-20)* | a gate log carries the golang/go#81238 crash signature (`exception dispatched below goroutine stack bottom` or `unsafe.Slice: len out of range`) | decided: stop for the owner; no re-run. The Windows laptop has no AMX (magictools `docs/reports/0051-REPORT-windows-runtime-crash-in-db-and-handler-tests.md`) | the logs read | — |
| R22 *(superseded 2026-12-20)* | a heavy run of the 0024 or 0025 stream on the same host | decided: one heavy run per host; `run-heavy` and `run-on-host` queue them; the coordinator never briefs two heavy runs onto one host at once | `run-heavy --status` before each run | — |
| R23 *(superseded 2026-12-20)* | a remote host cannot run `v0.1.0`'s heavy goals (no `run-heavy` for `make_tasks.py` and no queue ticket, no git work tree, or node 26.13.0 and npm 11.20.0 missing for `setup`) | decided: Phase 5 step 0 probes each host read-only; a missing item stops the phase before any build; nothing is installed on a host except what R8's answer names | the probe output | — |
| R24 *(superseded 2026-12-20)* | how 0020's pin move is carried onto `v0.1.0` (added 2026-12-19, record pass 2) | ~~**open** (question R24 below).~~ **decided (owner ruling 2026-12-19, verbatim: "One adapted backport commit (Recommended)"; option (a) of question R24, which read: "Drop the 10 CI files, keep v0.1.0's side of make_tasks.py (plus the selftest entry) and of probe_output_retention.py, and keep the rest. Cost: a hand-adapted commit; about 20 extra files on the tag.").** `9695072` does not cherry-pick cleanly onto `v0.1.0` plus `53010eb` (facts, record pass 2): ten conflicts on CI files `v0.1.0` lacks, two content conflicts (`CHANGELOG.md`, `scripts/make_tasks.py`), and `scripts/probe_output_retention.py` merges but imports from the absent `scripts/cicd_profile.py`. The pin files themselves apply byte for byte. The adapted commit is one commit, mapped to `9695072`, of exactly 21 paths (record pass 2's scratch clone, index after `git cherry-pick --no-commit 9695072`; 20 beyond `53010eb`'s five, `docs/README.md` counted once): **(i) 17 paths byte-equal to `9695072`:** `go.mod`, `cmd/mcpgen/go.mod`, `fleet/go.mod`, `tools/versions.json`, `schema/generation-profile.json`, `schema/sdk-map.json`, `protocol/api.json`, `protocol/generated-manifest.json`, `cmd/mcpgen/internal/profile/pins.go`, `tools/r2-candidate-migration.json`, `tools/r2-candidate-migration-pre-0020.json`, `scripts/refresh_generation_pins.py`, `scripts/test_refresh_generation_pins.py`, `scripts/test_r5_review.py`, `docs/decisions/0002-MADR-build-schema-driven-mcp-framework.md`, `docs/decisions/0020-MADR-move-go-toolchain-pin-to-1-27-5.md`, `docs/decisions/0020-PLAN-move-go-toolchain-pin-to-1-27-5.md`; **(ii) 2 paths with `9695072`'s pin hunks only** (their `9695072` versions also carry CI content `v0.1.0` lacks; the hunks applied without conflict): `scripts/test_gate.py`, `scripts/test_make_tasks.py`; **(iii) 1 adapted path:** `scripts/make_tasks.py`, `v0.1.0`'s side plus `test_refresh_generation_pins.py` added to the selftest tuple (`scripts/make_tasks.py:102-103` at `v0.1.0`); **(iv) 1 merged path:** `docs/README.md`, `v0.1.0`'s side plus the two 0020 rows (the `53010eb` commit already added the two 0019 rows). Not in the commit: the ten CI paths (`.github/workflows/verify.yml`, `scripts/ci_summary.py`, `scripts/cicd_cell.py`, `scripts/cicd_profile.py`, `scripts/test_ci_summary.py`, `scripts/test_cicd_contract.py`, `scripts/test_cicd_receipt.py`, `scripts/test_verify_workflow.py`, `scripts/verify_workflow.py`, `tools/cicd-profile.json`), `scripts/probe_output_retention.py` (`v0.1.0`'s side, unchanged) and `CHANGELOG.md` (R10's entry). The execution record lists the commit's SHA and this set read back from `git show --name-status` | **Check R24-A (pins byte for byte):** `git diff --exit-code --stat <adapted commit> 9695072 -- <the 17 paths of (i)>` exits 0 with no output (seen 2026-12-19 on the scratch clone's index: exit 0). The two paths of (ii) are checked by a one-off Python script in the scratch directory: every added or removed line of `git diff v0.1.0 <adapted> -- <path>` is a line of `git diff 9695072^ 9695072 -- <path>`; and `git diff v0.1.0 <adapted> -- scripts/make_tasks.py` is exactly the one selftest entry. **Check R24-B (no CI file from `9695072` on the tag):** at the tip, `git cat-file -e <tip>:<path>` exits non-zero (128) for each of the ten paths, `git ls-tree -r --name-only <tip> .github` prints nothing, and `git diff --name-only v0.1.0 <tip>` equals R1's list | **Plant R24-A:** the same `git diff --exit-code` over the 17 paths plus `scripts/test_gate.py` exits 1 listing it (seen 2026-12-19 on the scratch clone's index: exit 1, 3 insertions, 99 deletions); at execution also a scratch copy of the tip with one byte of `go.mod` changed, which the check reports by path. **Plant R24-B:** a scratch copy of the tip with `scripts/cicd_profile.py` from `9695072` added: the `cat-file` check exits 0 for that path and the name-list comparison differs; a second with `.github/workflows/verify.yml` added: `git ls-tree` prints it |
| R25 *(superseded 2026-12-20)* | the certification shape, against 0024's single certification (added 2026-12-19, record pass 2) | decided (writer, by this pass's brief "where the single-certification shape of 0024 applies, mirror it; otherwise state why not"; for the owner's confirmation at acceptance). Mirrored: one gate run per host (R9) at one tip SHA certifies the tag; the tag is created on exactly that SHA after every R9 log passes (R11's peeled-SHA check); any change of the tip voids every log and R9 runs again in full (as 0024 V60). Not mirrored, and why: 0024's receipt, vulnerability evidence and one-hour window (V39, V61) rest on `make preflight`, `make vuln-evidence` and `make verify-receipt`, which `v0.1.0` does not have (its `LEAF_GOALS`, `scripts/make_tasks.py:19-24`); and 0024 V58's wait for a green `verify` run does not apply, because no workflow exists at `v0.1.0` and R24 keeps `.github/workflows/verify.yml` off this line, so the tag push starts nothing and no CI result exists to wait for. In place of the evidence step, `govulncheck ./...` at go1.27.5 runs on this macOS machine at the tip in the turn the owner is asked for the tag push, because the vulnerability database changes daily; no other time limit applies, since the gated content cannot change under the tag | the R9 logs each name the tip SHA; R11's peeled SHA equals it; the `govulncheck` log of that turn, exit 0 | a scratch tip with one more commit after the gates: its SHA differs from the logs' and the comparison reports it |
| R26 *(superseded 2026-12-20)* | the tag's message (added 2026-12-19, record pass 2) | decided (writer's default, stated to the owner at hand-back; not an owner ruling): `git tag -a v0.1.1 -F <file>` in the scratch clone, the file holding the `[0.1.1]` section of R10 as committed; no `-m`. The message names no host, account or real path (R12's scan covers it) | `git cat-file -p v0.1.1` shows the section text; R12's scan of it | — |
| R27 *(superseded 2026-12-20)* | a `v0.1.0` gate fails for a reason the pin move did not cause (added 2026-12-19, record pass 2) | decided (R20's rule widened from tests to every R9 gate): Phase 5 stops for the owner with the log; no workaround and no backport without an amendment. To tell the two apart, a gate that fails at the tip is re-run once at plain `v0.1.0` on this macOS machine under `v0.1.0`'s own pins (go1.27.4 from the module cache first on `PATH`, `make setup-network` in that clone), through `run-heavy`: the same failure there is pre-existing; a pass there makes it a defect of the backport. Either way Phase 5 stops. Known candidates: the fresh-clone generator failure (R29), and `scripts/test_gate.py` `test_complete_inventory_and_missing_owner_plant`, which 0016's PLAN recorded failing in a pristine clone of `c2495eb` before `v0.1.0` (not re-checked at `v0.1.0`) | the tip's log and the `v0.1.0` re-run's log | — |
| R28 *(superseded 2026-12-20)* | a consumer whose `go` line is below 1.27.5 (added 2026-12-19, record pass 2) | decided (consequence of R8's ruling): `v0.1.1`'s `go 1.27.5` is a floor the consumer inherits; `go get github.com/maccavelli/go-mcp-lib@v0.1.1` raises a lower `go` line in the consumer's `go.mod`. The fleet's consumers already say `go 1.27.5`: magictools' `fleet/go.mod` at `fleet/v0.2.0`, and duckduckgo after its 0019 Phase 1. Nothing in this repository enforces it; the CHANGELOG's Changed item states it | the CHANGELOG item read back (R10); `git show v0.1.1:go.mod` line 3 after the tag | — |
| R29 *(superseded 2026-12-20)* | a fresh clone lacks `v0.1.0`'s git-ignored generator output (added 2026-12-19, record pass 2) | ~~**open** (question R29 below).~~ **decided (owner ruling 2026-12-19, verbatim: "Backport 494cf94's fix (Recommended)"; option (a) of question R29).** The commit is `494cf94`'s two paths and nothing else: the `.gitignore` exception (`!/protocol/coverage.json` and its comment line) and the tracked `protocol/coverage.json` (blob `ba81cd7`, SHA-256 equal to `v0.1.0`'s manifest value), with no Go code change; `494cf94`'s other 24 files stay out. It is the third commit (R1). Evidence: the manifest's `coverage.json` hash is identical at `v0.1.0` and `9695072` (`protocol/generated-manifest.json:20`, `a4e8089a…60105d4`). At `v0.1.0`, `protocol/coverage.json` is generated output excluded by `.gitignore` (`coverage.*`), so a fresh clone lacks it: `go run . check` in `cmd/mcpgen` exits 1 with `prior output missing or changed: coverage.json` (seen at plain `v0.1.0` and on the pin-move tree), and 0016's PLAN recorded `TestRepairA11ActualProduct` and `TestRepairA13Recovery` (the generator module's tests, run by `make pre-add-check`) failing the same way in fresh clones, which is why `v0.1.0`'s `make_tasks.py` routes heavy goals to the session host. `main` fixed it in `494cf94` ("Track protocol/coverage.json through a .gitignore exception. The coverage.* pattern had excluded it, so fresh clones failed the generator ownership tests"). The tracked file (blob `ba81cd7`, the same at `494cf94` and `5fe2224`) has SHA-256 `a4e8089a…60105d4`, the value `v0.1.0`'s `protocol/generated-manifest.json:20` names; the live clone's untracked copy is the same blob. Every Phase 5 scratch clone is fresh, so R9's three-host gates meet this on every host | **Check R29:** `git clone` of the tag candidate (the tip) into an empty scratch directory, then in the clone `git ls-files --error-unmatch protocol/coverage.json` exits 0, `git check-ignore -q protocol/coverage.json` exits 1 (not ignored), the file's SHA-256 equals `protocol/generated-manifest.json:20`, and `go run . check --repo ../.. --format json` in `cmd/mcpgen` exits 0 (it exited 1 with `prior output missing or changed: coverage.json` on a fresh clone of plain `v0.1.0`: `mcpgen-check-v010.log`, record pass 2) | **Plant R29:** in a scratch copy of that fresh clone, `git rm protocol/coverage.json`, commit and re-clone (or delete the file from the working tree): the same `go run . check` exits 1 with `prior output missing or changed: coverage.json`, and `git ls-files --error-unmatch` exits 1. The failure is already seen at plain `v0.1.0`, which lacks the file; it is seen again at execution on the tip with the file removed |
| R30 *(superseded 2026-12-20)* | the fifth commit's content (added 2026-12-20, record pass 4) | **decided (owner ruling 2026-12-20, verbatim: "Backport all of 3252e76"; the rejected options were "Backport 3252e76's test/script hunks only" and "Drop v0.1.1; wait for v0.2.0").** One commit, mapped to `3252e76`, made on commit (3) (R1): `git cherry-pick --no-commit 3252e76`, then `git cherry-pick --quit`, of exactly 18 paths. **(i) 14 paths byte-equal to `3252e76`** (facts, "Paths taken whole"): `.golangci.yml`, `cmd/mcpgen/internal/publish/journal_test.go`, `cmd/mcpgen/lint_runner_test.go`, `cmd/mcpgen/lint_runner_unix_test.go`, `cmd/mcpgen/lint_runner_windows_test.go`, `internal/contracttest/command_test.go`, `internal/transporthandle/command_test.go`, `internal/transporthandle/command_windows_test.go`, `mcp/client.go`, `mcp/completed_outcome_test.go`, `mcp/operations.go`, `mcp/session.go`, `mcp/transport_lifecycle.go`, `tools/test-inventory.json`. **(ii) 4 paths carrying `3252e76`'s hunks only**, each adaptation named: `scripts/make_tasks.py` (the `setup.markdown` hunk, merged cleanly; none); `scripts/test_gate.py` (the module-bound assertion, merged cleanly; none); `scripts/gate_common.py` (the bounds block merged cleanly and is kept as written, including `RACE_TIMEOUTS`, which has no caller on this line, and the comment that names `tools/cicd-profile.json` and `cicd_profile.ledger_errors`, which are not on this line; **adaptation:** in `test_module`, `v0.1.0`'s body with `3252e76`'s three bound lines, `bound = TEST_TIMEOUTS[name]`, the `-timeout={bound - TIMEOUT_GRACE}s` argument and `timeout=bound`, and without `494cf94`'s `outcomes` and `_outcome`; **adaptation:** the `race_module` and `_outcome` hunk is dropped, because `v0.1.0` has neither a race leaf nor those functions); `scripts/test_make_tasks.py` (**adaptation:** the `TestSetupMarkdownProbe` class only; `494cf94`'s `TestDedicatedRunnerDispatch`, the hunk's context, is not taken). **Not in the commit, each an adaptation:** `scripts/cicd_profile.py`, `scripts/test_cicd_contract.py`, `tools/cicd-profile.json` (absent at `v0.1.0`; R24 keeps CI files off this line); `CHANGELOG.md` (commit (3)'s side; the item goes into R10's entry, commit (5)); `docs/decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md` (commit (3)'s side: the entry follows `494cf94`'s entries, which are not on this line, and describes CI content that is not either; the pair on `main` is the authority, as R4 holds for this pair). The commit's message is the global hook's, read line by line against its diff; one naming content the commit lacks stops the phase (deviations 4 and 5) | R31's checks; `git show --name-status <commit 4>` read back in the execution record | R31's plants |
| R31 *(superseded 2026-12-20)* | checks of the fifth commit (added 2026-12-20, record pass 4) | decided (follows R30): the 14 whole paths are byte-equal to `3252e76`; the 4 hunk paths change only lines `3252e76` changes; the commit touches exactly R30's 18 paths; no CI file and no 0016 PLAN change reaches the tip | **Check R31-A (byte for byte):** `git diff --exit-code --stat <commit 4> 3252e76 -- <the 14 paths of R30 (i)>` exits 0 with no output. **Check R31-B (hunks only):** a one-off Python script in the scratch directory asserts, for each of the 4 paths of R30 (ii), that every added or removed line of `git diff <commit 3> <commit 4> -- <path>` is a line of the same sign in `git diff 3252e76^ 3252e76 -- <path>`, and prints a `FAIL <path>: <line>` for each line that is not. **Check R31-C (names):** `git diff --name-only <commit 3> <commit 4>` is exactly R30's 18 paths; R24-B's `cat-file` check already covers the three CI paths (they are three of its ten); `git diff --exit-code v0.1.0 <tip> -- docs/decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md` exits 0 | **Plant R31-A:** a scratch copy of the tip with one byte of `mcp/operations.go` changed, and separately `scripts/make_tasks.py` added to the 14-path list: `git diff --exit-code` exits 1 naming the path. **Plant R31-B:** a scratch copy of commit (4) with one extra line in `scripts/gate_common.py`: the script prints `FAIL scripts/gate_common.py` with that line. **Plant R31-C:** a scratch copy with `tools/cicd-profile.json` from `3252e76` added: the name list differs and R24-B's `cat-file -e` exits 0 for it |
| R32 *(superseded 2026-12-20)* | `3252e76`'s own tests on this line (added 2026-12-20, record pass 4) | decided (the brief of the ruling: behaviour tests red before and green after). **Behaviour tests, red at commit (3) and green at commit (4):** `TestCompletedOperationKeepsItsOutcome` (`mcp`; red seen 2026-12-20 on `9ffb7bb` plus the test file, green with the four sources, facts); `TestSetupMarkdownProbe`'s two tests (`scripts/test_make_tasks.py`; red because `MARKDOWN_PROBE_TARGET` is absent); `test_fresh_command_exit_and_environment` (`scripts/test_gate.py`; red because `TEST_TIMEOUTS` is absent); `TestRepairA11LintRunnersSerialize` (`cmd/mcpgen`; red under `v0.1.0`'s `.golangci.yml`, as 0016's PLAN recorded against `3252e76^`: "parallel golangci-lint is running" after 5 s). **Red only on a host:** `TestFailedWriteCleanupSparesAReplacedFile` (red on the Windows laptop at `9ffb7bb`, pass 2's log; green there after; its after-close case passes on all hosts). **Timing:** `TestCommandExitMidCall/idle` (red on the Linux machine under load, pass 2's log; no deterministic red: `TestCompletedOperationKeepsItsOutcome` pins the same boundary deterministically, which is why `3252e76` added it). **Characterization:** the windows descriptor count in `TestCommandStartFailure` (passed on the Windows laptop at `9ffb7bb`; passes after). Under the timing rule, `GOMAXPROCS=2 go test -race -count=50 -run 'TestCommandExitMidCall\|TestCompletedOperationKeepsItsOutcome'` over `./internal/contracttest/ ./mcp/` runs on this macOS machine through `run-heavy` and on the Linux machine through `run-on-host --need linux --no-wsl --race` | the red run at commit (3) plus each test file alone and the green run at commit (4), each on a scratch copy, logs kept; the R9 gates on all three hosts; the two race logs, exit 0 and no `FAIL` line | **Plant R32:** on a scratch copy of the tip, `operationFailure` without its nil check (`return s.transportFailure(err)` alone) on the client: `TestCompletedOperationKeepsItsOutcome` fails; `make_tasks.py`'s `setup.markdown` step back to `--help`: `TestSetupMarkdownProbe` fails; `timeout=bound` removed from `test_module`: `test_fresh_command_exit_and_environment` fails with `FAIL module bound not applied to the run`; `.golangci.yml` without `allow-serial-runners`: `TestRepairA11LintRunnersSerialize` fails |
| R33 *(superseded 2026-12-20)* | the pass 2 gate failures `3252e76` fixes (added 2026-12-20, record pass 4) | decided (evidence in the facts): `setup.markdown` on all three hosts, the Linux nested `TestCommandExitMidCall/idle` in `TestRepairA11ActualProduct`, the Linux generator `go test exit 124` (the 600 s default bound; R30's adapted `test_module` gives the generator 1800 s), and the Windows `TestFailedWriteCleanupSparesAReplacedFile` are fixed by commit (4). Not shown by any run: whether `TestRepairA13Recovery/cleanup-restore`, which the 600 s kill interrupted, passes on the Linux machine within the new bound (0016's pass 3 fixed its fixed 150 s child budget in `7eb634a`, which is not on this line); a failure there stops under R20 and R27 | each of these passes in pass 3's R9 logs on its host | — (R32's plants cover the fixes) |
| R34 | Linux `TestEraClientLegacyHTTP` (`Close` returns "connection terminated"; added 2026-12-20, record pass 4) | ~~**open** (question R34 below).~~ **Closed 2026-12-20 without a ruling of its own: `v0.1.1` is withdrawn (owner ruling "Switch to v0.2.0 (Recommended)", record pass 5), which is question R34's option (c).** `v0.2.0` carries the fix (`0eacc8d`, `5856e12` and `6927f9b` are ancestors of `main`). Cause, as found: 0016 FA38, fixed on `main` by `5856e12` on top of `0eacc8d`, with `6927f9b` fixing two of `5856e12`'s tests; not by `3252e76` and not by `0eacc8d` alone (facts) | — (closed) | — |
| R35 | Windows `scripts/test_make_tasks.py`: five `Path.home()` errors and one follow-on failure (added 2026-12-20, record pass 4) | ~~**open** (question R35 below).~~ **Closed 2026-12-20 without a ruling of its own: `v0.1.1` is withdrawn (owner ruling "Switch to v0.2.0 (Recommended)", record pass 5), which is question R35's option (c).** The defect is not fixed by the withdrawal: it is on `main` and meets `v0.2.0`'s gates on the Windows laptop; no record owns its fix yet, and it is reported to the coordinator. *(Note, 2026-12-20, record pass 6: owned since by 0024 V64, owner ruling "Into 0024 Phase 4/5".)* Cause, as found: a test defect present at `v0.1.0` and still on `main`; not a scratch-environment issue (facts) | — (closed) | — |
| R36 | npm 12.2.3 on this macOS machine against `v0.1.0`'s 11.20.0 pin (added 2026-12-20, record pass 4) | ~~**open** (question R36 below).~~ **Closed 2026-12-20: `v0.1.1` is withdrawn (record pass 5), and the owner ruled the npm question for `main`, verbatim: "Move the pin to npm 12.2.3"** (question R36's option (c), on `main` only, since no patch line remains). The pin move is [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md), not this record. As found: `setup.npm` and `setup.conformance` fail on this macOS machine at the tip and at plain `v0.1.0` (pass 2's R27 log); the Linux machine and the Windows laptop read 11.20.0 | — (closed) | — |

#### Open questions for the owner

Each list is kept as it was put, with the ruling under its heading.

**R6, the branch name.**

*Ruled 2026-12-19, verbatim: "Tag only (Recommended)": option (c), put again
to the owner as the recommended option after a comparison of (a) and (c).
Rows R5, R6, R12 and R16.*

* (a) *Recommended:* `release/v0.1`. It names the maintenance line, so a later
  `v0.1.2` lands on the same branch. Cost: a prefix other than the branch-gate
  default `feature/`, which the skill allows when the owner names it; a second
  long-lived line on `origin`.
* (b) `feature/v0-1-1-legacy-ping`, the branch-gate default form. Cost: a
  feature name for a maintenance line; a `v0.1.2` needs a new branch from the
  tag.
* (c) No pushed branch: build on a local branch in the scratch clone and push
  only the tag. Cost: on `origin` the commit is reachable only through the tag,
  which departs from the ruling's "release branch".

**R8, the Go the branch's gates run under.**

*Ruled 2026-12-19, verbatim: "Backport the 1.27.5 pin move (Recommended)":
option (c), put again as the recommended option with govulncheck's result
(four called standard-library advisories at go1.27.4, none at go1.27.5). Rows
R1, R7, R8 and R9; how the move is carried is R24.*

* (a) *Recommended:* `v0.1.0`'s pins as they are. Put go1.27.4 (the
  `golang.org/toolchain` module, fetched through the proxy where a host lacks
  it) first on `PATH` for the gate, prepare golangci-lint 2.15.0 and Revive
  built with it inside each scratch clone with `make setup-network`, then run
  R9. Cost: a go1.27.4 download on each host that lacks it and two linter builds
  per clone; the tests run on go1.27.4, which carries GO-2026-7052, -7051,
  -7049 and -7038 at test time only (consumers build with their own Go).
* (b) Run the gates at go1.27.5 with the two Go values in `tools/versions.json`
  changed in the scratch clone only, never committed. Cost: the gate qualifies a
  compiler the tag's pins do not name, by editing the gate's input; close to a
  workaround, and the record would say so.
* (c) Widen `v0.1.1` with 0020's pin move: `go 1.27.5`, no `toolchain` line,
  `tools/versions.json`, and the byte-pinned generator identity chain of 0020
  S24, by hand, since the refresher script is not at `v0.1.0`. Cost: many files
  beyond `53010eb`, against the ruling's "v0.1.0 plus 53010eb"; R7 reopens;
  `v0.1.1` would then carry the security floor too.

**R10, the `CHANGELOG.md` entry.**

*Settled 2026-12-19 as the coordinator's default, option (a), stated to the
owner with no objection; not an owner ruling. Row R10.*

* (a) *Recommended:* one docs commit on the branch adding `## [0.1.1] - <date
  of the tagged commit>` with a Fixed item for the ping tolerance. Cost: one
  file beyond `53010eb`.
* (b) No CHANGELOG change; the annotated tag's message carries the note. Cost:
  the published module's CHANGELOG ends at 0.1.0.
* (c) (a), plus the same `[0.1.1]` section on `main` now. Cost: it edits
  `CHANGELOG.md`, which 0024's Phase 4 rewrites (V31), in the middle of that
  build.

**R19, building under a `proposed` record.**

*Ruled 2026-12-19, verbatim: "Move S5 to a new pair 0026 (Recommended)":
option (a). Row R19;
[0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md).*

* (a) *Recommended:* move S5 and its design (S5a to S5g) to a new pair,
  `0026` (the next free number), and mark S5 here "moved to 0026", so that this
  record has no open row once R6, R8 and R10 are ruled and the owner can accept
  it. Cost: a new pair, and 0024 V35's "0019 Phase 4 (S5)" needs a dated pointer
  in 0024's next pass.
* (b) A scoped acceptance: the owner accepts rows S1 to S4, S6 to S8 and R1 to
  R23 by explicit word, S5 stays open, and the record says so. Cost: an
  exception to "a record with an open row is `proposed`".
* (c) A separate pair `0026` for the `v0.1.1` release alone, accepted on its
  own; this record keeps S5 and stays `proposed`. Cost: it departs from the
  ruling's "Amends go-mcp-lib's open 0019 pair".

**R24, how 0020's pin move is carried onto `v0.1.0` (~~open,~~ record pass 2).**

*Ruled 2026-12-19, verbatim: "One adapted backport commit (Recommended)":
option (a), which read: "Drop the 10 CI files, keep v0.1.0's side of
make_tasks.py (plus the selftest entry) and of probe_output_retention.py, and
keep the rest. Cost: a hand-adapted commit; about 20 extra files on the tag."
Row R24 lists the exact file set and the two checks.*

`9695072` conflicts on twelve files and breaks one more (facts, record pass 2).
The pin itself applies byte for byte.

* (a) *Recommended:* one adapted backport commit, mapped to `9695072`:
  `git cherry-pick --no-commit 9695072`; keep the ten CI files deleted (they
  do not exist at `v0.1.0`, and keeping them out keeps CI off this line, R25);
  take `v0.1.0`'s side of `scripts/make_tasks.py` and add
  `test_refresh_generation_pins.py` to its literal selftest tuple
  (`scripts/make_tasks.py:102-103`); take `v0.1.0`'s side of
  `scripts/probe_output_retention.py` (its loop runs go1.27.5 twice when floor
  and toolchain are equal; no Make target runs it); fold the `CHANGELOG.md`
  hunk into R10's `[0.1.1]` entry; keep the rest as picked: the three
  `go.mod` files, `tools/versions.json`, the identity chain and its archive,
  the refresher and its test, the three test-script hunks, the 0020 pair, the
  0002 note and the two `docs/README.md` rows (record check exit 0 on that
  tree). Cost: a hand-adapted commit, not a pure cherry-pick, checked by a
  file list (R1) and by the gates; 20 files on the tag beyond `53010eb`'s five
  (`docs/README.md`, which both touch, not counted twice).
* (b) Pin only: the three `go.mod` files, `tools/versions.json`, the identity
  chain (`schema/generation-profile.json`, `schema/sdk-map.json`,
  `protocol/api.json`, `protocol/generated-manifest.json`,
  `cmd/mcpgen/internal/profile/pins.go`, `tools/r2-candidate-migration.json`,
  `tools/r2-candidate-migration-pre-0020.json`) and the three test-script hunks
  the new pins need (`scripts/test_gate.py`, `scripts/test_make_tasks.py`,
  `scripts/test_r5_review.py`), taken from `9695072` by path; no refresher, no
  0020 records. Cost: the tag carries hashes whose refresher and rationale
  (0020 S24) are not on the line; a later `v0.1.2` pin change is done by hand.
* (c) Withdraw the backport and use R8's first option (a): `v0.1.0`'s pins,
  with go1.27.4 first on `PATH` for the gates. Cost: reverses the owner's R8
  ruling; the tag names go1.27.4, which has four called standard-library
  advisories at test time, and R7's first outcome returns.

**R29, a fresh clone lacks `v0.1.0`'s git-ignored generator output (~~open,~~
record pass 2).**

*Ruled 2026-12-19, verbatim: "Backport 494cf94's fix (Recommended)": option
(a): `494cf94`'s `.gitignore` exception plus the tracked
`protocol/coverage.json` (its hash matches `v0.1.0`'s manifest), with no Go code
changes. Row R29 names the check and its plant.*

* (a) *Recommended:* carry `494cf94`'s fix for it, by hand: the two
  `.gitignore` lines (`!/protocol/coverage.json` and its comment) and the
  tracked `protocol/coverage.json` (blob `ba81cd7`, whose SHA-256 is the value
  `v0.1.0`'s manifest names); `494cf94`'s other 24 files, the CI contract, stay
  out. Fresh clones then pass the generator ownership tests on all three hosts,
  as `main`'s did from `494cf94`. Cost: two more files beyond the ruling's
  "v0.1.0 plus 53010eb" and the pin move (R1 widens); a 7,389-line file on the
  tag; it changes no Go code and no module content consumers build.
* (b) Leave the tree as `v0.1.0` had it; in each scratch clone, before R9,
  write the untracked `protocol/coverage.json` from blob `ba81cd7` and check its
  SHA-256 against the manifest. Cost: the gates qualify a clone state that a
  fresh clone of the tag lacks; every later gate run repeats the step; close to
  a workaround, since it supplies an input the tagged tree does not carry.
* (c) Run the generator module's gates on this macOS machine only, in the
  live clone's prepared state as 0016's owner ruling routed heavy goals; the
  Linux machine and the Windows laptop run the root and fleet modules. Cost:
  the generator module is not gated on two of the three hosts; the gates read
  untracked state from a clone the 0024 stream is using.

**R34, Linux `TestEraClientLegacyHTTP` (~~open,~~ record pass 4).**

*Closed 2026-12-20 (record pass 5): the owner ruled "Switch to v0.2.0
(Recommended)", which is option (c) below. Row R34.*

A legacy POST's SSE stream that ends after its response fails the session, so
`Close` reports "connection terminated" (0016 FA38). It passed on this macOS
machine and the Windows laptop; on the Linux machine it failed in pass 2 and
in 0016's GitHub run 3.

* (a) *Recommended:* backport the FA37 and FA38 chain from `main`, `0eacc8d`,
  `5856e12` and `6927f9b`, each adapted as R24 and R30 are (CI files out), as
  a sixth to eighth commit before the `CHANGELOG.md` entry; the entry gains
  their user-visible items. A merge-tree of the range onto `b131699` conflicts
  only in CI files, scripts, records, the inventory and `CHANGELOG.md`; every
  Go file merges. Cost: the range is 45 files, +3689 −94 (it includes
  `7eb634a`'s fixture prefetch and A13 child budget); legacy HTTP clients see
  real behaviour changes (GET stream reopen with backoff, per-call failure
  scoping, cancel notices, a cancelled call no longer ends the session); one
  more record pass and a fourth build pass, itself a deviation. duckduckgo is a
  stdio server and sees none of it in production.
* (b) Hand-port FA38 alone onto `v0.1.0`'s `frameReader` (the `request` and
  `complete` branch of `5856e12`'s `stream.go` and its request-ID plumbing)
  with `TestClientLegacyPostStreamEndsAfterResponse`. Cost: code that never
  existed on `main` in that form, written against fields `0eacc8d` added; its
  own review, plants and race runs; the smallest product change of the three.
* (c) Drop `v0.1.1` and publish the ping fix in `v0.2.0`, which carries FA38.
  Cost: the gateway keeps restarting duckduckgo until `v0.2.0`; the `v0.1.1`
  records and builds become history.

**R35, Windows `test_make_tasks.py` home-directory errors (~~open,~~ record pass
4).**

*Closed 2026-12-20 (record pass 5) by the same ruling, option (c) below; the
defect itself stays on `main` with no record owning its fix yet. Row R35.*

The tests clear `os.environ`; `make_tasks.main` then calls `Path.home()`,
which windows cannot answer without `USERPROFILE`. `main` has the same defect.

* (a) *Recommended:* fix it on `main` first, through `main`'s own record (the
  tests keep the platform's home variables in their cleared environment, or
  `make_tasks` resolves the runner without `Path.home()`), then backport that
  commit here as one more commit before the `CHANGELOG.md` entry. Cost: a
  change on `main` during the 0024 and 0025 stream; one more backport commit;
  `v0.1.1` stays a subset of `main`.
* (b) A test-only fix commit on this line now, with the same fix on `main` as a
  ledger follow-up. Cost: the tag carries a change `main` lacks until the
  follow-up lands; no wait on `main`.
* (c) Drop `v0.1.1` and fix it in `v0.2.0`'s stream, which meets the same
  failure on the Windows laptop. Cost: as R34 (c).

**R36, npm 12.2.3 on this macOS machine (~~open,~~ record pass 4).**

*Closed 2026-12-20 (record pass 5): `v0.1.1` is withdrawn, and the owner ruled,
verbatim, "Move the pin to npm 12.2.3", option (c) below on `main` only. The
pin move is
[0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md).
Row R36.*

`v0.1.0`'s setup requires `npm --version` to print exactly 11.20.0, and the
conformance build runs `npm` by name. The global npm on this machine was
replaced with 12.2.3 on the morning of 2026-12-20. `main` has the same pin, so
there is no later pin handling to backport, and a `npx npm@11.20.0` route
would need a gate change, because the gate never calls `npx` for npm.

* (a) *Recommended:* the owner restores this machine's npm to 11.20.0 (`npm
  install -g npm@11.20.0`), the version step 0 read on 2026-12-19. Cost: an
  owner host action; anything that wanted npm 12 on this machine goes back;
  `main`'s gates for the 0024 stream pass `setup.npm` again too.
* (b) For the macOS gate run only, install npm 11.20.0 under the scratch
  directory (`npm install --prefix <scratch> npm@11.20.0`) and put it first on
  `PATH`, so `setup.npm` and the conformance build use the pinned npm itself;
  nothing global changes. Cost: the macOS gate qualifies a `PATH` arrangement
  the host lacks, repeated on every run (R8's first option once proposed the
  same for go1.27.4).
* (c) Move the npm pin to 12.2.3 on `main` and on this line, as 0020 moved
  Go. Cost: `tools/versions.json` then differs from `9695072`, so R24-A needs an
  amendment; the Linux machine and the Windows laptop need npm 12.2.3; the
  conformance build under npm 12 is unverified.

### Amendment, 2026-12-20: the outbound half (record pass 6; proposed)

Owner ruling, 2026-12-20, verbatim: "Fix in v0.2.0 via a 0019 phase
(Recommended)". The option as put read: "Amend 0019 with a new phase: the
outbound clone keeps absent/null params absent, plus with-link tests
(UseMiddleware and Observation; absent, null and {}; legacy wire), seen red at
main first. It lands before 0024's joint Phase 5, so v0.2.0 carries it."

Why. S1 and S2 fixed the inbound half: `middlewareRequest` binds a legacy
`ping`'s absent or null params as a zero `p.JSONValue`
(`ownedOptionalMiddlewareRequest`, `mcp/middleware_bridge.go:23-38`), so the
request now passes `checkIngress` and reaches the chain. Phases 1 to 3 tested
only a server with no link installed (`mcp/ping_params_test.go` installs none).
When a link is installed and forwards the request through `next`, `ownedNext`
(`mcp/middleware_bridge.go:363-379`) rebuilds the go-sdk request from the
link's view with `cloneMiddlewareRequest(source, request.Parameters())`
(`:367`). The view's parameters are the synthesized zero value, which has no
encoding, so the clone fails and `ownedNext` returns `typed(ErrProtocol,
"middleware parameters", err)` (`:369`), on the wire `-32602`. The failing step
inside the clone is inferred (`json.Marshal` of a zero `p.JSONValue`, whose
`jsontext.Value` is empty, `protocol/owned.go:2284-2290`); the observed
behaviour below does not depend on it. mcp-server-duckduckgo installs
`orchestrator.Middleware()` with `UseMiddleware` when `orchestrator.Owned()`
(`internal/mcpserver/server.go:25-29`, `:26`) and serves `transport.IO`
(`cmd/mcp-server-duckduckgo/serve.go:132`), so `v0.2.0` as built at
`93a5d1f` would not end the gateway's restart loop.

#### Facts grounded at `93a5d1f` (2026-12-20, record pass 6)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| `ping` through links, legacy wire | no link: absent, null and `{}` params each answered `{}`. One `UseMiddleware` link, one `Observation`, or both: absent and null each answered `-32602` `mcp: protocol error: middleware parameters`; `{}` answered `{}`. The pass-through link records `next`'s error as `middleware parameters`. With both installed the error arises in the observation layer's `ownedNext`, the outermost `receivingMiddleware`, and the user link never runs | the coordinator's probe `<scratch>/gml0025-p0/head/mcp/zz_probe5_test.go`, log `<scratch>/gml0025-p0/coord-probe5.log`; this pass's probe `<scratch>/v020-rec2/tree/mcp/zz_rec2_probe_test.go`, log `<scratch>/v020-rec2/probe-optional.log` (single package, session host, `GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`, exit 0) |
| Which methods the inbound tolerance covers | `ping` only. `53010eb` adds one `case "ping"` calling `ownedOptionalMiddlewareRequest`; every other method keeps `ownedMiddlewareRequest` (`mcp/middleware_bridge.go:66-119`). `notifications/initialized` and `notifications/roots/list_changed` reach the `default` branch, which rejects absent or null params | `git show 53010eb -- mcp/middleware_bridge.go`; the file at `93a5d1f` |
| `notifications/initialized` and `notifications/roots/list_changed`, absent or null params, legacy wire | refused before any user link, with or without links installed: a `UseMiddleware` link never sees the notification; an `Observation` link sees it with `next` returning `mcp: protocol error: rejected before user middleware`. `{}` params reach every link with no error. Being notifications, nothing is sent back, and the session goes on: a `ping` after each is answered `{}` | `<scratch>/v020-rec2/probe-optional.log` |
| A dropped `notifications/initialized` | no observable effect on the session at `93a5d1f`: after absent, null, `{}` or no `notifications/initialized` at all, `tools/list` and `resources/list` get the same answer (`-32601`, no tool or resource capability declared). The library exposes no handler for either notification | `<scratch>/v020-rec2/tree/mcp/zz_rec2_probe2_test.go`, log `<scratch>/v020-rec2/probe-initialized.log`; no `InitializedHandler` or `RootsListChangedHandler` in `mcp/` |
| The Go value an absent param arrives as | for `ping`, `notifications/initialized` and `notifications/roots/list_changed`, `GetParams()` is a non-nil interface holding a typed-nil pointer (`*PingParams`, `*InitializedParams`, `*RootsListChangedParams`), which `paramsAbsent` (`:50-57`) recognises | 0025 PLAN, Phase 0 pass 1 (the H16/H18 types row) |
| Where the bridge is used | only on the server's receiving chain: `serverChain.wrap` (`mcp/middleware.go:42-57`) and `liveReceiving`'s observation wrap (`mcp/dispatch.go:160-162`). No client-side chain calls `receivingMiddleware` or `observationMiddleware` | `git grep` of both names in `mcp/` at `93a5d1f` |
| Modern sessions | the 2026-07-28 revision removes `ping` (S7) and the initialize handshake that carries `notifications/initialized` | S7; the vendored schema has no `Ping` definition (amendment of 2026-12-10) |

#### State table for the outbound half

Each row is decided (outcome, test, plant), out of scope (reason), or open.
Plants are applied on a scratch copy, never in the tree.

| ID | Condition | Outcome | Test | Plant |
| :--- | :--- | :--- | :--- | :--- |
| L1 | a link forwards, through `next`, a request whose inbound view was synthesized for absent or null params | **decided (owner ruling 2026-12-20, verbatim: "Fix in v0.2.0 via a 0019 phase (Recommended)")**: `ownedNext` does not re-clone a forwarded zero `p.JSONValue`. When the forwarded parameters are the zero value of their type, the request goes on to `next` with its params as received (absent stays absent, null stays null: a copy of the received go-sdk request, its `Params` untouched), never through `cloneMiddlewareRequest`. Every other forwarded value is cloned exactly as today. The test is on zero-ness, not on pointer identity, so a link that rebuilds the view with a fresh zero value forwards absent params too; a zero `p.JSONValue` has no encoding, so cloning it can only fail. *(Amended 2026-12-20, Phase 6 pass 2, from the code review: the missing case is a link that zeroes params that were received populated, for example `resources/subscribe` with `{uri:...}` or a `ping` with `_meta`. L1 as first built tested only the forwarded value, so such a request reached the handler with the original params, sharing the source's pointer, where it had failed closed with `middleware parameters`. "Absent stays absent" implies the fix: the shortcut needs the forwarded value zero and the received params absent (`paramsAbsent(source.GetParams())`, the helper the inbound path uses); a zero value forwarded over populated params takes the clone, which fails, and returns `ErrProtocol` `middleware parameters`. Test: `TestOwnedNextForwardsAbsentParams`, cases `zero-on-populated` for a populated `ping` and `resources/subscribe`; plant L1-absent-check-removed.)* | `TestLegacyPingThroughLinks` (L3); `TestOwnedNextForwardsAbsentParams` (L5) | L8 |
| L2 | which methods L1 covers | decided: every method whose inbound view binds through `ownedOptionalMiddlewareRequest`. At `93a5d1f` that is `ping` alone (facts). L1 is written on the forwarded value, not on the method name, so ~~a method added to the inbound tolerance later (L10) is covered without another change~~ *(amended 2026-12-20, L10 ruled (a))* the two notifications L18 adds are covered without another change to `ownedNext`; their cells are L19's | `TestLegacyPingThroughLinks`; for any method L10 adds, the same matrix | — |
| L3 | `ping` on the legacy wire through each link kind, by params shape | decided: link kinds none, one `UseMiddleware` link, one `Observation`, and both together, each × params absent, `null` and `{}`: twelve cells, each answered `{}`, and each installed pass-through link records `next` returning no error. At `93a5d1f` the six cells with a link and absent or null params are red (`-32602` `mcp: protocol error: middleware parameters`), seen by the PLAN's Phase 6 step 2 before any edit; the three no-link cells and the three `{}` cells are green before and after (characterization). A failure line names its cell and the test goes on. *(Added 2026-12-20, L10:* with L17's four cells this is `ping`'s sixteen; the two notifications' thirty-two are L19's, so the phase's matrix is 48 cells, method × link kind × params shape.)* | `TestLegacyPingThroughLinks` (new, `mcp/ping_params_test.go`, the raw-frame helper of S1 to S4) | L8 |
| L4 | `Observation` installed alone, no user link | decided: named on its own, because `Observation` alone triggers the refusal (the observation layer wraps the chain in its own `receivingMiddleware`, `mcp/middleware_bridge.go:396-422`), so a server with only telemetry installed is broken too. L3's `Observation` cells are this row; a failure there names `observation` | `TestLegacyPingThroughLinks` cells `observation/absent`, `observation/null`, `observation/empty` | L8 |
| L5 | a link forwards a value it set itself: a non-zero `p.JSONValue` on a param-less `ping`, and the received `{}` on a `ping` with `{}` | decided: unchanged; the value is cloned and reaches `next` as the link set it. L1 applies to the zero value only | `TestOwnedNextForwardsAbsentParams` (new, in-package, `mcp/ping_params_test.go`: `receivingMiddleware` driven directly with a recording final handler; cases `zero-forwarded` (the final handler's request has nil `Params`), `value-forwarded` (it holds the link's value), `empty-object-forwarded`) | L9 |
| L6 | `ping` on a modern-negotiated session through a link | out of scope: S7. The 2026-07-28 revision removes `ping`; this phase does not touch that path | none | none |
| L7 | the client side (a client that receives a `ping` from a server) | out of scope: the bridge serves only the server's receiving chain (facts); no client path calls `ownedNext` | none | none |
| L8 | the fix reverted | decided: on a scratch copy of the Phase 6 tree with `ownedNext` re-cloning unconditionally (L1's branch removed), L3's six link × absent/null cells (and L17's four) fail with `middleware parameters` and `TestOwnedNextForwardsAbsentParams` fails on `zero-forwarded`; the other cells stay green. *(Amended 2026-12-20, L10:* L19's twenty link × absent/null notification cells fail too: each link's recorded `next` error is `middleware parameters`; L19's twelve other cells stay green.)* | — | **Plant L8** |
| L9 | L1 widened to every forwarded value | decided: on a scratch copy with `ownedNext` forwarding the received request whatever the link forwards, `TestOwnedNextForwardsAbsentParams` fails on `value-forwarded` (the link's value is lost). This is S6's role for the outbound side: the tolerance must not spread | — | **Plant L9** |
| L10 | `notifications/initialized` and `notifications/roots/list_changed` with absent or null params, legacy wire, with or without links | ~~**open** (question L10 below).~~ **decided (owner ruling 2026-12-20, verbatim: "Cover both in Phase 6 (Recommended)"; question L10's option (a)).** At `93a5d1f` both are refused before any user link (facts); the brief for pass 6 listed them as covered by the inbound fix, and they are not. No reply is lost and the session is unaffected; an `Observation` link records a rejection for each such notification, and a user link never sees it. The legacy schemas make both notifications' params optional, as for `ping`. Both get the same absent or null handling as `ping` (L18), in this phase, and the matrix grows from 16 to 48 cells (L19): `v0.2.0` then logs no false rejection. The rejected options were (b) out of scope with a ledger follow-up, and (c) `notifications/initialized` only | L18, L19 | L8, L18-A, L18-B |
| L11 | the `CHANGELOG.md` | decided (writer, for the owner's confirmation at acceptance): no edit by this phase. 0024's Phase 4 writes the `[0.2.0]` Fixed item for 0019's tolerance (0024 V31); this phase lands before 0024's Phase 5, so the item is true of the tagged commit with or without links. The item is read back at 0024's Phase 5. *Added 2026-12-20, L10:* the two notifications' false rejections were never a lost reply (facts), so 0024 V31's item needs no new line for them; the read-back at Phase 5 confirms the item's wording does not claim less than `ping`, `notifications/initialized` and `notifications/roots/list_changed` with absent or null params, and a wording gap is 0024's to amend, not this phase's | `git diff <parent> <this commit> -- CHANGELOG.md` empty; 0024 V31's read-back | — |
| L12 | where this phase lands against 0024, 0025 and 0027 | decided (the ruling's "It lands before 0024's joint Phase 5"): its own commit on `main`, built and staged under this PLAN's Phase 6 and committed by the owner, after 0024's Phase 4 commit and before 0025's Phase 1. It is a prerequisite of 0024's Phase 5 (0025's Phase 4), and of 0025's Phase 1: 0025 H06's `params-absent` case is a legacy `ping` with no params on a server with layers installed, which is refused until L1 lands. Order for `v0.2.0`: 0024 Phase 4, this phase, 0025 Phases 1 to 3, the 0027 pin commit, then the joint Phase 5 and Phases 6 to 8 (0024's PLAN, Prerequisites) | `git merge-base --is-ancestor <this commit> <0024 Phase 5 candidate>` exits 0; `git merge-base --is-ancestor <0024 Phase 4 commit> <this commit>` exits 0 | — |
| L13 | 0024 V35's and 0025 H31's scope check meets this phase's commit | ~~**open** (question L13 below).~~ **decided (owner ruling 2026-12-20, verbatim: "Skip it by SHA, like the pin commit (Recommended)"; question L13's option (a)).** Its paths (`mcp/middleware_bridge.go`, `mcp/ping_params_test.go`) are in neither Scope list; `tools/test-inventory.json` is in both. With Q this phase's commit and P the 0027 pin commit (landing order: 0024 Phase 4, Q, 0025 Phases 1 to 3, P, the candidate; L12): the check skips Q by SHA as it skips P. `git diff --name-only 23c8bca Q^`, `git diff --name-only Q P^` and `git diff --name-only P <candidate>` must each name only files in the union of 0024's and 0025's Scope lists (`CLAUDE.md` left out, 0024 D3); `git diff --name-only Q^ Q` must equal this phase's Scope plus this pair and `docs/README.md` (the PLAN's step 9 list); `git diff --name-only P^ P` must equal 0027's list; and `git merge-base --is-ancestor Q P` exits 0. 0024 V35 (and its PLAN's Phase 5 step 2) and 0025 H31 (and its PLAN's Phase 4 step 2) carry the amended check, dated 2026-12-20. The rejected options were (b) adding the two source files to 0024's Scope, and (c) landing the phase inside the joint candidate. 0024's Phase 5 no longer waits on this row | 0024 Phase 5 step 2 as amended | 0024's plant P60 (the ranges Q and P skip, with Q left out of the skip, report this phase's two source paths as outside Scope; a path added in the range after Q is reported; one extra path in Q's own list is reported as unequal) |
| L14 | the new tests start goroutines (pipes and a live session) | decided (program rule): `GOMAXPROCS=2 go test -race -count=50 -run 'TestLegacyPingThroughLinks\|TestLegacyNotificationThroughLinks\|TestOwnedNextForwardsAbsentParams' ./mcp/` *(amended 2026-12-20, L10: the third test is L19's)* on this macOS machine through `run-heavy` and on the Linux machine through `run-on-host --need linux --no-wsl --race`, one at a time; exit 0, no `FAIL` line | the two logs | — |
| L15 | the new tests in the inventory | decided (0024 V37's convention): ~~both tests are~~ *(amended 2026-12-20, L10: all three tests, `TestLegacyPingThroughLinks`, `TestLegacyNotificationThroughLinks` and `TestOwnedNextForwardsAbsentParams`, are)* added to `tools/test-inventory.json` under `runtime`, after 0024's Phases 2 and 3 entries and before 0025's Phase 2 entries (the shared file's landing order); `make inventory-check` exits 0 | `make inventory-check` | a scratch inventory naming `TestLegacyPingThroughLinksX`: the test leaf fails naming it |
| L16 | this phase's gates before staging | decided: `go test -count=1 ./mcp` on the session host; `make pre-add-check` (gofmt, vet, test and golangci-lint over the three modules), `make inventory-check`, `make check-records` and `make markdownlint` on this macOS machine (`make_tasks.py` queues heavy goals through `run-heavy` itself); exit 0 each and no `FAIL` line. The three-host certification is 0024's joint Phase 6 preflight | the logs, exit statuses captured before any filter | L8, L9 |
| L17 | an `Authorize` or `Admission` link installed (added by this pass's missing-case review) | decided (writer, for the owner's confirmation at acceptance): both are wrapped by the same `receivingMiddleware` as user links (`mcp/middleware.go:45-50`), so the refusal reaches them and L1 fixes them with no further change. That they are red at `93a5d1f` is inferred from the shared path, not observed; the PLAN's Phase 6 step 2 observes it. L3's matrix gains the cells `authorize/absent`, `authorize/null`, `admission/absent` and `admission/null` (each a pass-through link), red before and green after | `TestLegacyPingThroughLinks` cells `authorize/*`, `admission/*` | L8 |
| L18 | the inbound binding of `notifications/initialized` and `notifications/roots/list_changed` (L10's fix) | decided (owner ruling on L10, 2026-12-20, verbatim: "Cover both in Phase 6 (Recommended)"): `middlewareRequest` gains one case for each beside `case "ping"`, calling `ownedOptionalMiddlewareRequest`, so an absent or null `params` (a typed-nil `*InitializedParams` or `*RootsListChangedParams`, which `paramsAbsent` recognises; facts) binds as a zero `p.JSONValue` and passes `checkIngress` to the chain, where L1 forwards it. `{}` and a populated `params` bind as today. S6 is unchanged in kind and its tolerated set grows from one method to three: every other method, and every other notification, keeps `ownedMiddlewareRequest` and its refusal of absent params. No exported change, no file beyond the phase's Scope | `TestMiddlewareRequestAbsentParams` (S6's function test, amended: the three methods accept absent and null and `{}`; the other methods named at step 1 still return the `middleware parameters` error); `TestLegacyNotificationThroughLinks` (L19) | **Plant L18-A:** both new cases removed: L19's twenty link × absent/null cells fail with the link not invoked (`use`, `authorize`, `admission`) or `next` returning `rejected before user middleware` (`observation`, `both`), and S6's function test fails on the two notifications. **Plant L18-B:** only the `notifications/roots/list_changed` case removed: L19's ten `roots` link × absent/null cells fail and the ten `initialized` cells pass (each method is pinned on its own). **Plant S6-wide** (S6's plant, re-run): the tolerance applied to the whole `default` branch: the function test fails on the unlisted methods |
| L19 | the notification cells of the matrix (L10: 48 cells in all) | decided: `TestLegacyNotificationThroughLinks` (new, `mcp/ping_params_test.go`, the raw-frame helper of S1 to S4): for each of the two notifications, link kinds `none`, `use`, `observation` and `both` × params `absent`, `null` and `empty`, plus (L17) `authorize` and `admission` × `absent` and `null`: sixteen cells each, thirty-two in all, so the phase's matrix is `ping`'s sixteen (L3, L17) plus these, **48 cells**, method × link kind × params shape. A notification gets no reply: each cell sends the frame after a legacy `initialize`, then a `ping` with an `id`, and expects the `ping` answered `{"result":{}}` (the session survived) and every installed link invoked exactly once for the notification with `next` returning no error. The records are read after the session is closed and waited for, through a guarded record; no sleep and no deadline decides. At `93a5d1f` the twenty cells `use\|observation\|both\|authorize\|admission` × `absent\|null` are red: a `use`, `authorize` or `admission` link is never invoked, and an `observation` link records `mcp: protocol error: rejected before user middleware` (facts; for `authorize` and `admission` this is inferred from the shared path and observed at step 2, and any other result stops the phase for the owner). The twelve other cells (`none` × three shapes, `empty` × `use`, `observation`, `both`, for each method) are green before and after (characterization, as for `ping`'s six). Of the 48 cells, 30 are red at `93a5d1f` and 18 are characterization. A failure line names its cell (`<method>/<link kind>/<params shape>`) and the test goes on | `TestLegacyNotificationThroughLinks` | L8 (the twenty cells), L18-A, L18-B |
| L20 | other methods and notifications near the tolerance | decided: unchanged. A method outside the three keeps `ownedMiddlewareRequest`; `notifications/cancelled`, `notifications/progress` and the other notifications are not touched. S6's function test names its refused methods at step 1, each chosen from methods observed to reject absent params at `93a5d1f`, so the list is evidence, not a guess. `notifications/initialized` and `notifications/roots/list_changed` on a modern-negotiated session are out of scope under S7 (the 2026-07-28 revision removes the initialize handshake) | `TestMiddlewareRequestAbsentParams` | S6-wide |

**Scope of the phase (L1 to L20).** `mcp/middleware_bridge.go` (`ownedNext`
in `receivingMiddleware`, and a helper for the zero test if one is needed;
*amended 2026-12-20, L10 ruled (a):* and the two `case` lines of L18 in
`middlewareRequest`; nothing else in the file), `mcp/ping_params_test.go` (the
~~two~~ three new tests, and S6's function test amended), `tools/test-inventory.json` (L15), this pair, and its rows in
`docs/README.md`. Out: every other file; ~~any change to the inbound tolerance
until L10 is ruled~~ any change to the inbound tolerance beyond L18; the
`CHANGELOG.md` (L11). *Amended 2026-12-20:* ruling L10 adds no file to the
Scope; it adds code to a file already named, and one test to a file already
named.

**Verification of rows L1 to L20 (added 2026-12-20, Phase 6 pass 1).** Tested:
L1 to L5 and L17 to L19 by the 48-cell matrix and `TestOwnedNextForwardsAbsentParams`
(30 cells and `zero-forwarded` red before the fix, 18 cells and two cases
characterization, all green after); L10 and L18 also by `TestMiddlewareRequestAbsentParams`;
L8, L9 and L18's plants caught (see the plan's execution record, Phase 6 pass 1);
L14 by the two `-race -count=50` runs; L15 by `make inventory-check` and its plant;
L16 by the gates; L20 by `TestMiddlewareRequestAbsentParams`. L6 and L7 are
recorded out of scope; L11 (no `CHANGELOG.md` edit), L12 (commit order) and L13
(0024's Phase 5 step 2 and plant P60) have no code of their own.

#### Open questions for the owner (record pass 6)

Both are ruled (record pass 7); each list is kept as it was put.

**L10, two legacy notifications the inbound fix never covered.**

*Ruled 2026-12-20, verbatim: "Cover both in Phase 6 (Recommended)": option (a).
Rows L10, L18 to L20.*

* (a) *Recommended:* cover them in this phase. Add
  `notifications/initialized` and `notifications/roots/list_changed` to the
  optional-params case beside `ping`, and run L3's matrix for both (the link
  records `next`'s error, since a notification gets no reply). S6's function
  test and plant keep the tolerance from spreading to the rest of the
  `default` branch. Cost: two more methods in the tolerance; the matrix of L3
  and L17 grows from 16 to 48 cells; no exported change.
* (b) Out of scope here, recorded with its evidence, and a ledger follow-up for
  a later record. Cost: an `Observation` link keeps recording a rejection for
  every such notification from a legacy client, and a user link never sees
  them, in `v0.2.0`.
* (c) Cover `notifications/initialized` only, which every legacy client sends
  once per session; leave `notifications/roots/list_changed` as in (b). Cost:
  the same asymmetry for the rarer notification.

**L13, 0024's scope check and this phase's commit.**

*Ruled 2026-12-20, verbatim: "Skip it by SHA, like the pin commit
(Recommended)": option (a). Row L13; 0024 V35 and 0025 H31 amended.*

* (a) *Recommended:* treat it as the owner ruled 0027 N13 for the pin commit:
  the check skips this commit by SHA too. The names of each range between
  `23c8bca`, this commit, the 0027 pin commit and the candidate, taken with
  either commit excluded, must lie in the union of both Scope lists, and this
  commit's own name list must equal the phase's Scope above. Cost: a third
  range in 0024 V35's and 0025 H31's check text, amended with the pair.
* (b) Add the phase's two source files to 0024's PLAN Scope by a dated note.
  Cost: V35 then allows a 0024 build edit to `mcp/middleware_bridge.go` and
  `mcp/ping_params_test.go`, which 0024 never needed.
* (c) Land the phase inside the joint candidate commit (0024's Phase 5).
  Cost: the release commit carries a behaviour fix written under another
  record, and 0025 H06's `params-absent` case stays red through 0025's
  Phases 1 to 3.

*Annotated 2026-12-20 (owner ruling O4 of [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md), row V28, verbatim: "Let 0019's built rows ship (Recommended)"):* `v0.2.0` tags `main` as it stands, so this record's built change (`53010eb`, rows S1 to S4 and S6) ships in it with S5 still open (moved to 0026). The `[0.2.0]` CHANGELOG entry lists the tolerance under Fixed, in wording that covers `ping`, `notifications/initialized` and `notifications/roots/list_changed` with absent or null params (L10, L11); the Phase 6 commit of this pair makes that wording true. The decision above stands as written.

## Consequences

* Good, because a stock legacy client's health ping succeeds against a server
  built on this library, which ends the restart loop it caused in the gateway.
* Good, because the change is one case and one helper in one file, with the
  generated and protocol packages untouched.
* Bad, because tolerating absent params for `ping` is a deliberate asymmetry
  with the rest of the `default` branch; the helper is named for it and S6 pins
  that it does not spread.
* Bad, because consumers only benefit after a release containing the fix and a
  rebuild against it; ~~tagging and the consumer bump are separate acts that this
  record does not authorise (see the plan's scope)~~ *amended 2026-12-19:* the
  owner ruled a `v0.1.1` tag (rows ~~R1 to R23~~ *R1 to R29, corrected 2026-12-19,
text-only fix pass*, the plan's Phase 5), still cut only
  on the owner's word; the consumer bump stays duckduckgo's record. *(Amended
  2026-12-20, record pass 5: `v0.1.1` is withdrawn; the release is `v0.2.0`,
  0024 V28.)*
* Good, because `v0.1.1` publishes the fix days before `v0.2.0`, with no other
  change from `v0.1.0` (R1, R2, R7). *Amended 2026-12-19, record pass 2:* and
  with 0020's Go 1.27.5 pin move (R8, R24), and no exported API change (R2).
* ~~Bad, because `v0.1.1` keeps `v0.1.0`'s `go 1.27.0` floor and `toolchain
  go1.27.4` (R7), and lacks the transport fixes on `main`; a consumer on a Go
  below 1.27.5 still builds with the four standard-library advisories. The
  fleet's one consumer says `go 1.27.5`.~~ *Amended 2026-12-19, record pass 2
  (R8's ruling):* Good, because the tag names no vulnerable toolchain and its
  own gates run on the hosts' go1.27.5.
* Bad, because `v0.1.1` lacks the transport fixes on `main` (R20), and its
  `go 1.27.5` floor raises a consumer's `go` line when it upgrades (R28).
* Bad, because the commit set is no longer a pure cherry-pick of one commit:
  the pin move needs adapting to `v0.1.0` (R24), and the fresh-clone generator
  state may need one more file (R29). *Amended 2026-12-19, record pass 3:* both
  are ruled: one adapted commit of 21 paths (R24) and `494cf94`'s two paths
  (R29), ~~four commits in all (R1)~~ *five commits in all since record pass 4
  (R1, R30)*.
* *Added 2026-12-20, record pass 4:* Good, because `v0.1.1` also carries
  `3252e76`'s fix: an operation that received its response keeps its result
  after a later transport failure, with no exported declaration changed (R2,
  R30).
* *Added 2026-12-20, record pass 4:* Bad, because commit (4) is again an
  adapted backport, not a pure cherry-pick (R30 names five adaptations), and
  `scripts/gate_common.py` keeps `3252e76`'s comment naming CI files that are
  not on this line and a `RACE_TIMEOUTS` with no caller.
* *Added 2026-12-20, record pass 4:* Bad, because three failures and one host
  difference remain open (R34 to R36), so the record is `proposed` again and a
  third build pass waits for their rulings. *(Amended 2026-12-20, record pass 5:
  closed by the withdrawal of `v0.1.1`; see the next two items.)*
* *Added 2026-12-20, record pass 5 (owner ruling "Switch to v0.2.0
  (Recommended)"):* Good, because the ping fix ships in one release, `v0.2.0`,
  with every fix the patch line would have had to carry back, and the
  repository keeps one line, `main`, with no hand-adapted backports.
* *Added 2026-12-20, record pass 5:* Bad, because the gateway keeps restarting
  mcp-server-duckduckgo until `v0.2.0` is tagged and that server's Phase 2 is
  installed, about a day, and the `v0.1.1` records and build passes are now
  history only.
* ~~Bad, because the repository gains a second release line with no backport
  process (0024 option C's objection); R16 keeps it to patch tags on demand.~~
  *Amended 2026-12-19 (R6, "Tag only (Recommended)"):* Neutral, because no
  second line is pushed: `origin` gains one tag, and a branch is cut from it
  only if a `v0.1.2` is ever needed (R16).
* ~~Neutral, because S5 is ruled (b) but its feasibility is unchecked. Phase 4
  starts with a read-only check of the stdio read path; if it cannot reply, the
  row reopens before any code. Until S5 is done this record stays `proposed`.~~
  *Amended 2026-12-19 (R19):* S5 is now
  [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md);
  this record no longer waits for it.
* Bad, because S2 accepts `"params": null`, which the upstream schema does not
  allow. It is the lenient choice; the owner ruled to accept it.
* *Added 2026-12-20, record pass 6:* Bad, because the first build tested the
  inbound half only: with any link installed, `UseMiddleware` or `Observation`,
  the tolerance of S1 and S2 did not reach the handler, and `main` at
  `93a5d1f` still refuses the stock client's ping on such a server. L1 to L17
  close it before `v0.2.0` (owner ruling "Fix in v0.2.0 via a 0019 phase
  (Recommended)").
* *Added 2026-12-20, record pass 6:* Good, because L1 keys on the forwarded
  value rather than the method, so every method in the inbound tolerance, now
  or after L10, forwards absent params through any number of links; L9's plant
  keeps it from swallowing a value a link set.
* *Added 2026-12-20, record pass 7 (owner ruling "Cover both in Phase 6
  (Recommended)"):* Good, because `notifications/initialized` and
  `notifications/roots/list_changed` with absent or null params reach every link
  and `Observation` records no false rejection for them in `v0.2.0` (L18, L19).
* *Added 2026-12-20, record pass 7:* Bad, because the tolerated set of S6
  grows from one method to three, a wider asymmetry with the rest of the
  `default` branch; L18's plants and S6's function test pin each method
  separately.
* *Added 2026-12-20, record pass 7 (owner ruling "Skip it by SHA, like the pin
  commit (Recommended)"):* Neutral, because 0024 V35's and 0025 H31's check
  gains a third range and a second skipped commit (L13); the check stays exact
  because each skipped commit's own name list must equal its record's list.

*Amendment accepted 2026-12-19 (owner: "Accept both; start v0.1.1 (Recommended)"): R1 to R29, 28 decided, R18 out of scope, 0 open; S5 moved to 0026.*

*Status returned to `proposed` 2026-12-20, record pass 4: the owner's ruling "Backport all of 3252e76" adds R30 to R33 (decided) and re-decides R1 and R10 and R2's check; R34, R35 and R36 are open. R1 to R36: 32 decided, R18 out of scope, 3 open. The record is accepted again only by the owner, after those three are ruled.*

*Accepted again 2026-12-20, record pass 5, on the owner's ruling "Switch to v0.2.0 (Recommended)": `v0.1.1` is withdrawn and Phase 5 stops at pass 2; R1 to R33 superseded, R34 to R36 closed (R36 by the ruling "Move the pin to npm 12.2.3", carried by 0027); S1 to S4 and S6 decided and built, S7 and S8 out of scope, S5 moved to 0026; 0 open. The ping fix ships in `v0.2.0` (0024 V28).*

*Status returned to `proposed` 2026-12-20, record pass 6: the owner's ruling "Fix in v0.2.0 via a 0019 phase (Recommended)" adds L1 to L17 and the PLAN's Phase 6. L1 to L5, L8, L9, L11, L12 and L14 to L17 are decided, L6 and L7 out of scope, L10 and L13 open. S1 to S4 and S6 stand. The record is accepted again only by the owner, after L10 and L13 are ruled.*

*2026-12-20, record pass 7: L10 and L13 ruled (owner, verbatim: "Cover both in Phase 6 (Recommended)"; "Skip it by SHA, like the pin commit (Recommended)"). L18 to L20 added. L1 to L5 and L8 to L20 decided, L6 and L7 out of scope, 0 open. The record stays `proposed` and awaits the owner's acceptance; this pass does not accept it.*

*Accepted 2026-12-20 (owner: "Accept 0019; build v0.2.0 in order (Recommended)"), at record pass 7: 0 open rows (L6 and L7 out of scope). Phase 6 builds in the v0.2.0 order the 0024 PLAN lists.*
