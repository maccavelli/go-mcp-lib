---
status: accepted
date: 2026-12-19
decision-makers: repository owner
consulted: "this repository at 2773211 and at the v0.1.0 tag; the live logs of the mcp-server-magictools gateway of 2026-12-10; a scratch copy of both trees (nothing written to either); record pass of 2026-12-19 for the v0.1.1 patch release: this repository at 5fe2224 and at v0.1.0, a scratch git-archive copy of the cherry-pick of 53010eb onto v0.1.0, the Go module proxy (read only), the GitHub API for releases, rulesets and immutable releases (read only), mcp-server-magictools tag fleet/v0.2.0, mcp-server-duckduckgo go.mod; record pass 2 of 2026-12-19: two scratch clones of this repository (v0.1.0 with 53010eb and 9695072 cherry-picked without commit; plain v0.1.0), the 0020 pair and commits, 0016's PLAN at v0.1.0"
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
| S6 | a method other than `ping` with absent params | decided: unchanged (`logging/setLevel` stays `-32600 missing required "params"`; an unknown method stays `-32601`) | `TestAuxiliaryMethodsKeepRejectingAbsentParams` (wire) and `TestMiddlewareRequestAbsentParams` (function; **amended 2026-12-10:** the wire test alone cannot catch a widened tolerance, because the methods that reach the default branch are rejected by an earlier layer when their params are absent) | apply the tolerance to the whole `default` branch (caught by the function test only) |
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

#### State table for the patch release

Each row is decided (outcome and the check that pins it), out of scope
(reason), or open. Plants are applied on a scratch copy, never in a tree.

| ID | Condition | Outcome | Check | Plant |
| :--- | :--- | :--- | :--- | :--- |
| R1 | what `v0.1.1` contains | decided (owner ruling 2026-12-19): ~~`v0.1.0` (`e63626a`) plus `53010eb`, cherry-picked; no other commit of `main`.~~ The `docs/README.md` conflict keeps the `v0.1.0` side and adds only the two 0019 rows (the 0018 report is not on the branch). ~~R10 may add `CHANGELOG.md`; nothing else~~ *Re-decided 2026-12-19, record pass 2 (R8's ruling, verbatim: "Backport the 1.27.5 pin move (Recommended)"; R10's default):* `v0.1.0` (`e63626a`) plus, in this order: `53010eb`, cherry-picked; 0020's pin move from `9695072`, ~~in the form R24 decides (open)~~ in the form R24 decided; the `[0.1.1]` `CHANGELOG.md` entry (R10). No other commit of `main`, and `69a9b9c` is not taken. *Pass 3, 2026-12-19 (R24 and R29 ruled):* the commit order is fixed at four commits: (1) `53010eb`; (2) the one adapted backport of `9695072` (R24's 21 paths); (3) `494cf94`'s fix, `.gitignore` and `protocol/coverage.json` only (R29); (4) the `[0.1.1]` `CHANGELOG.md` entry (R10), last because its date is the committer date of the tagged commit. The order is required by evidence only at step (4); steps (2) and (3) touch disjoint paths and the manifest's `coverage.json` hash is the same at `v0.1.0` and at `9695072`, so either order passes the same checks, and this one keeps the pin move next to its source | `git diff --name-only v0.1.0 <tip>` names exactly the five files of `53010eb`, R24's list for the pin move, R29's two paths (`.gitignore`, `protocol/coverage.json`) and `CHANGELOG.md`; `git diff v0.1.0 <tip> -- mcp/` equals `git diff 53010eb^ 53010eb -- mcp/`; the execution record maps each new commit to its source commit (`53010eb`, `9695072`, `494cf94` *(`494cf94` added 2026-12-19, text-only fix pass: the third commit is `494cf94`'s two paths, R29)*) | in a scratch clone also cherry-pick `2773211`; the name check fails |
| R2 | exported API of the root module | decided: no exported declaration of `mcp`, `protocol`, `transport` or `codec` is added, removed or changed against `v0.1.0` | `go doc -all` of each package at `v0.1.0` and at the tip, compared: identical | add an exported function on a scratch copy; the comparison differs |
| R3 | the ping rows on the branch | decided: S1, S2 and S6's function test fail at `v0.1.0` and pass at the tip; S3, S4 and S6's wire test pass at both | the six tests on a scratch `v0.1.0` plus the test file (three fail) and at the tip (six pass); the Phase 3 plants re-run on a scratch copy of the tip | remove the `ping` case; widen the tolerance to the `default` branch (Phase 3's two plants) |
| R4 | the records on the branch | decided: this pair is carried as it stood at `53010eb` and is not amended on the branch; the pair on `main` is the authority. `v0.1.0`'s record check and Markdown lint pass on the tip | `make check-records` and `make markdownlint` at the tip exit 0 | a broken link in a scratch copy: record check exit 1 (seen 2026-12-19) |
| R5 | where the branch is built | decided: in a scratch clone of the repository; the live clone's `HEAD` is never switched (the 0024 and 0025 stream works there) and `git worktree` is never used (branch gates). Pushes name the GitHub remote URL. Afterwards the live clone only fetches. *Amended 2026-12-19, record pass 2 (R6):* the commits are made on a detached `HEAD` at `v0.1.0` in that clone; no branch is created, locally or on `origin`. The clone is kept until R13 and R14 pass | the live clone's `git branch --show-current` (`main`) and `git status --porcelain` are the same before and after Phase 5; in the scratch clone `git branch --show-current` prints nothing and `git branch --list` lists only the clone's default branch | — |
| R6 | ~~the release branch's name~~ *amended:* how `v0.1.1` is carried on `origin` | ~~**open** (question R6 below). Whatever the name, it must not exist on `origin` before the push; if it does, the phase stops~~ **decided (owner ruling 2026-12-19, verbatim: "Tag only (Recommended)"; option (c) of question R6):** an annotated `v0.1.1` tag on the gated tip, built and gated in a scratch clone (R5, R9); `main` stays the only line; only the tag push needs the owner's word (R12). No release branch is pushed. If a `v0.1.2` is ever needed, a branch is cut from the tag then, through an amendment (R16). Neither route starts CI: `v0.1.0` has no `.github/` | before the push, `git ls-remote --tags origin refs/tags/v0.1.1` prints nothing (if it prints a line, the phase stops); after it, `git ls-remote --heads origin` lists `main` only, as before | **Plant R6 (added 2026-12-19, text-only fix pass):** a scratch bare repository standing in for `origin`, already holding `refs/tags/v0.1.1`: `git ls-remote --tags <scratch> refs/tags/v0.1.1` prints one line, so the gate "prints nothing" fails and the phase stops; and a second scratch bare repository holding `main` and a branch `release/v0.1`: `git ls-remote --heads <scratch>` lists two heads, so the gate "lists `main` only" fails |
| R7 | the `go`, `toolchain` and `golang.org/x/` lines | ~~decided (the ruling's "v0.1.0 plus 53010eb"): unchanged, `go 1.27.0`, `toolchain go1.27.4`, `x/text v0.14.0`, `x/sys v0.41.0`. No consumer is affected: the `toolchain` line is not inherited, the `go` line is a floor (duckduckgo and magictools' fleet say `go 1.27.5`), and minimal version selection keeps a consumer's higher `x/` versions. Reopened only if the owner picks R8 (c)~~ *Re-decided 2026-12-19, record pass 2 (owner ruling on R8, verbatim: "Backport the 1.27.5 pin move (Recommended)"):* the three modules say `go 1.27.5` with no `toolchain` line, as on `main` after 0020; `x/text v0.14.0` and `x/sys v0.41.0` are unchanged, `x/sys` and `uritemplate` move to direct requirements (0020's tidy), and no module version is raised. A consumer must be at `go 1.27.5` or above (R28); minimal version selection keeps its higher `x/` versions. The tag names no vulnerable toolchain | `git diff v0.1.0 <tip> -- go.mod go.sum cmd/mcpgen/go.mod fleet/go.mod tools/versions.json` equals `git diff 9695072^ 9695072 --` the same paths; `govulncheck ./...` at go1.27.5 on the tip exits 0 (the three uncalled findings of the facts table may remain) | raise `x/text` in a scratch `go.mod`; the diff check fails |
| R8 | the Go the branch's gates run under | ~~**open** (question R8 below). The branch's own gates require go1.27.4-built linters and, for `make setup`, go1.27.4 itself; the hosts run go1.27.5~~ **decided (owner ruling 2026-12-19, verbatim: "Backport the 1.27.5 pin move (Recommended)"; option (c) of question R8):** `v0.1.1` carries 0020's pin move, so its own gates name go1.27.5 and linters built with it, and they run on the hosts' go1.27.5. `make setup-network` in each scratch clone prepares golangci-lint `2.15.0` and Revive built with go1.27.5 inside the clone; nothing is installed on a host. How the move is carried onto `v0.1.0` is R24 | `go version` on each host prints go1.27.5 (Phase 5 step 0); `make setup-network` exits 0 in each clone; R9's logs | — |
| R9 | the gates before any push | decided: at the tip, under R8's answer, the repository's own targets as they exist at `v0.1.0`: `make pre-add-check` (gofmt, vet, test with inventory accounting and lint, for the three modules), `make check-records`, `make markdownlint`, on this macOS machine, the Linux machine and the Windows laptop in native Windows; never WSL. *Amended 2026-12-19, record pass 2 (R8):* the pin move changes the generator identity chain and the selftest fixtures, which `pre-add-check` does not run, so each host also runs `make setup-network` first, and `make generate-check` and `make gate-selftest`; this macOS machine also runs `python3 -B scripts/test_r5_review.py` and, if R24 carries it, `python3 -B scripts/test_refresh_generation_pins.py`, which no `v0.1.0` target runs. The fresh-clone `coverage.json` failure is R29; any other failure not caused by the backport is R27. `make_tasks.py` queues heavy goals through `run-heavy` itself, so on this macOS machine the target is not wrapped again; remote legs go through `run-on-host` (`--need linux --no-wsl --with-git`; `--need windows --with-git`). The six ping tests also run `-race -count=50` with `GOMAXPROCS=2` on this macOS machine and the Linux machine (`--race`). Pass: exit 0 and no line beginning `FAIL` in each log | the logs, exit statuses captured before any filter | the plants of R3 |
| R10 | the `CHANGELOG.md` entry | ~~**open** (question R10 below)~~ **decided 2026-12-19 as the coordinator's default, not an owner ruling** (option (a) of question R10, stated to the owner with no objection): the `v0.1.1` commit set holds one docs commit adding `## [0.1.1] - <committer date of the tagged commit>` above `## [0.1.0]`, with a Fixed item for the ping tolerance (S1, S2) and, with R8's ruling, a Changed item for the Go 1.27.5 floor of every module and the two requirements made direct (R7). No `[Unreleased]` section is added on this line. `main`'s `CHANGELOG.md` is not changed by Phase 5; 0024's `[0.2.0]` entry reconciles with `[0.1.1]` in 0024's own pass (R18) | the section read back; its date equals `git show -s --format=%cs <tip>`; `make markdownlint` exits 0 at the tip | a scratch `CHANGELOG.md` with another date: the date comparison reports the mismatch |
| R11 | the tag | decided: an annotated tag `v0.1.1` on the tip that passed R9, made in the scratch clone and pushed by the coordinator only on the owner's word in that turn; never moved or deleted after the push (the checksum database keeps its first content). No `fleet/*` tag (0024 V32). No GitHub Release is created; none is needed for the Go module | `git ls-remote --tags origin refs/tags/v0.1.1 'refs/tags/v0.1.1^{}'` prints two lines and the peeled SHA is the gated tip; `git cat-file -t v0.1.1` says `tag`; `gh release list` still empty | — |
| R12 | ~~the two pushes~~ *amended 2026-12-19 (R6):* the one push, the tag's | *Amended 2026-12-19, record pass 2 (R6, "Tag only (Recommended)"):* there is no branch push; only the tag push, and it needs the owner's word in that turn; no session grant covers it. As first written, with the branch push now void: decided: ~~the branch push and~~ the tag push ~~each need~~ needs the owner's word in that turn (CLAUDE.md, branch gates G6: the tag publishes a module version). Before asking, the global disclosure guard runs over the outgoing commits and the identifier scan of the tip finds no hostname, account name or real-machine path. A refused push (the name or tag already on `origin`) stops; no force | the guard's exit status; the push output | — |
| R13 | the tag is pushed but the proxy does not serve it yet | decided (0024 V34's form): in an empty scratch module with `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB` empty, `GOFLAGS=-mod=mod` and `GOWORK=off`: `go list -m github.com/maccavelli/go-mcp-lib@v0.1.1` prints exactly that; `go list -m -retracted -json` of it has no `Retracted`; `@v/v0.1.1.info` has `Origin.Ref` `refs/tags/v0.1.1` and `Origin.Hash` equal to the peeled SHA. A 404 or a cached not-found gets one bounded 300-second wait and one more read; stale twice stops for the owner. No `GOPROXY=direct`, `GONOSUMDB` or `GOFLAGS=-insecure` route | the reads | the same command at `v0.1.9` fails naming `v0.1.9` |
| R14 | the checksum database lags or disagrees | decided: `go mod download -json github.com/maccavelli/go-mcp-lib@v0.1.1` in that module exits 0 with `Sum` and `GoModSum`. A lag gets R13's one bounded wait; a verification error (`SECURITY ERROR`, `verifying module`) stops for the owner and the tag is not moved (R11) | the read | — |
| R15 | `@latest` | decided: names `v0.1.1` until `v0.2.0` is tagged, then `v0.2.0` (0024 V34 reads it then); neither is a defect | read once after R13 | — |
| R16 | `v0.1.1` is found defective after the push | decided: no tag deletion or move. A fix is a later patch tag ~~on the release branch~~ (`v0.1.2`) *(amended 2026-12-19, R6: on a branch cut from `v0.1.1` at that time, named then)*, and a retraction, if the owner rules one, is a `retract v0.1.1` directive in a later version's `go.mod`, each through an amendment and the owner's word. duckduckgo's selection skips a retracted version (its Q12) | — (rule) | — |
| R17 | `v0.2.0` is tagged before `v0.1.1` | decided (the ruling: duckduckgo "takes v0.1.1, and v0.2.0 comes later in its own pass"): Phase 5 still runs; Go orders `v0.1.1` below `v0.2.0`, so `@latest` stays `v0.2.0` | step 0 records the proxy's list | — |
| R18 | statements elsewhere that this release makes untrue | out of scope for this pass: 0016 FR40 ("0019's fix stays unpublished") and 0024 V28 and V31 (`v0.2.0` as the release that first carries the tolerance). 0024 gets a dated More Information note only; its rows and 0016 are annotated in their own passes (0024 V28 already plans the 0016 annotation) | 0024's note read back | — |
| R19 | building Phase 5 while S5 keeps this record `proposed` | ~~**open** (question R19 below): the global rules allow mutation only under an `accepted` MADR~~ **decided (owner ruling 2026-12-19, verbatim: "Move S5 to a new pair 0026 (Recommended)"; option (a) of question R19):** S5 and its design (S5a to S5g) move, with their IDs, test names and Phase 4, to [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md) and its PLAN; S5 is struck here with a pointer. 0024 V35's pause of "0019 Phase 4 (S5)" now names 0026, by a dated note there. This record then has ~~no open row but R24 and R29 (both found in record pass 2); once they are ruled~~ *no open row (R24 and R29, found in record pass 2, were ruled in pass 3)*; the owner can accept it, and Phase 5 runs only after that acceptance | this record's state tables read back: ~~no row open but R24 and R29~~ no row open; 0026's table carries S5 and S5a to S5g; `make check-records` exits 0 with the 0026 rows in `docs/README.md` | — |
| R20 | a `v0.1.0` test fails on a host for a reason fixed later on `main` (for example `3f66ba2`, `5856e12`, `0eacc8d`, `6927f9b`, `3252e76`) | decided: Phase 5 stops for the owner with the log. A backport widens R1 and needs an amendment and the owner's word | the gate logs | — |
| R21 | a gate log carries the golang/go#81238 crash signature (`exception dispatched below goroutine stack bottom` or `unsafe.Slice: len out of range`) | decided: stop for the owner; no re-run. The Windows laptop has no AMX (magictools `docs/reports/0051-REPORT-windows-runtime-crash-in-db-and-handler-tests.md`) | the logs read | — |
| R22 | a heavy run of the 0024 or 0025 stream on the same host | decided: one heavy run per host; `run-heavy` and `run-on-host` queue them; the coordinator never briefs two heavy runs onto one host at once | `run-heavy --status` before each run | — |
| R23 | a remote host cannot run `v0.1.0`'s heavy goals (no `run-heavy` for `make_tasks.py` and no queue ticket, no git work tree, or node 26.13.0 and npm 11.20.0 missing for `setup`) | decided: Phase 5 step 0 probes each host read-only; a missing item stops the phase before any build; nothing is installed on a host except what R8's answer names | the probe output | — |
| R24 | how 0020's pin move is carried onto `v0.1.0` (added 2026-12-19, record pass 2) | ~~**open** (question R24 below).~~ **decided (owner ruling 2026-12-19, verbatim: "One adapted backport commit (Recommended)"; option (a) of question R24, which read: "Drop the 10 CI files, keep v0.1.0's side of make_tasks.py (plus the selftest entry) and of probe_output_retention.py, and keep the rest. Cost: a hand-adapted commit; about 20 extra files on the tag.").** `9695072` does not cherry-pick cleanly onto `v0.1.0` plus `53010eb` (facts, record pass 2): ten conflicts on CI files `v0.1.0` lacks, two content conflicts (`CHANGELOG.md`, `scripts/make_tasks.py`), and `scripts/probe_output_retention.py` merges but imports from the absent `scripts/cicd_profile.py`. The pin files themselves apply byte for byte. The adapted commit is one commit, mapped to `9695072`, of exactly 21 paths (record pass 2's scratch clone, index after `git cherry-pick --no-commit 9695072`; 20 beyond `53010eb`'s five, `docs/README.md` counted once): **(i) 17 paths byte-equal to `9695072`:** `go.mod`, `cmd/mcpgen/go.mod`, `fleet/go.mod`, `tools/versions.json`, `schema/generation-profile.json`, `schema/sdk-map.json`, `protocol/api.json`, `protocol/generated-manifest.json`, `cmd/mcpgen/internal/profile/pins.go`, `tools/r2-candidate-migration.json`, `tools/r2-candidate-migration-pre-0020.json`, `scripts/refresh_generation_pins.py`, `scripts/test_refresh_generation_pins.py`, `scripts/test_r5_review.py`, `docs/decisions/0002-MADR-build-schema-driven-mcp-framework.md`, `docs/decisions/0020-MADR-move-go-toolchain-pin-to-1-27-5.md`, `docs/decisions/0020-PLAN-move-go-toolchain-pin-to-1-27-5.md`; **(ii) 2 paths with `9695072`'s pin hunks only** (their `9695072` versions also carry CI content `v0.1.0` lacks; the hunks applied without conflict): `scripts/test_gate.py`, `scripts/test_make_tasks.py`; **(iii) 1 adapted path:** `scripts/make_tasks.py`, `v0.1.0`'s side plus `test_refresh_generation_pins.py` added to the selftest tuple (`scripts/make_tasks.py:102-103` at `v0.1.0`); **(iv) 1 merged path:** `docs/README.md`, `v0.1.0`'s side plus the two 0020 rows (the `53010eb` commit already added the two 0019 rows). Not in the commit: the ten CI paths (`.github/workflows/verify.yml`, `scripts/ci_summary.py`, `scripts/cicd_cell.py`, `scripts/cicd_profile.py`, `scripts/test_ci_summary.py`, `scripts/test_cicd_contract.py`, `scripts/test_cicd_receipt.py`, `scripts/test_verify_workflow.py`, `scripts/verify_workflow.py`, `tools/cicd-profile.json`), `scripts/probe_output_retention.py` (`v0.1.0`'s side, unchanged) and `CHANGELOG.md` (R10's entry). The execution record lists the commit's SHA and this set read back from `git show --name-status` | **Check R24-A (pins byte for byte):** `git diff --exit-code --stat <adapted commit> 9695072 -- <the 17 paths of (i)>` exits 0 with no output (seen 2026-12-19 on the scratch clone's index: exit 0). The two paths of (ii) are checked by a one-off Python script in the scratch directory: every added or removed line of `git diff v0.1.0 <adapted> -- <path>` is a line of `git diff 9695072^ 9695072 -- <path>`; and `git diff v0.1.0 <adapted> -- scripts/make_tasks.py` is exactly the one selftest entry. **Check R24-B (no CI file from `9695072` on the tag):** at the tip, `git cat-file -e <tip>:<path>` exits non-zero (128) for each of the ten paths, `git ls-tree -r --name-only <tip> .github` prints nothing, and `git diff --name-only v0.1.0 <tip>` equals R1's list | **Plant R24-A:** the same `git diff --exit-code` over the 17 paths plus `scripts/test_gate.py` exits 1 listing it (seen 2026-12-19 on the scratch clone's index: exit 1, 3 insertions, 99 deletions); at execution also a scratch copy of the tip with one byte of `go.mod` changed, which the check reports by path. **Plant R24-B:** a scratch copy of the tip with `scripts/cicd_profile.py` from `9695072` added: the `cat-file` check exits 0 for that path and the name-list comparison differs; a second with `.github/workflows/verify.yml` added: `git ls-tree` prints it |
| R25 | the certification shape, against 0024's single certification (added 2026-12-19, record pass 2) | decided (writer, by this pass's brief "where the single-certification shape of 0024 applies, mirror it; otherwise state why not"; for the owner's confirmation at acceptance). Mirrored: one gate run per host (R9) at one tip SHA certifies the tag; the tag is created on exactly that SHA after every R9 log passes (R11's peeled-SHA check); any change of the tip voids every log and R9 runs again in full (as 0024 V60). Not mirrored, and why: 0024's receipt, vulnerability evidence and one-hour window (V39, V61) rest on `make preflight`, `make vuln-evidence` and `make verify-receipt`, which `v0.1.0` does not have (its `LEAF_GOALS`, `scripts/make_tasks.py:19-24`); and 0024 V58's wait for a green `verify` run does not apply, because no workflow exists at `v0.1.0` and R24 keeps `.github/workflows/verify.yml` off this line, so the tag push starts nothing and no CI result exists to wait for. In place of the evidence step, `govulncheck ./...` at go1.27.5 runs on this macOS machine at the tip in the turn the owner is asked for the tag push, because the vulnerability database changes daily; no other time limit applies, since the gated content cannot change under the tag | the R9 logs each name the tip SHA; R11's peeled SHA equals it; the `govulncheck` log of that turn, exit 0 | a scratch tip with one more commit after the gates: its SHA differs from the logs' and the comparison reports it |
| R26 | the tag's message (added 2026-12-19, record pass 2) | decided (writer's default, stated to the owner at hand-back; not an owner ruling): `git tag -a v0.1.1 -F <file>` in the scratch clone, the file holding the `[0.1.1]` section of R10 as committed; no `-m`. The message names no host, account or real path (R12's scan covers it) | `git cat-file -p v0.1.1` shows the section text; R12's scan of it | — |
| R27 | a `v0.1.0` gate fails for a reason the pin move did not cause (added 2026-12-19, record pass 2) | decided (R20's rule widened from tests to every R9 gate): Phase 5 stops for the owner with the log; no workaround and no backport without an amendment. To tell the two apart, a gate that fails at the tip is re-run once at plain `v0.1.0` on this macOS machine under `v0.1.0`'s own pins (go1.27.4 from the module cache first on `PATH`, `make setup-network` in that clone), through `run-heavy`: the same failure there is pre-existing; a pass there makes it a defect of the backport. Either way Phase 5 stops. Known candidates: the fresh-clone generator failure (R29), and `scripts/test_gate.py` `test_complete_inventory_and_missing_owner_plant`, which 0016's PLAN recorded failing in a pristine clone of `c2495eb` before `v0.1.0` (not re-checked at `v0.1.0`) | the tip's log and the `v0.1.0` re-run's log | — |
| R28 | a consumer whose `go` line is below 1.27.5 (added 2026-12-19, record pass 2) | decided (consequence of R8's ruling): `v0.1.1`'s `go 1.27.5` is a floor the consumer inherits; `go get github.com/maccavelli/go-mcp-lib@v0.1.1` raises a lower `go` line in the consumer's `go.mod`. The fleet's consumers already say `go 1.27.5`: magictools' `fleet/go.mod` at `fleet/v0.2.0`, and duckduckgo after its 0019 Phase 1. Nothing in this repository enforces it; the CHANGELOG's Changed item states it | the CHANGELOG item read back (R10); `git show v0.1.1:go.mod` line 3 after the tag | — |
| R29 | a fresh clone lacks `v0.1.0`'s git-ignored generator output (added 2026-12-19, record pass 2) | ~~**open** (question R29 below).~~ **decided (owner ruling 2026-12-19, verbatim: "Backport 494cf94's fix (Recommended)"; option (a) of question R29).** The commit is `494cf94`'s two paths and nothing else: the `.gitignore` exception (`!/protocol/coverage.json` and its comment line) and the tracked `protocol/coverage.json` (blob `ba81cd7`, SHA-256 equal to `v0.1.0`'s manifest value), with no Go code change; `494cf94`'s other 24 files stay out. It is the third commit (R1). Evidence: the manifest's `coverage.json` hash is identical at `v0.1.0` and `9695072` (`protocol/generated-manifest.json:20`, `a4e8089a…60105d4`). At `v0.1.0`, `protocol/coverage.json` is generated output excluded by `.gitignore` (`coverage.*`), so a fresh clone lacks it: `go run . check` in `cmd/mcpgen` exits 1 with `prior output missing or changed: coverage.json` (seen at plain `v0.1.0` and on the pin-move tree), and 0016's PLAN recorded `TestRepairA11ActualProduct` and `TestRepairA13Recovery` (the generator module's tests, run by `make pre-add-check`) failing the same way in fresh clones, which is why `v0.1.0`'s `make_tasks.py` routes heavy goals to the session host. `main` fixed it in `494cf94` ("Track protocol/coverage.json through a .gitignore exception. The coverage.* pattern had excluded it, so fresh clones failed the generator ownership tests"). The tracked file (blob `ba81cd7`, the same at `494cf94` and `5fe2224`) has SHA-256 `a4e8089a…60105d4`, the value `v0.1.0`'s `protocol/generated-manifest.json:20` names; the live clone's untracked copy is the same blob. Every Phase 5 scratch clone is fresh, so R9's three-host gates meet this on every host | **Check R29:** `git clone` of the tag candidate (the tip) into an empty scratch directory, then in the clone `git ls-files --error-unmatch protocol/coverage.json` exits 0, `git check-ignore -q protocol/coverage.json` exits 1 (not ignored), the file's SHA-256 equals `protocol/generated-manifest.json:20`, and `go run . check --repo ../.. --format json` in `cmd/mcpgen` exits 0 (it exited 1 with `prior output missing or changed: coverage.json` on a fresh clone of plain `v0.1.0`: `mcpgen-check-v010.log`, record pass 2) | **Plant R29:** in a scratch copy of that fresh clone, `git rm protocol/coverage.json`, commit and re-clone (or delete the file from the working tree): the same `go run . check` exits 1 with `prior output missing or changed: coverage.json`, and `git ls-files --error-unmatch` exits 1. The failure is already seen at plain `v0.1.0`, which lacks the file; it is seen again at execution on the tip with the file removed |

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
  on the owner's word; the consumer bump stays duckduckgo's record.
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
  (R29), four commits in all (R1).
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

*Amendment accepted 2026-12-19 (owner: "Accept both; start v0.1.1 (Recommended)"): R1 to R29, 28 decided, R18 out of scope, 0 open; S5 moved to 0026.*
