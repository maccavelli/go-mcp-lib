---
status: proposed
date: 2026-12-19
associated-madr: "0026-MADR-answer-malformed-params-without-ending-the-session.md"
---

# Implement answering malformed params without ending the session

Associated MADR: [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md)

## Goal

A server connection answers an inbound request whose `params` is neither an
object nor null with an error response and keeps the connection; a
notification with such `params` is dropped. Every other rejection keeps ending
the connection.

## Scope

In: the inbound frame reader of `internal/transporthandle` (the rejection
class, the lenient `id` decode, the reply path), its tests, and this pair with
its rows in `docs/README.md`. The exact files are named by the design review;
none is changed before it.

Out: the client-direction reader and the HTTP/SSE reader's behaviour (S5f);
every other rejection class (S5e); any exported API.

This phase was 0019's Phase 4, moved here on 2026-12-19 by the owner's ruling
on 0019's row R19, verbatim: "Move S5 to a new pair 0026 (Recommended)". Its
steps are carried as 0019 had them.

## Grounding Reference

Re-verify at HEAD before the first edit; record any drift as a deviation.

* `internal/transporthandle/era.go:207-213` (`check`) and
  `internal/transporthandle/policy.go:70-77` (`envelope.Params` is a map), the
  rejection site.
* `internal/transporthandle/io.go:49-54` builds the stdio reader with
  `newFrameReader`; `internal/transporthandle/stream.go:163-228`
  (`frameReader.Read`) turns a rejected frame into `Failure.Fail`, which ends the
  connection. The same reader serves stdio, command and HTTP/SSE (0019's
  correction of 2026-12-10).
* `internal/transporthandle/emission.go:51` (`Failure.Emit`), the reply path
  the reader can reach.

## Prerequisites

* The owner approves the S5 design (MADR rows S5a to S5g, including the code
  S5a uses) and accepts the MADR.
* The hub lifts 0024 V35's pause for this work.
* This PLAN is approved and the owner says `proceed`, `execute the plan` or
  `do phase 1`.
* Tests use pipes and an in-process server only.

## Phase 1 — S5: a malformed `params` must not end the session (blocked on the owner's design approval)

The owner ruled S5 (option b) on 2026-12-10. Step 1 is done; steps 2 onward
wait for the owner to approve the S5 design in the MADR, because it changes the
transport core.

1. Feasibility check, read-only: can the read side of the stdio transport emit a
   response frame for an inbound frame it rejects? *Done 2026-12-10 (as 0019
   Phase 4 step 1): the reader is `frameReader`, and `Failure.Emit` is reachable
   from it. Findings and the proposed design are in the MADR's S5 design table.*
   If it cannot, option (b) becomes a design change and needs its own MADR
   amendment before any code.
2. Re-ground the cited lines at HEAD, and settle S5g with a read-only probe:
   does the writer's `limits.message` admit an error response on a legacy
   session? A no is a MADR amendment before code. *(Added 2026-12-19 at the
   move: S5g names "the feasibility probe in the plan", which 0019's Phase 4
   did not list as a step.)*
3. If the ruling were (a) keep terminating: document it in the MADR's
   consequences and add a characterization test that pins today's behaviour.
   *Not taken: the ruling is (b); kept as 0019 had it.*
4. The ruling is (b): red-first `TestMalformedParamsKeepTheConnection` for
   `ping`, `tools/list` and an unknown method, each with a string and an array;
   `TestMalformedNotificationParamsAreDropped` (S5c); a characterization test
   for S5d; then the smallest change in the wire layer; then a plant that
   restores the termination.
5. Exit criterion: no blocker; every decided row has a green test; the plant is
   caught; S5e and S5f's existing contract tests stay green.

## Verification

* The new tests fail on the unmodified tree and pass after the change.
* The plant (restoring the termination) fails `TestMalformedParamsKeepTheConnection`.
* Suite runs go through `run-heavy` or `run-on-host`, one heavy run per host;
  new goroutine or timer tests run `-race -count=50` with `GOMAXPROCS=2` on
  this macOS machine and the Linux machine.

## Rollback

Revert the commit; the reader returns to ending the connection on any envelope
decode failure. No migration, no exported API. Nothing is released by this
plan; a release that carries it is another record's.

## Completion Criteria

* The owner approved the S5 design (S5a to S5g) and accepted the MADR.
* Every decided row has a test that failed on the unmodified tree and passes
  after the change; the plant is caught; S5e and S5f's contract tests are green.
* The execution record holds each pass's output, numbered, and what was not
  done.

## Execution Record

**2026-12-19, record move** (records only). Created from 0019's row S5, its
S5 design and its Phase 4, carried word for word, by the owner's ruling on
0019's R19. Phase 1 step 1 was done under 0019 on 2026-12-10; nothing else has
run.
