---
status: proposed
date: 2026-12-31
associated-madr: "0037-MADR-add-a-json-rpc-error-code-accessor.md"
---

# Implement: add a public accessor for the JSON-RPC error code of a peer's error

Associated MADR: [0037-MADR-add-a-json-rpc-error-code-accessor.md](0037-MADR-add-a-json-rpc-error-code-accessor.md)

*Amendment, 2026-12-31 (record pass 2): the MADR's open rows are ruled and the MADR is `accepted`. WC1 is
`func WireCode(err error) (code int64, ok bool)`; WC2 adds nine named constants (the MADR's "Named codes" table) with
`TestWireCodeConstants` and rows WC36 and WC37; WC14 is option (a), so its steps and plants are no longer conditional
and the inventory test covers `mcp/` as well as `internal/transporthandle/` and all three construction forms; WC30 is
`v0.4.0`, and the 0030 and 0031 release notes (to `v0.5.0`) landed in this record pass, not Phase 3; WC31 is one
timed preflight, as Phase 4 was written. Conditional text that a ruling settles is struck below; new plants are PW14b,
PW15, PW16 and PW17. This PLAN stays `proposed` until the owner approves it.*

## Goal

Add the accessor the MADR's state table decides (WC1 as ruled: `WireCode`) and WC2's nine named constants, each
decided row pinned by a test seen to fail on a plant, and release it after `v0.3.0` ~~under the version WC30 rules~~
as `v0.4.0` (WC30). Nothing here tags or pushes without the owner's per-turn word.

## Scope

In, by phase:

* Phase 0 (re-ground): records only.
* Phase 1 (the accessor, the named codes and the chain rows, red first): new `mcp/wire_code.go` (`WireCode` and
  WC2's nine constants) and `mcp/wire_code_test.go`; `mcp/api_external_test.go` (the registry entries, WC25);
  `tools/test-inventory.json`. ~~Under WC14 (a) also~~ Also (WC14) `internal/transporthandle/rawresult.go` (an
  internal stand-in predicate) and `internal/transporthandle/probe.go` (the probe-timeout reply's private marker),
  and the new `internal/transporthandle/standin_inventory_test.go` (it parses `mcp/` and
  `internal/transporthandle/`).
* Phase 2 (origin rows and the consumer leg): new `mcp/wire_code_peer_test.go`;
  `internal/contracttest/consumers/magictools_test.go`; `tools/test-inventory.json`.
* Phase 3 (docs, API diff, changelog): `docs/architecture.md` (the error section), `CHANGELOG.md`.
* Phase 4 (release): records only, plus the owner's tag and pushes.
* Every phase: this pair's statuses and Execution Record, and their rows in `docs/README.md`.
* ~~Under WC30 (a) or (b): one dated note in each record whose release label moves
  (`0029-PLAN-optimise-owned-validation-passes.md`, or `0030-MADR-…` and `0031-MADR-…`), in Phase 3's commit.~~
  Done in record pass 2 (2026-12-31): dated release notes (`v0.4.0` to `v0.5.0`) in
  `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md`, its PLAN,
  `0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md`, its PLAN, and their `docs/README.md` rows.

Out: any change to an existing exported declaration or to what any chain holds; `go.mod` and `go.sum` of both
modules; go-sdk; `.github/workflows/verify.yml`; generated files; magictools (MADR WC35).

## Grounding Reference

The MADR's grounding tables hold every cited line at `0d57bb1` and go-sdk `v1.9.1`. The ones the work touches:

| Site | Lines at `0d57bb1` | Phase |
| :--- | :--- | :--- |
| `TypedError`, its `Unwrap`, `Is`, `As` | `mcp/errors.go:70-119` | 1 (read only) |
| `missingCapabilities`, `wireError`, `serverFault` | `mcp/capabilities.go:122-166` | 1, 2 (read only) |
| Receiving middleware: panic, FA35 mapping | `mcp/dispatch.go:101-110`, `:191-206` | 2 (read only) |
| Invalid params, `Method not found`, unknown tool | `mcp/dispatch.go:241-257`, `:320-330` | 2 (read only) |
| `ResourceError` | `mcp/resource_error.go:24-57` | 1, 2 (read only) |
| Modern-only `initialize` (`-32022`) | `mcp/server.go:148-167`, `:299-307` | 2 (read only) |
| `requestFailure` and its callers; `Connect`'s failure; legacy `Probe` | `mcp/fulfillment.go:139-170`; `mcp/client.go:235-254`, `:410-413` | 2 (read only) |
| Stand-ins: `interruptionMark` replies, `rejectedByTransport`, `synthesised` | `internal/transporthandle/rawresult.go:178-312` | 1 (WC14) |
| Probe timeout | `internal/transporthandle/probe.go:132-146` | 1 (WC14) |
| Wire-error construction forms (map literals, `rpcRejection`) | `rawresult.go:227`, `:248`; `era_http.go:79-162`; `http_server.go:140-159` | 1 (WC14 inventory, read only) |
| MCP code constants (internal) | `internal/transporthandle/era.go:20-28` | 1 (WC2, read only) |
| Vendored schema error definitions | `schema/inputs/2026-07-28/schema.json:1133-1144`, `:1363-1411`, `:2068-2101`, `:2313-2317`, `:3813-3824` | 1 (WC2, WC36, read only) |
| go-sdk code constants | go-sdk `jsonrpc/jsonrpc.go:47-58`; `mcp/shared.go:417-441` | 1 (WC2, read only) |
| HTTP 5xx and 4xx replies | `internal/transporthandle/http_client.go:477-505`, `:531-536` | 2 (read only) |
| go-sdk client `call`, `withoutClosingErrors`; `ErrRejected`; 4xx check | go-sdk `mcp/transport.go:305-369`; `internal/jsonrpc2/wire.go:14-95`; `mcp/streamable.go:2825-2833` | 0, 2 (read only) |
| Public-API registry and audit | `mcp/api_external_test.go:19-94` | 1 |
| Receipt and evidence expiry | `tools/cicd-profile.json:653`, `:687` | 4 |
| 0029 Phase 5's release steps | 0029 PLAN, Phase 5 steps 1-6 | 4 |

## Prerequisites

* The MADR's open rows WC1, WC2, WC14, WC30 and WC31 are ruled and recorded in it, and the MADR is `accepted`
  (done in record pass 2, 2026-12-31).
* This PLAN is approved and the owner says `proceed`, `execute the plan` or `do phase N`.
* `v0.3.0` is tagged, pushed and resolves on the public proxy (0029 Phase 5), and `main` contains it.
* `main` is protected: the agent stages by path; commits run `git commit --no-edit` only inside an `if` on the gate's
  exit status, on the owner's word; no tag or push without the owner's per-turn word.
* Heavy runs (`make pre-add-check`, `make test`, `make race`, `make coverage-check`, repeat-race, `make preflight`,
  `make vuln-evidence`) run one per host, through `~/.agents/skills/available-dev-hosts/scripts/run-heavy` on this
  macOS machine or `run-on-host` elsewhere (`--race` where a target runs `-race` unseen); nothing on WSL.

## Implementation Steps

Every checking command writes its full output to `<scratch>` and captures `$?` before any filter. Code is written in
a scratch clone of `main` and brought to the tree by path. Every plant runs in a scratch clone or copy, never the
working tree, and must be seen to fail (a `FAIL` line, a race report or a non-zero exit) before the phase passes; the
Execution Record quotes the failure. Every new table test prints one `FAIL` line per failing leg, naming the leg and
its row, and goes on to the next. Every new top-level test joins `tools/test-inventory.json` in the same phase. No test
sleeps or asserts elapsed time: waits are events bounded by `hangGuard(t)` or `consumerDeadline(t)`.

### Gates (every code phase, this macOS machine)

Each exits 0, one heavy job at a time:

* G1 `make pre-add-check`.
* G2 `make test` and `make coverage-check` (every package at least 80%).
* G3 `make race`.
* G4 `make conformance`.
* G5 `make generate-check`.
* G6 `make inventory-check`.
* G7 `make gate-selftest` and `make cicd-inspect`.
* G8 `make check-records` and `make markdownlint`.
* G9 `go mod tidy -diff` in `.` and `cmd/mcpgen` (`GOWORK=off`, `GOPROXY=off`), and `git diff --exit-code v0.3.0 --
  go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` (MADR WC28).
* G10 repeat-race of the new concurrency test: `GOMAXPROCS=2 go test -race -count=50 -run '^TestWireCodeConcurrent$'
  ./mcp` under `run-heavy`. The native Linux leg runs once, in Phase 4 (MADR WC24, WC34).

### Phase 0: re-ground (read-only plus a scratch clone)

1. Re-read every site in the Grounding Reference and the MADR's grounding tables at the current `main` (which holds
   `v0.3.0`) and go-sdk `v1.9.1`; record drift per site. A changed line that alters a row's premise stops the phase.
2. Re-run the stand-in inventory: every `jsonrpc.Error{` literal and every `jsonrpc2.Err*` use on go-mcp-lib's client
   paths (non-test files under `mcp/` and `internal/transporthandle/`), and go-sdk `v1.9.1`'s client paths. Any
   wire-shaped error made locally that the MADR's stand-in table does not list stops the phase for an MADR amendment.
   Record pass 2: the inventory also covers map literals with a `"code"` key and `rpcRejection` literals (MADR WC14);
   a construction form outside those three joins `TestWireCodeStandInInventory`'s design before Phase 1. Re-read the
   vendored schema's code-bearing error definitions and go-sdk's code constants against the MADR's "Named codes"
   table (WC2, WC36); a code that differs stops the phase.
3. Confirm, in a scratch test, that a peer's `-32021` refusal of `server/discover` and a modern-only server's `-32022`
   reach `Connect`'s returned chain (MADR WC17), and that a 4xx JSON-RPC body precedes `ErrRejected` in the chain
   (WC16). A premise that fails stops the phase.
4. ~~Confirm the open rows are ruled and the MADR amended (WC1, WC2, WC14, WC30, WC31); strike the steps below that a
   ruling removes, with a dated note.~~ Done in record pass 2 (2026-12-31): all five ruled, the MADR `accepted`, and
   the conditional steps settled below.
5. Run `make check-records` and `make markdownlint`, exit 0.

Exit criterion: drift recorded with no premise broken; the stand-in inventory matches the MADR; open rows ruled.

### Phase 1: the accessor, the named codes and its chain rows, red first (MADR WC1 to WC14, WC24 to WC26, WC36)

1. **Red.** Add the exported stub (WC1 as ruled) returning `(0, false)`, and `TestWireCodeNil`, `TestWireCodeAbsent`,
   `TestWireCodeChain` and `TestWireCodeConcurrent` (eight goroutines read one shared joined chain and compare with the
   expected code). ~~Under WC2 (b) or (c), the constants as zero-valued placeholders and `TestWireCodeConstants`.~~
   WC2's nine constants as zero-valued placeholders, and `TestWireCodeConstants`: leg `schema-value` (each of the
   eight schema-defined constants equals the `const` of its named definition in `schema/inputs/2026-07-28/schema.json`),
   leg `sdk-value` (each of the nine equals go-sdk's constant, the test file importing go-sdk), leg `internal-value`
   (`-32020` to `-32022` equal `internal/transporthandle`'s), and leg `schema-complete` (WC36: every code-bearing error
   definition in the vendored schema has a constant). Run
   `go test -run '^TestWireCode' ./mcp`; every leg that expects a code prints `FAIL`; the `nil` and absent legs pass
   on the stub by construction, and their plants prove them. Record the output.
2. **Green.** Walk the chain in `errors.As`'s order, honouring `As` methods (WC13), treating a typed-nil node as no
   code (WC12), and returning the first code (WC11); read no `Message` ~~or `Data`~~ and no `Data` beyond the private
   marker (WC26). ~~Under WC14 (a):~~ WC14: an internal predicate in `internal/transporthandle` that recognises a
   stand-in by identity or private marker (go-sdk's `ErrRejected` by its code `-32005`), the walk skipping each one;
   the probe-timeout reply gains a private marker in its data; `TestWireCodeStandInInventory` lists the reviewed
   wire-error constructions (the three forms) of ~~`internal/transporthandle`~~ `mcp/` and `internal/transporthandle/`,
   each marked stand-in or sent, and fails on any other. The constants take their values, each doc comment naming its
   source definition. The doc comment of `WireCode` states WC3 to WC14 and ~~the codes the library sends (WC2)~~ names
   the constants (WC2).
3. Register ~~the name~~ `WireCode` and the nine constants in `TestOwnedPublicAPI` (WC25).
4. Add every new top-level test to `tools/test-inventory.json`.
5. Run plants PW1 to PW6, PW13, ~~and (under WC14 (a)) PW14~~ PW14, PW14b and PW15 to PW17 (table below), each in a
   scratch copy; record each failure.
6. Run G1 to G10. Verify `git diff --name-only` names only this phase's Scope files. Stage by path.

Exit criterion: no blocker; every decided row WC1 to WC14, WC24 to WC26 and WC36 has its test; every plant caught;
G1 to G10 exit 0.

### Phase 2: origin rows and the consumer leg (MADR WC14 to WC22, WC26, WC29)

1. **Red.** Add `mcp/wire_code_peer_test.go`: `TestWireCodeFromPeer` (the carriers `InMemoryTransport`, `transport.IO`
   over pipes, modern HTTP and legacy HTTP, by the codes and operations of WC15, with the legs of WC16, WC17 and WC26),
   `TestWireCodeListenFailure` (WC18), `TestWireCodeServerSide` (WC21, WC22: a user middleware records the accessor's
   result on `next`'s error, beside the code the client receives), and ~~under WC14 (a)~~ `TestWireCodeStandIns` (one
   leg per stand-in, each driven by the fixtures 0029 used: a cut SSE stream, a context ended mid-stream, a 5xx with no
   body, a cut JSON body, an outbound message over the limit, an unanswered probe; leg `peer-own-32005`, a peer's
   reply carrying `-32005`, `(0, false)`; and the 4xx leg). Expected codes are written with WC2's constants. Run them against
   a scratch copy with the stub of Phase 1 step 1; record the `FAIL` lines.
2. **Green** on the Phase 1 code; no production change is expected. A test that needs one stops the phase: that is a
   premise the MADR got wrong, and it goes to the owner.
3. Add `TestConsumerMagicToolsWireCode` to `internal/contracttest/consumers/magictools_test.go`: a D38-shaped
   classifier over go-mcp-lib alone (no go-sdk import in the test's classifier) files a peer's `-32602` as a schema
   mismatch and a peer's `-32603` as not one (WC29). Red on plant PW12, then green.
4. Add the new top-level tests to `tools/test-inventory.json`.
5. Run plants PW7 to PW12 ~~(PW8 under WC14 (a) only)~~; record each failure.
6. Run G1 to G10. Stage by path.

Exit criterion: no blocker; every decided row WC15 to WC22 and WC29 has its test; every plant caught; G1 to G10 exit 0.

### Phase 3: docs, API diff and `CHANGELOG.md` (MADR WC27, WC30, WC33)

1. **Docs.** `docs/architecture.md`, where errors are described: the accessor, what it reports and what it skips.
2. **API diff.** In scratch clones of `v0.3.0` and the candidate, `go doc -all` for `codec`, `mcp`, `protocol` and
   `transport`; `git diff --no-index` shows exactly WC27's ~~hunks (one, under WC1 (a) and WC2 (a))~~ additions:
   `WireCode` and the nine constants with their doc comments, no removed or changed line; record the hunk count.
   Plant PX1: one extra exported function in a scratch copy shows one more added declaration.
3. **`CHANGELOG.md`.** Under `## [Unreleased]`, then dated at the release step ~~for the version WC30 rules~~ as
   `## [0.4.0]` (WC30): link this MADR, state the added declarations (`WireCode` and the nine constants) and that no
   declaration of `v0.3.0` changes, and add one `### Added` entry naming the rows. Read the section back in full.
4. ~~**Release label note.** Under WC30 (a) or (b), add the dated note to each record whose label moves.~~ Done in
   record pass 2 (Scope).
5. Draft release notes to `<scratch>/v0.4.0-notes.txt` (uncommitted) for the owner.
6. Run G1 to G9. Stage by path.

Exit criterion: PX1 caught; the diff shows exactly WC27's ~~hunks~~ additions; `CHANGELOG.md` read back; G1 to G9
exit 0.

### Phase 4: the full host run, certification, tag and push (MADR WC24, WC30 to WC32, WC34)

~~Written for WC31 (a); under (b) or (c), Phase 0 step 4 rewrites this phase before it runs.~~ Written for WC31 as
ruled ("One timed preflight (Recommended)"); `<version>` below is `v0.4.0` (WC30).

1. Write this phase's planned entry into the Execution Record, date the `CHANGELOG.md` section (matching the expected
   commit date), and commit: this commit is the final candidate C. Confirm `git rev-parse HEAD` equals C.
2. On the native Linux host, through `run-on-host --need linux --no-wsl --race`: G10's command, exit 0, no data race.
   It is not receipt-bound, so it runs first and finishes before step 3.
3. From this macOS machine, unwrapped: `make preflight` at C (three legs: this macOS machine, the native Linux host,
   the native Windows laptop; the `single-cpu` leaf), exit 0. This is the phase's one full host run.
4. `make vuln-evidence` through `run-heavy`, exit 0. The hour starts when step 3's receipt is written.
5. On the owner's per-turn word: `git tag -a <version> C`; feed the `main` and tag ref lines in one file to
   `make verify-receipt` (exit 0, two `accept` lines); run the pre-push disclosure guard over the outgoing commits
   (exit 0).
6. On the owner's per-turn word, push `main` inside the hour; wait for a green `verify` run on C with its macOS jobs
   run and passed; then, on the owner's per-turn word, push the tag.
7. Verify `git ls-remote --tags origin refs/tags/<version> 'refs/tags/<version>^{}'` peels to C, and in an empty
   scratch module against the public proxy that `go list -m <root module>@<version>` resolves, has no `Retracted`
   field, and `@latest` names it.
8. Write the results into the Execution Record, mark this PLAN `complete` and its `docs/README.md` row, and stage
   for the next docs commit (WC31), one commit after the tag. Tell magictools' coordinator the version is published
   (WC35; mcp-server-magictools `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` row R30 and gate G8 pin
   `v0.4.0`).

Exit criterion: Linux G10 green; three-leg preflight certified at C; `verify` green on C; the tag on `origin` and
resolved on the proxy.

### Plants

| Plant | Row | Broken input (scratch copy) | Expected failure |
| :--- | :--- | :--- | :--- |
| PW1 | WC5 | `nil` answered `(0, true)` | `TestWireCodeNil` `FAIL` |
| PW2 | WC6 | `ok` always true | `TestWireCodeAbsent` `FAIL` on every leg |
| PW3 | WC8, WC9, WC10 | Only a top-level type assertion, no walk | `TestWireCodeChain` legs `typed`, `join`, `nested-typed`, `resource-error`, `wrapf`, `wrapf-multi` `FAIL` |
| PW4 | WC11 | The last code in the chain returned | `TestWireCodeChain` leg `first-of-two` `FAIL` |
| PW5 | WC12 | The typed-nil check removed | `TestWireCodeChain` leg `typed-nil`: recovered panic reported as `FAIL` |
| PW6 | WC13 | Walk by `Unwrap` only, `As` methods ignored | `TestWireCodeChain` leg `as-method` `FAIL` |
| PW7 | WC16 | Any chain holding `-32005` answered `(0, false)` | `TestWireCodeFromPeer` leg `http-4xx-reply` `FAIL` |
| PW8 | WC14 ~~(a)~~ | The stand-in skip removed | `TestWireCodeStandIns` `FAIL` on each stand-in leg and on leg `peer-own-32005` (reports `-32603` or `-32005`) |
| PW9 | WC26 | The probe stand-in recognised by its message | `TestWireCodeFromPeer` leg `peer-message-like-probe-timeout` `FAIL` |
| PW10 | WC22 | FA35's mapping predicted (`ErrProtocol` answered `-32602`) | `TestWireCodeServerSide` leg `derived` `FAIL` |
| PW11 | WC25 | An exported alias of go-sdk's `jsonrpc.Error` added to `mcp` | `TestOwnedPublicAPI` `FAIL` (unreviewed declaration, and the SDK audit) |
| PW12 | WC29 | The accessor always `(0, false)` | `TestConsumerMagicToolsWireCode` `FAIL` |
| PW13 | WC24 | A package-level memo map written without a lock | `TestWireCodeConcurrent` under G10: race report |
| PW14 | WC14 ~~(a)~~ | A new unmarked `jsonrpc.Error` literal in `internal/transporthandle` | `TestWireCodeStandInInventory` `FAIL` naming the file and line |
| PW14b | WC14 | A new unmarked map literal with a `"code"` key in a non-test file of `mcp/` | `TestWireCodeStandInInventory` `FAIL` naming the file and line |
| PW15 | WC2 | `CodeMethodNotFound` set to `-32600` | `TestWireCodeConstants` legs `schema-value` and `sdk-value` `FAIL` naming the constant |
| PW16 | WC2, WC25 | A tenth exported constant (`CodeServerError = -32000`) not in the registry | `TestOwnedPublicAPI` `FAIL unreviewed public declaration: CodeServerError` |
| PW17 | WC36 | `CodeHeaderMismatch` removed from the test's constant table (the schema's `HeaderMismatchError` left unmatched) | `TestWireCodeConstants` leg `schema-complete` `FAIL` naming `HeaderMismatchError` |
| PX1 | WC27 | One extra exported function | Phase 3 step 2: one more ~~hunk~~ added declaration |

~~Under WC14 (b) or (c), PW8 and PW14 are struck and the ruled option's plants are added when the row is ruled.~~
WC14 is ruled (a) (record pass 2): PW8 and PW14 stand, and PW14b covers `mcp/` and the map-literal form.

### Row-to-test map

| Row | Test | Phase |
| :--- | :--- | :--- |
| WC1, WC7 to WC13 | `TestWireCodeChain` | 1 |
| WC2 ~~((b) or (c) only)~~ | `TestWireCodeConstants`; `TestOwnedPublicAPI` | 1 |
| WC3, WC27 | Phase 3 API diff | 3 |
| WC4 | `TestWireCodeChain` leg `zero-code` | 1 |
| WC5 | `TestWireCodeNil` | 1 |
| WC6, WC20 | `TestWireCodeAbsent` | 1, 2 |
| WC14 | `TestWireCodeStandIns`, `TestWireCodeStandInInventory` ~~(under (a))~~ | 1, 2 |
| WC15, WC16, WC17, WC26 | `TestWireCodeFromPeer` | 2 |
| WC18 | `TestWireCodeListenFailure` | 2 |
| WC21, WC22 | `TestWireCodeServerSide` | 2 |
| WC24 | `TestWireCodeConcurrent` (G10; Linux in Phase 4) | 1, 4 |
| WC25 | `TestOwnedPublicAPI` | 1 |
| WC28 | G9 | 1 to 3 |
| WC29 | `TestConsumerMagicToolsWireCode` | 2 |
| WC30 to WC32, WC34 | Phase 4 steps | 4 |
| WC33 | Phase 3 step 3 read-back | 3 |
| WC36 | `TestWireCodeConstants` leg `schema-complete` | 1 |
| WC19, WC23, WC35, WC37 | out of scope (no test) | — |

## Verification

* Phase 1: G1 to G10 exit 0; PW1 to PW6, PW13, ~~and (under WC14 (a)) PW14~~ PW14, PW14b and PW15 to PW17 caught;
  every red step's `FAIL` lines recorded.
* Phase 2: G1 to G10 exit 0; PW7 to PW12 caught; the consumer leg red on PW12, then green.
* Phase 3: PX1 caught; the API diff as WC27 says; `CHANGELOG.md` read back; G1 to G9 exit 0.
* Phase 4: the Linux G10 leg, the three-leg preflight at C, `make vuln-evidence` and `make verify-receipt` exit 0;
  `verify` green on C; the proxy reads.

## Rollout

The ruled version carries the accessor. magictools adopts it in its own change (MADR WC35): `go get` of the version,
`mcp.WireCode(err)` in place of `errors.As(err, &rpcErr)` in `internal/intelligence/self_correct.go`, and go-sdk's
`jsonrpc` import removed from that file.

## Rollback

Before the tag: revert this record's commits on `main` on the owner's word; nothing else depends on them. After the
tag: the name stays (no exported removal in a patch); a defect is fixed forward in the next patch under an amendment
of this record, and a defective release is retracted in that release's `go.mod`.

## Completion Criteria

* Every decided row of the MADR has a passing test that was seen to fail on its plant.
* Phases 1 to 3 are committed; the final candidate C is certified by one three-leg preflight and its evidence.
* The ruled version is tagged at C, pushed, green in `verify`, and resolves on the public proxy.
* This PLAN's status is `complete` and its `docs/README.md` row says so.

## Execution Record

Not started. ~~The MADR is `proposed` with five open rows (WC1, WC2, WC14, WC30, WC31); this PLAN waits for their
rulings and the owner's approval.~~

### Record pass 2 (2026-12-31, records only)

The owner ruled WC1 ("func WireCode(err) (int64, bool) (Recommended)"), WC2 ("All standard + MCP codes"), WC14
("Skip locally made ones (Recommended)"), WC30 ("v0.4.0 per precedent (Recommended)") and WC31 ("One timed preflight
(Recommended)"). The MADR records each as a decided row, adds the "Named codes" table (nine constants; sources: the
vendored 2026-07-28 schema, the upstream `schema.ts` of 2024-11-05 to 2025-11-25, go-sdk v1.9.1) and rows WC36
(decided) and WC37 (out of scope), and is `accepted` with no open row. Dated release notes (`v0.4.0` to `v0.5.0`)
landed in `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md`, its PLAN,
`0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md`, its PLAN and their `docs/README.md` rows. This
PLAN: conditional WC2, WC14, WC30 and WC31 text struck; plants PW14b and PW15 to PW17 added; the inventory test widened
to `mcp/` and to map-literal and `rpcRejection` constructions (found in this pass at `rawresult.go:227`, `:248`,
`era_http.go:79-162`, `http_server.go:140-159`). It stays `proposed`, waiting for the owner's approval.
</content>
</invoke>
