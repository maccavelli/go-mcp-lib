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

*Amendment, 2026-12-31 (record pass 3): the record review's gaps are recorded in the MADR with the owner's rulings
("Strip on the way out (Recommended)", "Keep the peer's error as Cause (Recommended)", "(0,false) for absent or 0
(Recommended)", and "Adopt, bring any doubt back" for the review's proposals). Rows WC4, WC15 to WC17, WC20, WC26 and
WC29 are amended; WC38 and WC40 to WC43 are new and decided; WC39 is `open`, so the MADR is `proposed` and Phase 0
waits for its ruling. Two production changes join the scope, both in Phase 2: the server strips a stand-in on the way
out (WC38) and the era keeps a peer's refusal as its rejection's cause (WC17). New tests: `TestWireCodeDoc`; new legs
in `TestWireCodeChain`, `TestWireCodeFromPeer`, `TestWireCodeServerSide` and `TestConsumerMagicToolsWireCode`. New
plants: PW9b, PW9c, PW14c and PW18 to PW25; PW17 is re-planted on a copy of the schema; PW2 is re-run in Phase 2;
PW8's expected failures grow.*

*Amendment, 2026-12-31 (record pass 4): the owner ruled WC39, verbatim "(0,false), no change (Recommended)". The MADR is
`accepted` with no open row, so the row that Phase 0 step 5 requires is ruled. Phase 2 gains the legs
`http-413-no-id`, `http-400-parse-error` and `probe-modern-http-refused`, each `(0, false)`, and plants PW26 and PW27;
`TestWireCodeDoc` requires one more statement. No production change is added. This PLAN stays `proposed` until the
owner approves it.*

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
  `internal/contracttest/consumers/magictools_test.go`; `tools/test-inventory.json`. Record pass 3, the two
  production changes: `mcp/capabilities.go` (`wireError`) and `mcp/dispatch.go` (the bare pass-through) for WC38;
  `internal/transporthandle/era.go` and `internal/transporthandle/policy.go` (a rejection that carries a cause) for
  WC17, with their unit tests in `internal/transporthandle/` (a new `era_cause_test.go` or legs in
  `policy_era_test.go`). ~~Under WC39 (b) or (c), `internal/transporthandle/http_client.go` as the ruling says.~~ (Record pass 4: WC39 changes no production file.)
* Phase 1, record pass 3: `mcp/wire_code.go`'s doc comment (WC43) and a new `mcp/wire_code_doc_test.go`.
* Phase 3 (docs, API diff, changelog): `docs/architecture.md` (the error section), `CHANGELOG.md`.
* Phase 4 (release): records only, plus the owner's tag and pushes.
* Every phase: this pair's statuses and Execution Record, and their rows in `docs/README.md`.
* ~~Under WC30 (a) or (b): one dated note in each record whose release label moves
  (`0029-PLAN-optimise-owned-validation-passes.md`, or `0030-MADR-…` and `0031-MADR-…`), in Phase 3's commit.~~
  Done in record pass 2 (2026-12-31): dated release notes (`v0.4.0` to `v0.5.0`) in
  `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md`, its PLAN,
  `0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md`, its PLAN, and their `docs/README.md` rows.

Out: any change to an existing exported declaration or to what any chain holds (record pass 3: except the failed
`Connect` chain of WC17 and the server reply of WC38, both named above); `go.mod` and `go.sum` of both modules;
go-sdk; `.github/workflows/verify.yml`; generated files; magictools (MADR WC35).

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
| Record pass 3, at `fa4734e`: `wireError` and the bare pass-through (WC38) | `mcp/capabilities.go:145-159`; `mcp/dispatch.go:191-206` | 2 (changed) |
| Record pass 3: the era's discover classification and its rejections (WC17) | `internal/transporthandle/era.go:323-418`, `:477-492`; `policy.go:155-169` | 2 (changed) |
| Record pass 3: go-sdk `Connect`'s discover loop and fallback `initialize` | go-sdk `mcp/client.go:328-396` | 0, 2 (read only) |
| Record pass 3: reply decoding (code, `id`) and its failure per carrier (WC4, WC39, WC42) | go-sdk `internal/jsonrpc2/wire.go:64-72`, `messages.go:188-236`, `conn.go:543-580`; `mcp/transport.go:790-880`; `mcp/streamable.go:2458-2464`, `:2728-2745`, `:2816-2848`, `:2900-2903`, `:3054-3062` | 0, 2 (read only) |
| Record pass 3: library HTTP server rejections and their `id` (WC15, WC39) | `internal/transporthandle/era_http.go:60-176`; `http_server.go:127-176` | 2 (read only) |
| Record pass 3: context precedence in go-sdk's `call` and `requestFailure` (WC40) | go-sdk `mcp/transport.go:305-346`, `internal/jsonrpc2/conn.go:434-447`; `mcp/fulfillment.go:147-170` | 2 (read only) |
| Record pass 3: `CallTool`'s `-32020` retry (WC15) | go-sdk `mcp/client.go:1236-1299` | 2 (read only) |
| Record pass 3: `Probe` paths (WC41, WC39) | `mcp/client.go:395-424`; `internal/transporthandle/probe.go:79-107`; `http_client.go:85-131` | 2 (read only) |
| Receipt and evidence expiry | `tools/cicd-profile.json:653`, `:687` | 4 |
| 0029 Phase 5's release steps | 0029 PLAN, Phase 5 steps 1-6 | 4 |

## Prerequisites

* The MADR's open rows WC1, WC2, WC14, WC30 and WC31 are ruled and recorded in it, and the MADR is `accepted`
  (done in record pass 2, 2026-12-31). Record pass 3: the MADR is `proposed` again; row WC39 is ruled and recorded
  and the MADR `accepted` before Phase 0 ends. *Record pass 4 (2026-12-31): met.*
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
   (WC16). A premise that fails stops the phase. Record pass 3: the discover premise failed at `fa4734e` and WC17's
   production change answers it; this step now confirms instead that the era's rejection reaches `Connect`'s returned
   chain (through go-sdk's `initialize` error or the session's recorded failure, `transportFailure`), so a cause the
   era keeps will be seen. If it does not, the phase stops for an MADR amendment. It also confirms the legacy
   `initialize` path of `connect-unsupported-version` at `fa4734e` with no change.
4. ~~Confirm the open rows are ruled and the MADR amended (WC1, WC2, WC14, WC30, WC31); strike the steps below that a
   ruling removes, with a dated note.~~ Done in record pass 2 (2026-12-31): all five ruled, the MADR `accepted`, and
   the conditional steps settled below.
5. Record pass 3: re-read the sites of the MADR's "Record pass 3 grounding" table at `main` and record drift; run the
   `jsonrpc.DecodeMessage` probe again in a scratch module (absent, `null`, `0`, fraction, exponent, string and
   out-of-range code; `null` and absent `id`) and quote its output. A changed outcome stops the phase. Confirm that
   row WC39 is ruled and recorded and the MADR `accepted`; strike the legs and steps below that its ruling removes,
   with a dated note.
   *Record pass 4 (2026-12-31): met. WC39 is ruled "(0,false), no change (Recommended)" and the MADR is
   `accepted`; no leg or step is removed. Phase 0 still confirms both at `main`.*
6. Run `make check-records` and `make markdownlint`, exit 0.

Exit criterion: drift recorded with no premise broken; the stand-in inventory matches the MADR; open rows ruled (record
pass 3: WC39 included; ruled in record pass 4).

### Phase 1: the accessor, the named codes and its chain rows, red first (MADR WC1 to WC14, WC24 to WC26, WC36, WC43)

Record pass 3: step 1 also adds `TestWireCodeDoc` (WC43) and the two-part `zero-code` leg of WC4 (a chain holding only
code `0`, `(0, false)`; a `0` node in front of `-32602`, `-32602`); step 2's walk treats code `0` as no code and goes
on, as for a typed-nil node (WC4), and the doc comment carries WC43's two statements (kind first; a cyclic chain never
terminates, as with `errors.As`); step 5 also runs PW14c, PW20 and PW24, and PW17 as re-planted.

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

Exit criterion: no blocker; every decided row WC1 to WC14, WC24 to WC26, WC36 and WC43 has its test; every plant
caught; G1 to G10 exit 0.

### Phase 2: origin rows, the two production changes and the consumer leg (MADR WC14 to WC22, WC26, WC29, WC38 to WC42)

Record pass 3 amends this phase; the steps below are read with these changes.

* Step 1 also adds, red: the legs of MADR WC15 (`http-reject-header-mismatch`, `http-reject-unsupported-version`,
  `http-reject-missing-meta`, `http-reject-modern-initialize`, `http-reject-invalid-request`,
  `header-mismatch-no-retry`, `header-mismatch-retry`, `url-elicitation-required`), WC16 (`http-429-reply`,
  `http-5xx-null-id`, `http-5xx-other-id`), WC17 (`connect-discover-refused`, `connect-header-mismatch`,
  `connect-discover-unsupported-version`, `connect-unsupported-version`, `connect-local-rejection`, on `transport.IO`
  and modern HTTP), WC4 (`code-absent`, `code-null`), WC26 (`peer-data-like-interruption`), WC40
  (`cancelled-after-reply`), WC41 (`probe-legacy-refused`, `probe-modern-refused`, `probe-modern-refused-http`), WC42
  (`code-fraction`, `code-exponent`, `code-string`, `code-oversized`, `code-fraction-http`), the WC39 legs ~~its ruling
  names~~ (record pass 4: `http-413-no-id`, `http-400-parse-error`, `probe-modern-http-refused`, each `(0, false)`;
  the first against the library's server with a small request limit, the second with the test `http.RoundTripper`
  corrupting the request body, the third a `Probe` answered non-200 with a JSON-RPC error body), and WC38's `TestWireCodeServerSide` legs (`relayed-stand-in`, `relayed-rejected-by-transport`,
  `relayed-stand-in-bare`, `relayed-peer-reply`). The HTTP rejection legs reach the library's server through a test
  `http.RoundTripper` on the client's `http.Client` that removes or rewrites the header or body field each rejection
  names; the retry legs use a fake modern HTTP peer whose `tools/list` changes, or keeps, the tool's `x-mcp-header`
  annotations; the raw-frame legs write the reply bytes on a `transport.IO` pipe; WC40's leg adds a client sending
  middleware in package `mcp`, as `admit_once_test.go:54` does. The red run is on the Phase 1 code, before either
  production change: WC17's and WC38's legs print `FAIL`; record them.
* Step 2 is replaced for WC17 and WC38, which are ruled production changes, not a premise gone wrong. **Green, WC17:**
  the era decodes a peer's discover error object as a `*jsonrpc.Error` and keeps it as the `Cause` of each rejection
  it derives from it (`era.go:341`, `:356`, `:370`, `:376`, `:377-380`, and `:393` when a peer's reply led there);
  a local rejection keeps none; a unit test in `internal/transporthandle/` pins each derived rejection's cause and a
  local one's absence. **Green, WC38:** `wireError` asks WC14's predicate whether the `*jsonrpc.Error` it would
  forward is a stand-in and, if so, sends a fresh `-32603` with the typed error's public message and no data; the
  pass-through at `dispatch.go:192-196` does the same for a bare stand-in. Any other test that needs a production
  change still stops the phase and goes to the owner.
* Step 3's consumer test also gets leg `cancelled-first` (WC29): the classifier checks the kind first.
* Step 5 also runs PW2 again (against `TestWireCodeAbsent` leg `stream-cancelled` and `TestWireCodeStandIns` leg
  `peer-own-32005`, which exist only from this phase), PW8 with its grown list, PW9b, PW9c, PW18, PW19, PW21, PW22,
  PW23 and PW25. Record pass 4: and PW26 and PW27.
* Step 6 also runs `go test ./internal/transporthandle` and, because WC17 and WC38 change shared paths, the whole of
  G2 and G3 rather than the changed packages alone; any existing test that fails stops the phase for the owner (MADR
  Decision Drivers, record pass 3).
* Exit criterion, amended: every decided row WC15 to WC22, WC29, WC38 and WC40 to WC42 has its test, and WC39's legs
  as ruled. (Record pass 4: WC39 is ruled; its three legs exist and PW26 and PW27 are caught.)

1. **Red.** Add `mcp/wire_code_peer_test.go`: `TestWireCodeFromPeer` (the carriers `InMemoryTransport`, `transport.IO`
   over pipes, modern HTTP and legacy HTTP, by the codes and operations of WC15, with the legs of WC16, WC17 and WC26),
   `TestWireCodeListenFailure` (WC18), `TestWireCodeServerSide` (WC21, WC22: a user middleware records the accessor's
   result on `next`'s error, beside the code the client receives), and ~~under WC14 (a)~~ `TestWireCodeStandIns` (one
   leg per stand-in, each driven by the fixtures 0029 used: a cut SSE stream, a context ended mid-stream, a 5xx with no
   body, a cut JSON body, an outbound message over the limit, an unanswered probe; leg `peer-own-32005`, a peer's
   reply carrying `-32005`, `(0, false)`; and the 4xx leg). Expected codes are written with WC2's constants. Run them against
   a scratch copy with the stub of Phase 1 step 1; record the `FAIL` lines.
2. **Green** on the Phase 1 code; no production change is expected (record pass 3: except WC17 and WC38, above). A
   test that needs one stops the phase: that is a premise the MADR got wrong, and it goes to the owner.
3. Add `TestConsumerMagicToolsWireCode` to `internal/contracttest/consumers/magictools_test.go`: a D38-shaped
   classifier over go-mcp-lib alone (no go-sdk import in the test's classifier) files a peer's `-32602` as a schema
   mismatch and a peer's `-32603` as not one (WC29). Red on plant PW12, then green.
4. Add the new top-level tests to `tools/test-inventory.json`.
5. Run plants PW7 to PW12 ~~(PW8 under WC14 (a) only)~~; record each failure.
6. Run G1 to G10. Stage by path.

Exit criterion: no blocker; every decided row WC15 to WC22 and WC29 (record pass 3: and WC38, WC40 to WC42, and
WC39 as ruled) has its test; every plant caught; G1 to G10 exit 0.

### Phase 3: docs, API diff and `CHANGELOG.md` (MADR WC27, WC30, WC33)

1. **Docs.** `docs/architecture.md`, where errors are described: the accessor, what it reports and what it skips.
   Record pass 3: also that a server never sends a stand-in (WC38) and that a failed `Connect` keeps the peer's
   refusal (WC17).
2. **API diff.** In scratch clones of `v0.3.0` and the candidate, `go doc -all` for `codec`, `mcp`, `protocol` and
   `transport`; `git diff --no-index` shows exactly WC27's ~~hunks (one, under WC1 (a) and WC2 (a))~~ additions:
   `WireCode` and the nine constants with their doc comments, no removed or changed line; record the hunk count.
   Plant PX1: one extra exported function in a scratch copy shows one more added declaration.
3. **`CHANGELOG.md`.** Under `## [Unreleased]`, then dated at the release step ~~for the version WC30 rules~~ as
   `## [0.4.0]` (WC30): link this MADR, state the added declarations (`WireCode` and the nine constants) and that no
   declaration of `v0.3.0` changes, and add one `### Added` entry naming the rows. Record pass 3 (MADR WC33): also a
   `### Changed` entry for WC17 (a failed `Connect` keeps the peer's refusal in its chain) and a `### Fixed` entry
   for WC38 (a relayed stand-in is sent as a plain `-32603` with no data). Read the section back in full.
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
| PW2 | WC6 (record pass 3: and WC14, WC20) | `ok` always true | `TestWireCodeAbsent` `FAIL` on every leg. Record pass 3: re-run in Phase 2, where it must also fail `TestWireCodeAbsent` leg `stream-cancelled` and `TestWireCodeStandIns` leg `peer-own-32005`, which do not exist in Phase 1 |
| PW3 | WC8, WC9, WC10 | Only a top-level type assertion, no walk | `TestWireCodeChain` legs `typed`, `join`, `nested-typed`, `resource-error`, `wrapf`, `wrapf-multi` `FAIL` |
| PW4 | WC11 | The last code in the chain returned | `TestWireCodeChain` leg `first-of-two` `FAIL` |
| PW5 | WC12 | The typed-nil check removed | `TestWireCodeChain` leg `typed-nil`: recovered panic reported as `FAIL` |
| PW6 | WC13 | Walk by `Unwrap` only, `As` methods ignored | `TestWireCodeChain` leg `as-method` `FAIL` |
| PW7 | WC16 | Any chain holding `-32005` answered `(0, false)` | `TestWireCodeFromPeer` leg `http-4xx-reply` `FAIL` |
| PW8 | WC14 ~~(a)~~ (record pass 3: and WC16) | The stand-in skip removed | `TestWireCodeStandIns` `FAIL` on each stand-in leg and on leg `peer-own-32005` (reports `-32603` or `-32005`). Record pass 3: also `TestWireCodeFromPeer` legs `http-429-reply`, `http-5xx-null-id` and `http-5xx-other-id` `FAIL` (report `-32005`) |
| PW9 | WC26 | The probe stand-in recognised by its message | `TestWireCodeFromPeer` leg `peer-message-like-probe-timeout` `FAIL` |
| PW9b | WC26 (record pass 3) | The interruption stand-in recognised by its message ("response stream interrupted") | `TestWireCodeFromPeer` leg `peer-message-like-interruption` `FAIL` |
| PW9c | WC26 (record pass 3) | The interruption stand-in recognised by the presence of its `interrupted` key, not the marker's value | `TestWireCodeFromPeer` leg `peer-data-like-interruption` `FAIL` |
| PW10 | WC22 | FA35's mapping predicted (`ErrProtocol` answered `-32602`) | `TestWireCodeServerSide` leg `derived` `FAIL` |
| PW11 | WC25 | An exported alias of go-sdk's `jsonrpc.Error` added to `mcp` | `TestOwnedPublicAPI` `FAIL` (unreviewed declaration, and the SDK audit) |
| PW12 | WC29 | The accessor always `(0, false)` | `TestConsumerMagicToolsWireCode` `FAIL` |
| PW13 | WC24 | A package-level memo map written without a lock | `TestWireCodeConcurrent` under G10: race report |
| PW14 | WC14 ~~(a)~~ | A new unmarked `jsonrpc.Error` literal in `internal/transporthandle` | `TestWireCodeStandInInventory` `FAIL` naming the file and line |
| PW14b | WC14 | A new unmarked map literal with a `"code"` key in a non-test file of `mcp/` | `TestWireCodeStandInInventory` `FAIL` naming the file and line |
| PW15 | WC2 | `CodeMethodNotFound` set to `-32600` | `TestWireCodeConstants` legs `schema-value` and `sdk-value` `FAIL` naming the constant |
| PW16 | WC2, WC25 | A tenth exported constant (`CodeServerError = -32000`) not in the registry | `TestOwnedPublicAPI` `FAIL unreviewed public declaration: CodeServerError` |
| PW14c | WC14 (record pass 3) | A new unmarked `rpcRejection` literal in a non-test file of `internal/transporthandle/` | `TestWireCodeStandInInventory` `FAIL` naming the file and line |
| PW17 | WC36 | ~~`CodeHeaderMismatch` removed from the test's constant table (the schema's `HeaderMismatchError` left unmatched)~~ Record pass 3: in a scratch clone, a code-bearing error definition (`ExampleError`, whose `code` is a `const` of `-32099`) added to `schema/inputs/2026-07-28/schema.json`, the input a later revision changes | `TestWireCodeConstants` leg `schema-complete` `FAIL` naming ~~`HeaderMismatchError`~~ `ExampleError` |
| PW18 | WC38 (record pass 3) | The stand-in strip removed from `wireError` and from the pass-through at `dispatch.go:192-196` | `TestWireCodeServerSide` legs `relayed-stand-in` and `relayed-stand-in-bare` `FAIL` (the mark in the client's data) and `relayed-rejected-by-transport` `FAIL` (`-32005`) |
| PW19 | WC17 (record pass 3) | The era's rejections built without the peer's error (today's code) | `TestWireCodeFromPeer` legs `connect-discover-refused`, `connect-header-mismatch` and `connect-discover-unsupported-version` `FAIL` (`(0, false)`), and the era's unit test `FAIL` |
| PW20 | WC4 (record pass 3) | `ok = true` for code `0` | `TestWireCodeChain` leg `zero-code` and `TestWireCodeFromPeer` legs `code-absent`, `code-null` `FAIL` |
| PW21 | WC40 (record pass 3) | `WireCode` answers `(0, false)` for any chain that holds `ErrCancelled` | `TestWireCodeFromPeer` leg `cancelled-after-reply` `FAIL` |
| PW22 | WC41 (record pass 3) | Both `Probe` paths drop the peer's error (`requestFailure` and `operationError` given a `nil` cause) | `TestWireCodeFromPeer` legs `probe-legacy-refused`, `probe-modern-refused`, `probe-modern-refused-http` `FAIL` |
| PW23 | WC15 (record pass 3) | `WireCode` answers `(0, false)` for a code in JSON-RPC's implementation-defined range, `-32000` to `-32099` | `TestWireCodeFromPeer` legs `http-reject-header-mismatch`, `http-reject-unsupported-version`, `header-mismatch-no-retry`, `url-elicitation-required` and `connect-header-mismatch` `FAIL` |
| PW23b | WC15 (record pass 3) | The fake peer of leg `header-mismatch-retry` keeps the tool's `x-mcp-header` annotations, so go-sdk does not retry | `TestWireCodeFromPeer` leg `header-mismatch-retry` `FAIL` (reports the first `-32020`, not the retry's code) |
| PW24 | WC43 (record pass 3) | The kind-first and cyclic-chain statements (record pass 4: and the no-code HTTP rejection statement) removed from `WireCode`'s doc comment | `TestWireCodeDoc` `FAIL` naming each missing statement |
| PW25 | WC42, WC26 (record pass 3) | When no `*jsonrpc.Error` is found, the walk reads a number out of each node's `Error()` text | `TestWireCodeFromPeer` legs `code-fraction`, `code-exponent`, `code-string`, `code-oversized` `FAIL` (a code read from go-sdk's decode error) |
| PW26 | WC39 (record pass 4) | A test double `http.RoundTripper` adds the request's `id` to the id-less error body before go-sdk reads it | `TestWireCodeFromPeer` legs `http-413-no-id` and `http-400-parse-error` `FAIL` (a code is reported) |
| PW27 | WC39 (record pass 4) | A test double turns the non-200 probe answer into a 200 with the same JSON-RPC error body (`httpDiscover` drops a non-200 body unread, so an added `id` alone changes nothing) | `TestWireCodeFromPeer` leg `probe-modern-http-refused` `FAIL` (a code is reported) |
| PX1 | WC27 | One extra exported function | Phase 3 step 2: one more ~~hunk~~ added declaration |

~~Under WC14 (b) or (c), PW8 and PW14 are struck and the ruled option's plants are added when the row is ruled.~~
WC14 is ruled (a) (record pass 2): PW8 and PW14 stand, and PW14b covers `mcp/` and the map-literal form. Record pass
3: PW14c covers the `rpcRejection` form; ~~WC39's plants are added when it is ruled~~ (record pass 4: PW26 and PW27) (~~under (a), the legs' fixtures
given an `id` so that a code is reported, each leg then `FAIL`~~).

### Row-to-test map

| Row | Test | Phase |
| :--- | :--- | :--- |
| WC1, WC7 to WC13 | `TestWireCodeChain` | 1 |
| WC2 ~~((b) or (c) only)~~ | `TestWireCodeConstants`; `TestOwnedPublicAPI` | 1 |
| WC3, WC27 | Phase 3 API diff | 3 |
| WC4 | `TestWireCodeChain` leg `zero-code`; record pass 3: `TestWireCodeFromPeer` legs `code-absent`, `code-null` (PW20) | 1, 2 |
| WC5 | `TestWireCodeNil` | 1 |
| WC6, WC20 | `TestWireCodeAbsent` | 1, 2 |
| WC14 | `TestWireCodeStandIns`, `TestWireCodeStandInInventory` ~~(under (a))~~ | 1, 2 |
| WC15, WC16, WC17, WC26 | `TestWireCodeFromPeer` (record pass 3: WC17 also the era's unit test in `internal/transporthandle/`) | 2 |
| WC18 | `TestWireCodeListenFailure` | 2 |
| WC21, WC22 | `TestWireCodeServerSide` | 2 |
| WC24 | `TestWireCodeConcurrent` (G10; Linux in Phase 4) | 1, 4 |
| WC25 | `TestOwnedPublicAPI` | 1 |
| WC28 | G9 | 1 to 3 |
| WC29 | `TestConsumerMagicToolsWireCode` | 2 |
| WC30 to WC32, WC34 | Phase 4 steps | 4 |
| WC33 | Phase 3 step 3 read-back | 3 |
| WC36 | `TestWireCodeConstants` leg `schema-complete` | 1 |
| WC38 | `TestWireCodeServerSide` legs `relayed-stand-in`, `relayed-rejected-by-transport`, `relayed-stand-in-bare`, `relayed-peer-reply` (PW18) | 2 |
| WC39 | ~~**open**: the legs its ruling names~~ `TestWireCodeFromPeer` legs `http-413-no-id`, `http-400-parse-error`, `probe-modern-http-refused` (record pass 4; PW26, PW27) | 2 |
| WC40 | `TestWireCodeFromPeer` leg `cancelled-after-reply` (PW21); `TestConsumerMagicToolsWireCode` leg `cancelled-first` | 2 |
| WC41 | `TestWireCodeFromPeer` legs `probe-legacy-refused`, `probe-modern-refused`, `probe-modern-refused-http` (PW22) | 2 |
| WC42 | `TestWireCodeFromPeer` legs `code-fraction`, `code-exponent`, `code-string`, `code-oversized`, `code-fraction-http` (PW25) | 2 |
| WC43 | `TestWireCodeDoc` (PW24) | 1 |
| WC19, WC23, WC35, WC37 | out of scope (no test) | — |

## Verification

* Phase 1: G1 to G10 exit 0; PW1 to PW6, PW13, ~~and (under WC14 (a)) PW14~~ PW14, PW14b and PW15 to PW17 caught
  (record pass 3: and PW14c, PW20 and PW24, PW17 as re-planted); every red step's `FAIL` lines recorded.
* Phase 2: G1 to G10 exit 0; PW7 to PW12 caught (record pass 3: and PW2 re-run, PW9b, PW9c, PW18, PW19, PW21 to
  PW23b, PW25 and WC39's plants as ruled: PW26, PW27); the consumer leg red on PW12, then green.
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

### Record pass 3 (2026-12-31, records only)

A record review found eight gaps and five plant defects. The owner ruled gap 1 ("Strip on the way out
(Recommended)"), gap 2 ("Keep the peer's error as Cause (Recommended)") and gap 6 ("(0,false) for absent or 0
(Recommended)"), and adopted the review's proposals for gaps 3, 4, 5, 7 and 8 and its plant fixes ("Adopt, bring any
doubt back"). Each cited line was re-read at `fa4734e` and go-sdk `v1.9.1`; go-sdk's `jsonrpc.DecodeMessage` was
probed in a scratch module outside the tree (output quoted in the MADR's "Record pass 3 grounding" table). The MADR
amends WC4, WC14 (tests), WC15 to WC17, WC20, WC26, WC29 and WC33, adds WC38 and WC40 to WC43 (decided) and WC39
(`open`), and is `proposed`. What the code contradicted, brought back to the owner in WC39: an id-less 4xx body never
puts a code in a chain, because go-sdk decodes a response only with a valid `id` (the review expected `-32600` for the
library's `413`); a modern HTTP `Probe` drops a non-200 answer's body (part of gap 7). Also recorded, not opened: the
expectation relayed with the gap 6 ruling was that a malformed code surfaces as `ErrProtocol`, but go-sdk's decode failure ends a `transport.IO`
session or fails one HTTP call unclassified (WC42; `WireCode` is `(0, false)` either way, as ruled); and the review's
citation for gap 4 (`transport.go:310-314`) is the success case, so WC40 records both windows. This PLAN: Scope, Out,
Grounding Reference, Prerequisites, Phase 0 (steps 3 and 5), Phase 1, Phase 2 (the two production changes and the new
legs), Phase 3 (docs and `CHANGELOG.md`), the plants (PW2, PW8 and PW17 amended; PW9b, PW9c, PW14c and PW18 to PW25
added), the Row-to-test map and Verification. `0029-PLAN-optimise-owned-validation-passes.md` gains a dated release
note (0030 and 0031 move to `v0.5.0`). It stays `proposed`, waiting for WC39's ruling and the owner's approval.

Also removed in this pass: two stray lines (`</content>` and `</invoke>`, a tool-call artifact) that record pass 2 left
at the end of this PLAN and of the MADR.

### Record pass 4 (2026-12-31, records only)

The owner ruled WC39 ("(0,false), no change (Recommended)"). The MADR amends WC39 (decided) and WC43 (a third doc statement) and is
`accepted` with no open row. This PLAN: Scope, Prerequisites, Phase 0 step 5 and exit, Phase 2 legs and exit, plants
PW24 (amended), PW26 and PW27, the Row-to-test map and Verification. No code changed and no phase ran. It stays
`proposed`, waiting for the owner's approval.
