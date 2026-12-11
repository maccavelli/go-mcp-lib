---
status: in-progress
date: 2026-12-10
associated-madr: "0019-MADR-accept-a-legacy-ping-that-carries-no-params.md"
---

# Implement acceptance of a legacy ping with absent or null params

Associated MADR: [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)

## Goal

A legacy-negotiated session answers `ping` with `{}` when its `params` are
absent or null, as it already does when they are `{}`. Every other method keeps
its present validation.

## Scope

In: `mcp/middleware_bridge.go` (a `ping` case, an optional-params variant of
`ownedMiddlewareRequest`, a small `paramsAbsent` helper) and a new
`mcp/ping_params_test.go`. This record pair and its row in `docs/README.md`.

*Amended 2026-12-10:* state row S5 (a request whose params are a string
or an array terminates the connection) is now in scope, as Phase 4, pending the
owner's ruling on S5. It is a library-wide wire-policy behaviour, not a ping
fault.

Out, each needing its own owner ask:

* Tagging a release. The fix reaches consumers only through a tag.
* Bumping `mcp-server-duckduckgo` to that tag, rebuilding it and installing it.
  That is a dependency and lockfile change in another repository, with its own
  record there.
* Any change to the `protocol` or `codec` packages.

## Grounding Reference

Re-verify at HEAD before the first edit; record any drift as a deviation.

* `mcp/dispatch.go:216-222` (`checkIngress`, the rejection site).
* `mcp/middleware_bridge.go:16-22` (`ownedMiddlewareRequest`), `:41-89`
  (`middlewareRequest`, the `default` branch at `:85-88`).
* `mcp/internal/sdkbridge/codec.go:14-27` (`FromSDK`, where a value-less
  request fails).
* `internal/transporthandle/era.go:207-213` (`check`) and
  `internal/transporthandle/policy.go:70-77` (`envelope.Params` is a map), the
  S5 rejection site. `internal/transporthandle/io.go:49-54` builds the stdio reader
  with `newFrameReader`, and `internal/transporthandle/stream.go:163-228`
  (`frameReader.Read`) turns a rejected frame into `Failure.Fail`, which ends the
  connection. *Amended 2026-12-10: an earlier edit of this plan said the
  `frameReader` is the HTTP/SSE reader and is not the stdio path; that was wrong.
  The same reader serves stdio, command and HTTP/SSE.*
* The scratch evidence in the MADR: the table of responses, reproduced by
  sending raw newline-framed frames to a server built on
  `transport.IO` after a legacy `initialize`.

## Prerequisites

* The owner approves this PLAN. The MADR stays `proposed` until its state table
  has no open row and the owner accepts it; at the time of writing it has none
  open, so acceptance is the owner's call.
* Tests use pipes and an in-process server only. No process is started and no
  network is used.
* Branch rule: the owner authorises a commit and a push, by branch and in the
  same turn, before either happens.

## Phase 1 — red first

1. Re-ground the cited lines at HEAD.
2. Add `mcp/ping_params_test.go` with a helper that builds a `NewServer` with
   `DeclareTools`, connects it through `transport.IO` over two `io.Pipe`s,
   performs a legacy `initialize` (`2025-06-18`) and sends one raw frame.
3. Write the tests of S1, S2 (red), S3, S4 and S6 (green before and after).
4. Run them on the unmodified tree and record the output: S1 and S2 fail with
   `canonical request rejected`; the others pass.

## Phase 2 — the fix

1. In `mcp/middleware_bridge.go` add `case "ping":` to `middlewareRequest`,
   calling `ownedOptionalMiddlewareRequest[p.JSONValue]`.
2. Split `ownedMiddlewareRequest` so that the optional variant treats a nil
   `sdk.Params` or a typed-nil pointer as the zero value, through `paramsAbsent`.
   `ownedMiddlewareRequest` keeps its behaviour for every other caller.
3. Run the new tests green, then `go test ./...` for the module (the prototype
   passed the whole suite in a scratch copy, in about 100 seconds; the
   `internal/contracttest` package takes about a minute of it).

## Phase 3 — plants

On a scratch copy, one at a time, restored after each:

1. Remove the `ping` case. S1 and S2 must fail.
2. Apply the tolerance to the whole `default` branch. S6 must fail. If it does
   not, S6 does not pin what the record claims, and the test is strengthened
   before the phase closes.

Exit criterion: every decided row has a green test, both plants are caught, no
blocker.

## Phase 4 — S5: a malformed `params` must not end the session (blocked on the owner's ruling)

The owner ruled S5 (option b) on 2026-12-10. Step 1 is done; steps 2 onward
wait for the owner to approve the S5 design in the MADR, because it changes the
transport core.

1. Feasibility check, read-only: can the read side of the stdio transport emit a
   response frame for an inbound frame it rejects? ~~Locate the stdio read path.~~
   *Done 2026-12-10: the reader is `frameReader`, and `Failure.Emit` is reachable
   from it. Findings and the proposed design are in the MADR's S5 design table.* If it cannot, option (b) becomes a design change
   and needs its own MADR amendment before any code.
2. If the ruling is (a) keep terminating: document it in the MADR's
   consequences and add a characterization test that pins today's behaviour,
   so a future change is a decision and not an accident.
3. If the ruling is (b): red-first `TestMalformedParamsKeepTheConnection` for
   `ping`, `tools/list` and an unknown method, each with a string and an array;
   then the smallest change in the wire layer; then a plant that restores the
   termination.
4. Exit criterion: the ruling is recorded, and the matching test is green and
   caught by its plant.

## Rollback

Revert the commit. The change is one file plus a test file, with no migration
and no generated artefact. Reverting restores the rejection of a ping that
carries no params, and with it the gateway-side restart loop for any sub-server
built on this library.

## Completion Criteria

* S1 to S4 and S6 are pinned by tests that pass; S1 and S2 are shown failing on
  the unmodified tree. S5 has an owner ruling recorded and its matching test.
* Both plants are caught.
* `go test ./...` passes; `make check-records` and `make markdownlint` are clean.
* The execution record below states the commit, the verification output and
  what was not done (tagging, the consumer bump, S5), each by name.

## Execution Record

**2026-12-10, Phases 1 to 3, pass 1** (agent: gobble; the owner approved
execution and a commit and push to the default branch for the session).

* Phase 1, red first. `mcp/ping_params_test.go` was written and run on the
  unmodified tree: `TestLegacyPingWithoutParams` and
  `TestLegacyPingWithNullParams` failed with
  `ping rejected: code -32602: mcp: protocol error: canonical request rejected`;
  `TestMiddlewareRequestAbsentParams` failed with
  `ping with absent params: mcp: protocol error: middleware parameters`;
  `TestLegacyPingWithEmptyParams`, `TestLegacyPingWithMetaParams` and
  `TestAuxiliaryMethodsKeepRejectingAbsentParams` passed.
* Phase 2, the fix. `mcp/middleware_bridge.go`: a `ping` case calling
  `ownedOptionalMiddlewareRequest[p.JSONValue]`, `ownedMiddlewareRequestWith`
  (the old body, with an `optional` switch), and `paramsAbsent`.
  `ownedMiddlewareRequest` keeps its behaviour for every other caller. All six
  tests passed.
* Phase 3, plants (each restored and diff-verified). Plant 1, remove the `ping`
  case: `TestLegacyPingWithoutParams`, `TestLegacyPingWithNullParams` and
  `TestMiddlewareRequestAbsentParams` failed. Plant 2, apply the tolerance to
  the whole `default` branch: `TestMiddlewareRequestAbsentParams` failed with
  `resources/subscribe with absent params was accepted`; the wire test did not
  fail, as the deviation below predicts.
* Verification. `go test ./... -count=1` passed for every package on a remote
  windows/amd64 fleet host chosen by the load-aware picker (the contracttest
  package took 70 s); `golangci-lint run ./mcp/...` reported 0 issues;
  `make fmt-check vet`, `make check-records` and `make markdownlint` passed.

Deviations, 2026-12-10:

1. S6 gained a second test. The plan named one wire test. The methods that
   reach the `default` branch are rejected by an earlier layer when their
   params are absent, so a widened tolerance cannot be seen on the wire. The
   plan's own instruction (strengthen the test if the plant is not caught) was
   followed: `TestMiddlewareRequestAbsentParams` calls `middlewareRequest`
   directly. The MADR's S6 row names both.
2. This plan carried a wrong correction about `frameReader` (see Grounding
   Reference). It is fixed and annotated.
3. Phase 4 step 1 found that option (b) is a transport-core design change. The
   proposed design is in the MADR; steps 2 onward wait for the owner.

Not done, each by name: Phase 4 steps 2 to 4 (S5 implementation, awaiting design
approval); tagging a release; bumping `mcp-server-duckduckgo` to a release that
contains this fix; installing the rebuilt sub-server.
