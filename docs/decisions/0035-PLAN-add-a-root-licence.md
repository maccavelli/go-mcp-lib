---
status: in-progress
date: 2026-12-30
associated-madr: "0035-MADR-add-a-root-licence.md"
---

# Implement adding a root licence

Associated MADR: [0035-MADR-add-a-root-licence.md](0035-MADR-add-a-root-licence.md)

## Goal

`main` carries a root `LICENSE` and, under option A of row LI1, a root `NOTICE`, kept in place by the check LI5 chooses.
The commit is pushed, so go-schemagen's `0001-PLAN-shared-go-stdlib-schema-generator.md` Phase P3 can pin its
go-mcp-lib clone at it, and the release LI7 names carries the files in its module zip.

## Scope

In, each named by a MADR row (written for LI1 option A, LI5 option 1, LI6 option 1, LI7 option 1; a different ruling
changes the Files as the row says, recorded as a dated amendment before Phase 1):

* `LICENSE` (LI2), `NOTICE` (LI3).
* `protocol/license_test.go` with `TestLicenseAndNotice`, and its row in `tools/test-inventory.json` (LI5).
* `README.md`, a "Licence" section; `CHANGELOG.md` `[Unreleased]`, an "Added" entry and LI6's sentence (LI12, LI6).
* `docs/decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md`, a dated annotation on row FR08 (LI10).
* This PLAN's Execution Record.

Out: any `.go` file other than the test (LI4); SPDX lines; `go.mod` and `go.sum`; `cmd/mcpgen` (LI2: the root file
covers its zip); 0029 Phase 3's uncommitted files (`internal/transporthandle/`, `mcp/`); `docs/README.md` (the
coordinator lands the index rows); go-schemagen's own `NOTICE` and records (its P3, LI8).

## Grounding Reference

At `fb7357a` (`main`), read for the MADR on 2026-12-29:

* no `LICENSE`, `COPYING` or `NOTICE` at any directory level other than the four third-party licence files below; no `Copyright` or
  `SPDX-License-Identifier` line in any Go file; `README.md` and `CHANGELOG.md` without a licence statement;
* `go.mod` lines 5 to 20 (the dependency list); `cmd/mcpgen/go.mod` with no `require`;
* `schema/inputs/2026-07-28/schema.json` and `protocol/schema.json`, SHA-256 `907dcebce6aaeb16c21421ffef8c207093d88b9442fee340658a99cacb06b551`;
  `schema/inputs/2026-07-28/LICENSE.notice` and `tools/fixtures/conformance-LICENSE`, SHA-256
  `0382b0057770ca05e9c350a50aa3b1c1fea84da0bc81d723bf00b9aa841be58a`; `internal/validation/testdata/draft2020-12/LICENSE`
  and `internal/validation/testdata/formats/LICENSE` line 1 "Copyright (c) 2012 Julian Berman";
* `docs/decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` line 675 (FR08);
* `.github/workflows/verify.yml` lines 100, 102, 148, 180 (`pre-add-check`, `coverage-check`, `race`, `conformance`);
* `scripts/gate_common.py` lines 456 to 465 (`required_inventory`); `scripts/make_tasks.py` lines 18 to 30 (goals);
* `CHANGELOG.md` `[Unreleased]` ("These entries ship as `v0.3.0`");
* `golang.org/x/mod` v0.44.0 `zip/zip.go` lines 712 to 724 (root `LICENSE` added to a subdirectory module's zip);
* the fleet's Apache-2.0 `LICENSE`: 11,357 bytes, LF, SHA-256
  `c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4`;
* go-schemagen at `5a93252`: `0001-MADR-*` line 589 (S42); `0001-PLAN-*` lines 81, 499, 502 to 516, 676; `NOTICE`'s
  go-mcp-lib entry.

Phase 0 re-reads each at `HEAD`; drift is a dated deviation.

## Prerequisites

* The MADR is `accepted`: LI1, LI5, LI6 and LI7 ruled and quoted in it. This PLAN is approved, and the owner has said
  `proceed`, `execute the plan` or `do phase N`.
* 0029 Phase 3 is committed: `tools/test-inventory.json` (modified in its uncommitted work on 2026-12-29) is clean in
  the live tree. Until then Phase 1 does not start (LI7 option 1's cost). `CHANGELOG.md`'s `[Unreleased]` section is
  shared with the other `v0.3.0` streams; Phase 1 adds its line to whatever is there at `HEAD`.
* Work happens in a fresh scratch clone of `main`, as 0034 did; the live tree is not edited while another stream holds
  uncommitted files there.

## Implementation Steps

### Phase 0: re-ground (no write)

1. Re-read every line in the Grounding Reference at `HEAD`; record each as unchanged or drifted.
2. Re-check the facts the decided rows rest on: no licence file at the root; `git log --all --format='%an %cn'` shows
   one identity and no `Co-authored-by` trailer (LI9); `gh pr list --state all` is empty (LI9); each module in `go.mod`
   still carries the licence the MADR's table lists (LI11).
3. Confirm 0029 Phase 3's commit is on `main` and `git status --porcelain` in the scratch clone is empty.
4. Read the module key that `tools/test-inventory.json` uses for the root module, and the test's package path.

**Exit:** every cited line re-grounded; no open deviation.

### Phase 1: the files and the check (one commit, scratch clone)

1. `LICENSE`: copy the fleet's Apache-2.0 file byte for byte from a sibling repository at HEAD, then check with Python
   that its SHA-256 is `c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4` and it has no carriage return
   (LI2).
2. `NOTICE` (LI3), LF, in this shape:

   ```text
   go-mcp-lib
   Copyright 2026 The go-mcp-lib authors.

   This product is licensed under the Apache License, Version 2.0; see LICENSE.

   It contains material from the sources below, each under its own terms.

   - The Model Context Protocol specification schema, revision 2026-07-28:
     schema/inputs/2026-07-28/schema.json, its copy protocol/schema.json, and the
     Go code generated from it in protocol/. Terms: schema/inputs/2026-07-28/LICENSE.notice
     (a transition from the MIT License to the Apache License, Version 2.0).
   - JSON-Schema-Test-Suite: internal/validation/testdata/draft2020-12/ and
     internal/validation/testdata/formats/. MIT License, Copyright (c) 2012 Julian
     Berman; the text is in each directory's LICENSE.
   - The MCP conformance requirements: tools/fixtures/conformance-requirements-2026-07-28.yaml.
     Terms: tools/fixtures/conformance-LICENSE.
   ```

3. `protocol/license_test.go`, `TestLicenseAndNotice` (LI5): reads `../LICENSE` and requires the pinned SHA-256; reads
   `../NOTICE` and requires the copyright line and each entry's paths, and that each path exists under the root. Each
   failure is a `t.Errorf` naming the file and the case, and the test goes on to the next. Add its row to
   `tools/test-inventory.json` under the root module's key.
4. `README.md`: a "Licence" section, two sentences: the licence, and that `NOTICE` lists third-party material.
5. `CHANGELOG.md` `[Unreleased]`, under "Added": "`LICENSE` (Apache License 2.0) and `NOTICE` at the repository root.
   Releases before this one carry no licence file; use this release or a later one." (LI6, LI12)
6. The FR08 annotation in `0016-MADR-*`: "*(2026-12-29: for the repository root, replaced by
   [0035-MADR-add-a-root-licence.md](0035-MADR-add-a-root-licence.md) row LI10; the `fleet/` module's licence is
   unchanged.)*"
7. Plants, each on its own scratch copy, never in the clone: PL-LI1 `LICENSE` deleted; PL-LI2 one byte of `LICENSE`
   changed; PL-LI3 the JSON-Schema-Test-Suite entry removed from `NOTICE`; PL-LI4 `tools/fixtures/conformance-LICENSE`
   renamed. Each must make `go test ./protocol -run '^TestLicenseAndNotice$'` fail with a message naming its case.
8. The Execution Record: each step's result and the gates' output.

**Rows:** LI2, LI3, LI4, LI5, LI6, LI10, LI12.
**Gates:** `go test ./protocol` on this macOS machine (a single package); `make pre-add-check` through
`run-on-host --need any --no-wsl` (it runs the module's tests, a heavy run); `make check-records`;
`make markdownlint`; `make inventory-check`; `go mod tidy -diff` in both modules (no change); the pre-add identifier
scan (`scripts/scan_identity.py`); `git diff --name-only` lists only the Scope's files.
**Exit:** no blocker; every row of the phase tested; PL-LI1 to PL-LI4 caught; the commit made with
`git commit --no-edit` by whoever holds the commit word.

### Phase 2: release note and hand-off

1. The commit reaches `origin/main` with the next push the owner authorises (LI7 option 1: before or with the `v0.3.0`
   push that 0032 U31 and 0029 own). It is in that push's three-host run; no separate run.
2. After the `v0.3.0` tag: `go mod download -json github.com/maccavelli/go-mcp-lib@v0.3.0`; a Python read of the zip's
   file list shows `LICENSE` and `NOTICE`. `gh repo view --json licenseInfo` names the Apache License 2.0.
3. Hand-off to go-schemagen, through the coordinator: the commit hash that carries `LICENSE`, and LI8's attribution
   (go-schemagen's `NOTICE` go-mcp-lib entry states Apache-2.0, reproduces "Copyright 2026 The go-mcp-lib authors.",
   drops "No code is taken from it before…", and names the MCP schema entry for the `protocol/` goldens). go-schemagen's
   P3 re-ground pins its clone at that commit or later. The coordinator closes its 2026-12-22 follow-up.

**Exit:** the commit is on `origin/main`; the carrying tag's zip holds both files; the hand-off is sent.

## Verification

| Row | Check | Plant |
| :--- | :--- | :--- |
| LI2 | `TestLicenseAndNotice`, the SHA-256 case | PL-LI1, PL-LI2 |
| LI3 | `TestLicenseAndNotice`, the entry and path cases | PL-LI3, PL-LI4 |
| LI4 | `git diff --name-only` of the Phase 1 commit | none (a read) |
| LI5 | the four plants caught | PL-LI1 to PL-LI4 |
| LI6, LI12 | `CHANGELOG.md` and `README.md` read; `make markdownlint` | none (a read) |
| LI7 | Phase 2 step 2's zip read | none (a read after the tag) |
| LI9, LI11 | Phase 0 step 2 | none (a read) |
| LI10 | FR08's annotation; `make check-records` | none (a read) |
| LI8 | go-schemagen's S42 gate, in go-schemagen | go-schemagen's own plant |

## Rollback

Before the push: drop the commit in the scratch clone; nothing else changed. After the push: a revert commit removes
the files, but the grant already made for the pushed commit and any tag that carries it cannot be withdrawn, so a
rollback after the push only stops later commits from carrying the licence. A wrong `NOTICE` entry is fixed forward.

## Completion Criteria

* `LICENSE` and `NOTICE` on `origin/main`, with the bytes and entries the MADR decides.
* `TestLicenseAndNotice` in the inventory and green on every host of the release run; its four plants caught.
* The carrying release's module zip lists both files.
* go-schemagen has the commit hash and LI8's attribution.

## Execution Record

Not started. Phase 0 begins after the owner's word.

Prerequisite note (2026-12-29): Phase 1 waits for 0029 Phase 3's commit, because that commit holds the shared
`tools/test-inventory.json` that LI5's row is added to. Owner rulings LI1, LI5, LI6 and LI7 (all recommended options) are
recorded in the MADR; this PLAN's Scope is unchanged. The PLAN stays `proposed` until the owner approves it.

### 2026-12-30: Phases 0 and 1

Owner approval: "Approve, build after 0029 P3". 0029 Phase 3 is committed (`8d75a52`).

Phase 0, at `8d75a52`: the Grounding Reference lines and hashes are unchanged; no licence file at the root; one author
and committer identity, no `Co-authored-by` trailer, no pull request; the `go.mod` modules carry the licences the
MADR lists; `tools/test-inventory.json` keys the root module `runtime`.

Two departures from this PLAN's text, both on the brief that carried the approval:

* The work was done in the live tree, not a scratch clone: no other stream held uncommitted files there.
* The two 0035 rows in `docs/README.md` land in this commit; Scope had left them to the coordinator.

Phase 1:

* Red first: with the test written and neither file present, `go test ./protocol -run '^TestLicenseAndNotice$'` exited
  1 with "LICENSE: open ../LICENSE: no such file or directory" and the same for `NOTICE`. With both files it passed.
* `LICENSE`: copied from a sibling repository; SHA-256 as pinned, no carriage return. It is the text at
  <https://www.apache.org/licenses/LICENSE-2.0.txt> without that file's leading empty line.
* Plants, each on its own scratch copy, with an unchanged control that passed: PL-LI1 ("LICENSE: open"), PL-LI2
  ("LICENSE: SHA-256"), PL-LI3 ("entry JSON-Schema-Test-Suite ... not named"), PL-LI4 ("path
  tools/fixtures/conformance-LICENSE: stat"), and two more: `NOTICE` deleted, and its copyright line altered. All
  failed with their case named.
* The test pins `LICENSE` byte for byte; of `NOTICE` it checks the copyright line and each entry's paths, not the rest
  of the prose, as step 3 gives it.

Gates, all on this macOS machine unless said:

* `make test` in the heavy queue: exit 0.
* `make pre-add-check`: first on the native Windows laptop, exit 2: that machine lacks the pinned linter and Revive,
  and generator tests failed on module lookups with `GOPROXY=off`. Run again here in the heavy queue: exit 0.
* `make check-records markdownlint inventory-check`: exit 0. `go mod tidy -diff` in both modules: no change.
