---
status: accepted
date: 2026-12-29
decision-makers: repository owner (rulings LI1, LI5, LI6 and LI7 on 2026-12-29)
consulted: "go-schemagen's `0001-MADR-shared-go-stdlib-schema-generator.md` row S42 and its `0001-PLAN-shared-go-stdlib-schema-generator.md` (Prerequisites, Phase P3, follow-on records); go-schemagen's `NOTICE`; this repository's `0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` row FR08 and `0002-MADR-build-schema-driven-mcp-framework.md`; the `LICENSE` and `NOTICE` files of the licensed fleet repositories; the licence files of every module in `go.mod`; `golang.org/x/mod` v0.44.0 `zip/zip.go` and `modfile/rule.go`"
informed: "the go-schemagen stream (0001 P3 waits on this record); the 0029, 0032 and 0034 streams (the `v0.3.0` release)"
---

# Add a root licence so go-mcp-lib's code can be reused and lifted

## Context and Problem Statement

go-mcp-lib carries no licence. At `fb7357a` there is no `LICENSE`, `COPYING` or `NOTICE` at the root or in any
module directory; no Go file carries a copyright or SPDX line; `go.mod` has no licence field (the `go.mod` grammar has
none: `golang.org/x/mod` v0.44.0 `modfile/rule.go` parses only `go`, `toolchain`, `module`, `godebug`, `require`,
`exclude`, `replace`, `retract`, `tool` and `ignore`); `README.md` and `CHANGELOG.md` say nothing about a licence, and
there is no `CONTRIBUTING` file. The repository is public on GitHub, which reports no licence for it (`gh repo view`:
`"licenseInfo":null,"visibility":"PUBLIC"`). Four tags are published without one: `v0.1.0`, `v0.2.0`, `v0.2.1` and
`fleet/v0.1.0`. Without a licence, nobody other than the copyright holder has a grant to copy, modify or redistribute
the code.

The licence files that *are* in the tree belong to third-party material:

* `schema/inputs/2026-07-28/LICENSE.notice`: the MCP specification repository's notice (a transition from the MIT
  License to Apache-2.0, documentation under CC-BY-4.0), beside the vendored `schema.json`. `protocol/schema.json` is a
  byte-identical copy of that schema (SHA-256 `907dcebc…` for both), and `protocol/*.go` is generated from it by mcpgen.
* `internal/validation/testdata/draft2020-12/LICENSE` and `internal/validation/testdata/formats/LICENSE`: the
  JSON-Schema-Test-Suite's MIT licence ("Copyright (c) 2012 Julian Berman"), beside the vendored corpus.
* `tools/fixtures/conformance-LICENSE`: byte-identical to the MCP notice above (SHA-256 `0382b005…` for both), beside
  `tools/fixtures/conformance-requirements-2026-07-28.yaml`.

### Why go-schemagen needs it

go-schemagen is Apache-2.0 with a `NOTICE`, by the owner's ruling of 2026-12-22, "Apache-2.0 + NOTICE (Recommended)"
(go-schemagen `0001-MADR-shared-go-stdlib-schema-generator.md` row S42, line 589 at go-schemagen `5a93252`). Its Phase
P3 *lifts* go-mcp-lib code, that is, copies and adapts it:

* `cmd/mcpgen/internal/publish` (`engine.go`, `journal.go`, `io.go` and their tests) into go-schemagen's
  `output/publish`, "with upstream headers";
* `cmd/mcpgen`'s `check.go`, `recovery.go`, `publication.go` and the `recover` and `inspect` commands into its `cli`;
* `profile`, `sdkmap`, `ownership`, `emit/artifacts.go` "and any others the inventory names" as a test-only plug-in
  under `internal/parity/mcp`, and go-mcp-lib's generated `protocol/` files as parity goldens

(go-schemagen `0001-PLAN-shared-go-stdlib-schema-generator.md` lines 502 to 516). Copying another author's code needs a
grant, and an Apache-2.0 work that includes copied code must carry that code's attribution. Row S42 therefore says:
"go-mcp-lib has no root `LICENSE` today, so go-mcp-lib's own record adds an Apache-2.0 `LICENSE` before any of its code
is lifted". The PLAN makes it P3's entry: "go-mcp-lib's `LICENSE` record is pushed. The go-mcp-lib clone moves to that
commit or a later one" (line 499; also Prerequisites, line 81, and the follow-on table, line 676: "go-mcp-lib | add an
Apache-2.0 root `LICENSE` | none; can be written now | S42"). go-schemagen's `NOTICE` already names go-mcp-lib and says
"No code is taken from it before it carries an Apache License, Version 2.0 LICENSE of its own." go-mcp-lib's adoption of
go-schemagen in mcpgen (adoption 2 in the same table, line 680) also waits for "the `LICENSE` seam".

### Owner rulings

* 2026-12-22 (go-schemagen S42, quoted above): "Apache-2.0 + NOTICE (Recommended)". It decides go-schemagen's licence;
  its text names Apache-2.0 for go-mcp-lib's file too, but go-mcp-lib's licence is this repository's decision (row LI1).
* 2026-12-29, on the go-schemagen assessment's item B2: "P4 first (Recommended)". The option read: "approve P4 to run
  after 0005, FM4 and the test-suite record; write the go-mcp-lib LICENSE record now so P3 can follow". The owner then
  chose to start the record drafts the same day. This record is that draft.
* 2026-12-13 (`0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` row FR08, line 675): "Root LICENSE, checked in
  the zip (Recommended)", for the `fleet/` module moved to magictools: "go-mcp-lib has no `LICENSE` (root or `fleet/`)
  and adds none". This record changes the last clause for the root (row LI10).

### What the fleet uses

Thirteen sibling repositories were read at HEAD. Nine carry a licence, and all nine use Apache-2.0. None uses SPDX
lines (searched in go-schemagen and gobble-cli at HEAD: none), and no `go.mod` carries one. Neither the coordinator's `fleet/rulings.md` nor the
organisation's records state a licence standard (searched for "licen", "apache" and "spdx": no ruling), so the
convention is de facto.

| Repository | Root licence files at HEAD |
| :--- | :--- |
| go-schemagen | `LICENSE` Apache-2.0 (acp-go-sdk2's copy, appendix line "Copyright 2025 Coder Technologies, Inc."); `NOTICE` ("Copyright 2026 The go-schemagen authors.", one entry per lifted source) |
| acp-go-sdk2 | `LICENSE` Apache-2.0, the same bytes as go-schemagen's |
| go-llmprovider-sdk | `LICENSE` Apache-2.0; `NOTICE`; `LICENSE.models.dev` (MIT, third-party data) |
| gobble-cli | `LICENSE` Apache-2.0; `NOTICE` ("Copyright 2026 the gobble authors", then each copied or derived source with its licence) |
| mcp-server-magictools, go-shared, go-tui-lib, go-selfupdate-lib, magic-cli-remote | `LICENSE` Apache-2.0 |
| go-mcp-lib, mcplib, mcp-server-duckduckgo, mcp-server-recall | none |

Seven of the Apache-2.0 files (go-llmprovider-sdk, gobble-cli, mcp-server-magictools, go-shared, go-tui-lib,
go-selfupdate-lib, magic-cli-remote) are byte-identical: 11,357 bytes, LF, SHA-256 beginning `c71d239df91726fc`, the
Apache text with its appendix left as the template ("Copyright [yyyy] [name of copyright owner]").

### What the dependencies require

No dependency is vendored (no `vendor/` directory); consumers fetch each one through the module system with its own
licence. From each module's `LICENSE` in the module cache:

| Module | Licence |
| :--- | :--- |
| `github.com/modelcontextprotocol/go-sdk` v1.9.1 | transition notice: new contributions Apache-2.0, unconsented earlier contributions MIT; both texts in one file |
| `github.com/google/jsonschema-go` v0.4.3 | MIT |
| `github.com/santhosh-tekuri/jsonschema/v6` v6.0.3 | Apache-2.0 |
| `github.com/yosida95/uritemplate/v3` v3.0.2 | BSD-3-Clause |
| `golang.org/x/sys` v0.41.0, `x/oauth2` v0.35.0, `x/sync` v0.20.0, `x/text` v0.14.0, `x/time` v0.15.0 | BSD-3-Clause |
| `github.com/segmentio/asm` v1.1.3, `github.com/segmentio/encoding` v0.5.4 | MIT |

`cmd/mcpgen`'s own `go.mod` requires nothing. No file in the tree says it was copied or adapted from go-sdk (searched
for "adapted from", "copied from", "derived from", "ported from", "taken from"), and `go.mod` has no `replace`, so no
go-sdk code is carried here. `0002-MADR-build-schema-driven-mcp-framework.md` line 127 records ACP's Apache-2.0 licence
and "Architectural reuse is the initial approach. Any later source reuse must retain applicable notices and record
provenance."

### Who holds the copyright

All 98 commits on every ref at `fb7357a` are authored and committed by one identity, the owner's, and none carries a
`Co-authored-by` trailer. The repository has had no pull requests (`gh pr list --state all`: none). The owner can
therefore license the whole tree without anyone else's consent. Commits written by agents were committed under the
owner's identity at the owner's direction; this record does not decide any legal question about such authorship.

### How a Go module carries the file

The module zip the proxy serves is built from the module's directory. For a module in a subdirectory with no `LICENSE`
of its own, the root `LICENSE` is added to the zip (`golang.org/x/mod` v0.44.0 `zip/zip.go` lines 712 to 724, which
note the method "is copied from" `cmd/go/internal/modfetch`). Only a file named exactly `LICENSE` is copied that way;
`NOTICE` is not. So one root `LICENSE` covers `github.com/maccavelli/go-mcp-lib/cmd/mcpgen` too.

*Unverified here:* pkg.go.dev shows a module's documentation only when it detects a redistributable licence. That is
pkg.go.dev's published policy as remembered, not checked against a file or a live page for this record.

## Decision Drivers

* **go-schemagen's P3** cannot start until go-mcp-lib's code carries a licence that lets it be copied into an
  Apache-2.0 work, with known attribution (go-schemagen S42).
* **Compatibility with the dependencies**: the licence must not conflict with MIT, BSD-3-Clause or Apache-2.0
  dependencies, or with go-sdk's mixed MIT and Apache-2.0 terms.
* **Compatibility with the fleet**: code moves between fleet repositories (acp-go-sdk2 into go-schemagen, go-mcp-lib
  into go-schemagen, go-schemagen back into go-mcp-lib's mcpgen at adoption 2). One licence across them keeps each move
  a copy with attribution, not a relicensing question.
* **Consumer clarity**: a public module with no licence gives its consumers (duckduckgo, magictools, recall) no grant;
  the licence must be machine-detectable (exact file name, standard text).
* **Attribution for copied code**: third-party material already in the tree (the MCP schema and the code generated from
  it, the JSON-Schema-Test-Suite corpus, the conformance requirements) must stay attributed, and code copied out of this
  repository must carry this repository's attribution.
* **Low upkeep**: one file, a check that it stays, no per-file headers to maintain.

## Considered Options

* Apache License 2.0, with a `NOTICE` (option A)
* MIT License (option B)
* BSD 3-Clause License (option C)

The choice among them is row LI1, decided by the owner on 2026-12-29 (option A). Rows LI2 to LI4 are written for option A;
under B or C they would change as each row says.

## Decision Outcome

Decided (owner, 2026-12-29): "Apache-2.0 + NOTICE (Recommended)", option A. Apache License 2.0 with a `NOTICE`, because it
matches every licensed repository surveyed, it is what go-schemagen's S42 and its `NOTICE` already assume (so go-schemagen
needs no record change), it carries an explicit patent grant, and it gives the third-party material a `NOTICE` to live in.
Rows LI5, LI6 and LI7 are decided by the owner the same day (see the state table and "Rulings" below).

### State table

| ID | Condition or subject | Status | Outcome | Test or check |
| :--- | :--- | :--- | :--- | :--- |
| LI1 | Which licence the repository carries | decided (owner, 2026-12-29) | A Apache-2.0 with `NOTICE`; ruling quoted under "Rulings" below | the owner's ruling, quoted here |
| LI2 | The licence file: name, place, text | decided (for option A) | One file named exactly `LICENSE` at the root; none in `cmd/mcpgen` (the zip rule above covers it). Its bytes equal the seven fleet repositories' Apache-2.0 file (SHA-256 beginning `c71d239df91726fc`, 11,357 bytes, LF, template appendix). go-schemagen's copy is not used: its appendix line names Coder Technologies, which holds no copyright here. *Under B or C:* the SPDX list's canonical text with "Copyright (c) 2026 The go-mcp-lib authors" | LI5's check: the file exists and its SHA-256 is the pinned one. Plants: file deleted; one byte changed |
| LI3 | `NOTICE` and attribution for material in the tree | decided (for option A) | A root `NOTICE`: "go-mcp-lib", "Copyright 2026 The go-mcp-lib authors." (first commit 2026-11-22; the go-schemagen and gobble form), a line that the product is Apache-2.0 (see `LICENSE`), then one entry per third-party source in the tree: the MCP specification schema (`schema/inputs/2026-07-28/`, its copy `protocol/schema.json` and the code generated from it in `protocol/`; terms in `schema/inputs/2026-07-28/LICENSE.notice`); the JSON-Schema-Test-Suite (MIT, "Copyright (c) 2012 Julian Berman"; `internal/validation/testdata/draft2020-12/` and `formats/`, each with its `LICENSE`); the MCP conformance requirements (`tools/fixtures/conformance-requirements-2026-07-28.yaml`, terms in `tools/fixtures/conformance-LICENSE`). Dependencies are not listed: none is copied. *Under B or C:* no `NOTICE`; the same entries go into a README "Licence" section | LI5's check: `NOTICE` exists, names each entry, and each path it names exists. Plants: one entry removed; one named path renamed |
| LI4 | SPDX lines and per-file headers | decided | None. `go.mod` has no licence field to set (grammar above). No Go file gains an SPDX or copyright line: the fleet uses none, and no existing file has one. The root `LICENSE` and `NOTICE` are the whole statement | Phase 1's `git diff --name-only` names no `.go` file except LI5's test |
| LI5 | A check that the files stay | decided (owner, 2026-12-29) | A: a Go test in the root module, `protocol.TestLicenseAndNotice`; ruling quoted under "Rulings" below | the chosen check, seen failing on its plants |
| LI6 | The tags already published without a licence | decided (owner, 2026-12-29) | A forward only, stated in `CHANGELOG.md`; ruling quoted under "Rulings" below | the chosen outcome, read in `CHANGELOG.md` or in `git tag` |
| LI7 | Which release carries the licence | decided (owner, 2026-12-29) | A `v0.3.0`; ruling quoted under "Rulings" below | the release's module zip holds `LICENSE` and `NOTICE` (Phase 2) |
| LI8 | go-schemagen's use of go-mcp-lib code | decided (go-schemagen S42, owner 2026-12-22; its P3 file list) | Under option A, go-schemagen may copy the files its P3 lists (above) into its Apache-2.0 tree. go-mcp-lib's files carry no headers, so there are none to keep; attribution travels by `NOTICE`: go-schemagen's go-mcp-lib entry names Apache-2.0 and reproduces this `NOTICE`'s copyright line (Apache-2.0 section 4(d)), and, because P3 copies the generated `protocol/` files as goldens, it also names the MCP schema entry. go-schemagen makes those edits in its own tree at P3; this repository changes nothing for them. *Under B or C:* go-schemagen's S42 and `NOTICE` text need a go-schemagen amendment first | go-schemagen's S42 gate (`scripts/check_module.py`: `NOTICE` names each lifted source); not run here |
| LI9 | Existing contributors | decided (facts above) | One copyright holder, the owner; no consent from anyone else is needed. No contributor licence agreement or sign-off rule is adopted: none is needed while the owner is the only committer. A first outside contribution would need its own record | `git log --all --format='%an %cn'` at Phase 0 still shows one identity; `gh pr list --state all` still empty |
| LI10 | `0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` row FR08 ("go-mcp-lib … adds none") | decided (owner, 2026-12-29, the B2 ruling quoted above) | FR08 stands for the `fleet/` module, whose licence is magictools' `LICENSE`. For the root, this record replaces "adds none". Phase 1 adds a dated annotation to FR08 pointing here; FR08's text is not rewritten | `make check-records`; FR08's row carries the annotation |
| LI11 | Compatibility with the dependencies | decided (facts above) | MIT, BSD-3-Clause and Apache-2.0 dependencies, and go-sdk's mixed terms, each permit use by a library under A, B or C. go-mcp-lib redistributes no dependency source, so it adds no dependency notice; a consumer that ships a binary carries its dependencies' notices itself | none; a read of each module's `LICENSE` at Phase 0, re-done when `go.mod` changes |
| LI12 | Where a reader learns the licence | decided | `README.md` gains a short "Licence" section naming the licence and `NOTICE`; `CHANGELOG.md` `[Unreleased]` gains an "Added" line for `LICENSE` and `NOTICE` (and LI6's sentence) | read at Phase 1; `make markdownlint` |

### Rulings

The owner ruled each question on 2026-12-29. Each ruling is quoted verbatim with the option it chose; the option text
below is the record's, unchanged from when it was open.

**LI1. Which licence?** Ruling (2026-12-29): "Apache-2.0 + NOTICE (Recommended)". Outcome: option 1 (Apache-2.0 with `NOTICE`).

1. *Recommended:* **Apache-2.0 with `NOTICE`.** Matches all 9 licensed repositories surveyed and go-schemagen's S42,
   `NOTICE` and P3 entry as written; explicit patent grant; a `NOTICE` for the third-party entries. Cost: `LICENSE`,
   `NOTICE` and a README section; a redistributor of go-mcp-lib must keep `NOTICE` (section 4(d)), and `NOTICE` needs
   an entry whenever third-party material is added.
2. **MIT.** Shortest text; matches google/jsonschema-go and the segmentio modules. Cost: no patent grant; no fleet
   repository uses it; go-schemagen must amend S42, its `NOTICE` entry and its P3 entry before P3 (a go-schemagen
   record pass); the third-party entries move to the README.
3. **BSD-3-Clause.** Matches the `golang.org/x` modules and uritemplate. Cost: as MIT, plus a non-endorsement clause
   and no precedent anywhere in the fleet.

**LI5. Should a check keep `LICENSE` and `NOTICE` in place?** Ruling (2026-12-29): "Test in make test (Recommended)". Outcome: option 1 (`protocol.TestLicenseAndNotice`); its `tools/test-inventory.json` row waits for 0029 Phase 3's commit.

1. *Recommended:* **a Go test in the root module**, `protocol.TestLicenseAndNotice` in `protocol/license_test.go`
   (`protocol/` holds the schema copy the `NOTICE` names, and no 0029 file is there): `../LICENSE` exists with the
   pinned SHA-256; `../NOTICE` exists, names each entry of LI3, and each path it names exists. It runs in `make test`,
   so in `make pre-add-check` and in CI's `make pre-add-check` step on every operating system. Cost: one test file, one
   `tools/test-inventory.json` row (that file is in 0029 Phase 3's uncommitted work, so Phase 1 waits for that commit),
   four plants.
2. **a Python check run by `make inventory-check`** (`scripts/gate.py inventory`), with a selftest. Cost: a script and
   its test; `.github/workflows/verify.yml` runs `pre-add-check`, `coverage-check`, `race` and `conformance`, not
   `inventory-check`, so CI would not run it.
3. **no check.** Cost: none now; a deleted or edited `LICENSE`, or new third-party material without a `NOTICE` entry,
   goes unnoticed until someone reads the files (go-schemagen's P3 re-ground would catch only a missing `LICENSE`).

**LI6. What about `v0.1.0`, `v0.2.0`, `v0.2.1` and `fleet/v0.1.0`, published with no licence?** Ruling (2026-12-29): "Forward only (Recommended)". Outcome: option 1 (forward only; a `CHANGELOG.md` sentence).

1. *Recommended:* **forward only.** The licence applies from the commit that adds it. `CHANGELOG.md` says the earlier
   tags carry no licence file and consumers should take the first release that does (which go-sdk v1.9 users must take
   anyway: `v0.3.0`, per the CHANGELOG's pairing note). Cost: one sentence; the earlier zips stay unlicensed on the
   proxy (zips are immutable). `fleet/v0.1.0`'s code now lives in magictools under magictools' `LICENSE` (FR08).
2. **forward, plus a written grant**: a `CHANGELOG.md` paragraph in which the owner, as sole author, grants the same
   licence for the earlier tags. Cost: one paragraph; tools that read the zip still see no licence in those versions.
3. **patch tags carrying the file**: `v0.2.2` from `v0.2.1` with `LICENSE` and `NOTICE` added. Cost: a release
   branch, a three-host run and macOS CI for a tag, and a version nobody needs (go-sdk v1.9 already requires
   `v0.3.0`).

**LI7. Which release carries it?** Ruling (2026-12-29): "v0.3.0 (Recommended)". Outcome: option 1 (`v0.3.0`).

1. *Recommended:* **`v0.3.0`**, already in flight (0032 U31: tagged after 0029's Phases 3 to 5). The Phase 1 commit
   lands on `main` before the tag and is in its pre-push three-host run, which runs anyway. go-schemagen's P3 needs only
   the commit pushed, not the tag. Cost: one more commit in `v0.3.0`; Phase 1 waits for 0029 Phase 3's commit, whose
   uncommitted work holds `tools/test-inventory.json`, and shares `CHANGELOG.md`'s `[Unreleased]` section with the
   other `v0.3.0` streams.
2. **`v0.4.0`**, with 0030 and 0031. Cost: `v0.3.0` ships to consumers without a licence; go-schemagen's P3 can still
   start once the commit is pushed.
3. **a patch `v0.3.1`** right after `v0.3.0`. Cost: an extra tag with its own three-host run and macOS CI for a change
   with no code; `v0.3.0` stays unlicensed.

## Consequences

* Good, because go-schemagen's P3 entry can be met: once the commit is pushed, its mcpgen lift has a grant and a
  `NOTICE` to attribute.
* Good, because consumers of a public module get an explicit grant, and the module zip (root and `cmd/mcpgen`) carries
  it.
* Good, because the third-party material already in the tree gets a single place that says what it is and under which
  terms.
* Good, because under option A every licensed repository surveyed has the same licence, so code moving between them is
  a copy with attribution.
* Neutral, because the tags already published keep no licence file whatever LI6 decides; only option C of LI6 adds one
  to that line.
* Bad, because under option A `NOTICE` must be maintained: new vendored or copied material needs an entry (LI5's check
  catches a stale path, not a missing entry for new material).
* Bad, because under LI5 option 1 the change waits for 0029 Phase 3's commit, whose uncommitted work holds
  `tools/test-inventory.json`.

### Confirmation

* `LICENSE` exists at the root of `main` with the pinned SHA-256; `NOTICE` exists with LI3's entries (LI5's check, or
  a read if LI5 is "no check").
* `git diff --name-only` of the Phase 1 commit lists only the PLAN's Files.
* After the carrying tag: `go mod download -json github.com/maccavelli/go-mcp-lib@<tag>`, then a read of the zip's file
  list with Python: `LICENSE` and `NOTICE` are in it.
* `gh repo view --json licenseInfo` names Apache License 2.0 (or LI1's choice) once `main` is pushed.
* go-schemagen's P3 re-ground records the go-mcp-lib commit that carries `LICENSE`, and its `NOTICE` gate passes.

## More Information

* Implementation: [0035-PLAN-add-a-root-licence.md](0035-PLAN-add-a-root-licence.md).
* Licence text source (added 2026-12-30): <https://www.apache.org/licenses/LICENSE-2.0.txt>, retrieved
  2026-12-30 (11,358 bytes, SHA-256 beginning `cfc7749b96f63bd3`). Row LI2's 11,357-byte fleet file is that text
  without its leading empty line, checked byte for byte.
* go-schemagen: `0001-MADR-shared-go-stdlib-schema-generator.md` (row S42) and
  `0001-PLAN-shared-go-stdlib-schema-generator.md` (Prerequisites, Phase P3, follow-on records), in the go-schemagen
  repository.
* This repository: [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
  row FR08; [0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](0032-MADR-move-the-go-sdk-pin-to-1-9-1.md) row U31 (the
  `v0.3.0` vehicle).
* The coordinator's follow-up of 2026-12-22 ("go-mcp-lib has no LICENSE file; Apache-2.0 is needed before
  go-schemagen P3 lifts mcpgen code") closes when Phase 1's commit is pushed.
