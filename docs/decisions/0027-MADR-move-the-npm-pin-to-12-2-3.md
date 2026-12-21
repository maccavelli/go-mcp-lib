---
status: accepted
date: 2026-12-21
decision-makers: repository owner
consulted: "this repository at 93a5d1f (main), read only; GitHub Actions run 49642014806 of verify on 23c8bca (its log, read only); go-mcp-lib 0019 record pass 4's facts on this macOS machine's npm; the 0020 pair (the Go pin move and its refresher); the 0002 PLAN's tool-pin table; record pass 2 of 2026-12-20: the owner's rulings on N5, N9 and N13, verify.yml, verify_workflow.py, make_tasks.py and cicd-profile.json at 93a5d1f (read only)"
informed: "the 0024 and 0025 release stream, whose joint Phase 5 and preflight run setup on every host; the owners of the three fleet dev hosts"
---

# Move the conformance build's npm pin to 12.2.3

## Context and Problem Statement

`make setup` (`scripts/prepare.py`) checks the conformance build's tools by
name. `prepare.py:251-252` runs `npm --version` and requires it to print
exactly `tools/versions.json:56`, `"npm": "11.20.0"`. On a mismatch
`setup.npm` fails, `setup.conformance` then refuses to prepare the runner
("required tool identities unavailable"), and the conformance build itself
calls `npm ci` and `npm run build` by name (`prepare.py:111`, `:113`), with no
`npx` indirection. On native Windows the gate resolves `npm` to the
`node_modules/npm/bin/npm-cli.js` beside the `npm` found on `PATH` and runs it
with `node` (`scripts/gate_common.py:70-75`).

On 2026-12-20 at 07:32 this macOS machine's global npm was replaced in place
with 12.2.3 (go-mcp-lib 0019, record pass 4's facts). Every gate run on this
machine that includes setup has failed `setup.npm` since, at `main` as at
`v0.1.0`. The owner ruled, verbatim: "Move the pin to npm 12.2.3". The option
as put read: "A go-mcp-lib record change on main… Linux and Windows would need
npm 12 too." Later the same day the owner reported, verbatim: "npm install -g
npm@12.2.3 has been run on all hosts."

No record owns the npm pin today. The pin entered with the framework plan's
tool table
([0002-PLAN-build-schema-driven-mcp-framework.md](0002-PLAN-build-schema-driven-mcp-framework.md),
line 197: "Node `26.13.0`, npm `11.20.0`; development-only pins observed
locally; verify on each execution host"), and
[0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)
moved only the Go pins; its slug, its state table and its refresher are about
Go. A pin move that touches the generator identity chain is its own decision,
so it gets this pair, as 0020 was for Go.

### Facts grounded at `93a5d1f` (2026-12-20)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| Where the pin lives | one line of code input: `tools/versions.json:56`, `"npm": "11.20.0"`. Outside `docs/`, no other tracked file names `11.20.0`. Records that name it: `0002-PLAN-…:197` (the tool table) and `:2008` (an execution note), `docs/reports/0002-REPORT-release-preparation-ledger.md:23` (an observed gate line), and 0019's R23 (history) | `git grep -n -F 11.20.0 main` (five lines: those four and `versions.json:56`) |
| What reads it | `scripts/prepare.py:251-252` (the `setup.npm` check); nothing else reads `conformance.npm`. `scripts/test_*.py` read `tools/versions.json` at run time and hold no npm literal | `git grep -n -i -w npm main -- ':!docs' ':!*.md'` |
| The node pin | `tools/versions.json:55`, `"node": "26.13.0"`; checked by `setup.node` and by `scripts/verify_workflow.py:279-280` against each workflow's `actions/setup-node` `node-version` | the files |
| The identity chain the pin feeds | `tools/versions.json` is a byte-pinned generator input: `schema/generation-profile.json:33-37` holds its size (2451) and SHA-256 (`a41093ec…023c66`, equal to the file's own hash today); `cmd/mcpgen/internal/profile/pins.go:9` holds the profile's SHA-256 (`42aa9617…c27b3`, equal to the profile's hash today); `tools/r2-candidate-migration.json` and its archive `tools/r2-candidate-migration-pre-0024.json` carry that digest. Any byte change to `versions.json` changes the profile, `pins.go`, and, through publication, `protocol/api.json`, `protocol/generated-manifest.json` and the migration record with a new archive (0020 S24) | `shasum -a 256` of both files; a search of the tree for the profile digest (three files, `docs/` aside) |
| The refresher refuses this change | `scripts/refresh_generation_pins.py` is "the standing route for a change that touches only the Go pins". `MASKED_PINS` (`:38`) masks `go.floor`, `go.toolchain` and `lint.golangci-lint.built-with-go` only; `plan()` raises `tools/versions.json changes more than the Go pins` for any other difference | the file |
| The prepared runner records the npm identity | `prepare_conformance` stores the tool identities, npm's version among them, in `.cache/prepared/conformance-<commit>/prepared.json`; `verify_prepared` (`prepare.py:49-60`) rejects a receipt whose `tools` differ, so a runner prepared under 11.20.0 is rebuilt with network, or refused offline ("conformance not prepared; run setup --allow-network explicitly"). The cache is git-ignored, not committed | `prepare.py:49-60`, `:69-80`, `:117-118` |
| CI's npm | every job of `verify.yml` (`native` and `race` on three platforms, `conformance` on Linux) runs `actions/setup-node` with `node-version: "26.13.0"` and then `make setup-network`. The last green run, 49642014806 on `23c8bca`, logged `pass setup.npm: 11.20.0` in all seven jobs. With the pin at 12.2.3 and no workflow change, each job fails `setup.npm` in the step "Prepare pinned tools, dependencies and the conformance runner" | `verify.yml:81-91`, `:134-144`, `:166-176`; the run's log |
| The workflow contract | `scripts/verify_workflow.py` refuses a `run:` step that is not `make <goals>` ("not a Make gate (CI01: no second gate implementation)"), compares each job's goal sequence with `SEQUENCES`, and checks `node-version` against the pin; it does not read `conformance.npm` | `verify_workflow.py:238-300` |
| The hosts | this macOS machine read 12.2.3 on 2026-12-20 (0019 record pass 4). On 2026-12-19 the Windows laptop's Git Bash `npm` said 12.1.0 while the `npm-cli.js` beside `npm.CMD`, which the gate runs, said 11.20.0, and the Linux machine read 11.20.0 (0019 PLAN, Phase 5 pass 1, step 0). The owner then installed 12.2.3 on all hosts (above); nothing in this record has read the result back yet | the 0019 PLAN's execution record; the owner's message |
| 0024's scope check | 0024 V35 (its PLAN Phase 5 step 2) and 0025 H31 (its PLAN Phase 4 step 2) require `git diff --name-only 23c8bca` at the joint candidate to name only files in their Scope lists, with `CLAUDE.md` left out by 0024's D3. A separate pin commit on `main` before that check adds paths outside both Scope lists | 0024 PLAN Phase 5 step 2; 0025 PLAN Phase 4 step 2 |

## Decision Drivers

* The owner ruled the pin value; the record decides how it lands and what it
  carries with it.
* The gates must pass on all three hosts and in CI after the move, with the pin
  naming the npm that actually runs, not a `PATH` arrangement.
* The generator identity chain stays consistent: a byte change to a pinned
  input is refreshed through a reviewed route, never edited by hand blind.
* The move lands before 0024's joint Phase 5, whose gates and Phase 6 preflight
  run setup on every host.
* No dependency is added; the node pin and every other tool pin stay.

## Considered Options

* Move the pin to 12.2.3 on `main` in its own commit, before 0024's Phase 5,
  with the identity chain refreshed and CI given npm 12.2.3
* Fold the pin move into 0024's joint release candidate
* Keep the 11.20.0 pin and restore npm 11.20.0 on the hosts

## Decision Outcome

Chosen option: "Move the pin to 12.2.3 on `main` in its own commit, before
0024's Phase 5, with the identity chain refreshed and CI given npm 12.2.3",
because it is the owner's ruling and keeps the release commit to the release's
own scope. Folding it into 0024 widens a scope its V35 check exists to hold
(row N13, option (c)); restoring 11.20.0 contradicts the ruling and the host
installs the owner has already made.

~~Three rows are open (N5, N9, N13), so this record is `proposed`.~~ *Amended
2026-12-20 (record pass 2):* the owner ruled N5, N9 and N13 (quoted at each
row). No row is open. ~~The record stays `proposed` until the owner accepts it;
the writer's defaults N10, N11 and the goal name in N9 are for the owner's
confirmation at acceptance.~~ *Accepted 2026-12-20 (record pass 3), on the
owner's ruling, verbatim: "Accept, goal name setup-ci-npm (Recommended)". The
question as put read: "0027 (npm pin to 12.2.3) has 0 open rows: the hybrid
refresher mask with a dated follow-up for after v0.2.0, a CI-only Make goal
named `setup-ci-npm` inside the existing setup step (5 contract files, 3 tests,
plants), and the scope check skipping the pin commit by SHA. Accept 0027 with
that goal name?" The goal name `setup-ci-npm` is confirmed as written in N9 and
in the PLAN's step 5; acceptance takes the writer's defaults N10 and N11 as
written. No row changed.* The PLAN is accepted with it; running it waits for
the owner's `do phase 1` and the phase order in 0024's PLAN Prerequisites.

### State table

Each row is decided (outcome and the check that pins it), out of scope
(reason), or open. Plants are applied on a scratch copy or a scratch clone,
never in the tree.

| ID | Condition | Outcome | Check | Plant |
| :--- | :--- | :--- | :--- | :--- |
| N1 | the npm pin's value | **decided (owner ruling 2026-12-20, verbatim: "Move the pin to npm 12.2.3")**: `tools/versions.json:56` reads `"npm": "12.2.3"`; nothing else in `conformance` changes | `setup.npm` logs `pass setup.npm: 12.2.3` on each host (N12) | a scratch clone whose `versions.json` names `12.2.2`: `setup.npm` fails with `want 12.2.2; got '12.2.3'` on this macOS machine |
| N2 | the node pin | decided: unchanged, `26.13.0`. The ruling names npm only; `setup.node` and `verify_workflow.py`'s `node-version` check stay as they are | `setup.node` passes on each host; `git diff <base> -- tools/versions.json` changes line 56 only | — |
| N3 | other places that carry the npm version | decided: none in code (facts). The 0002 PLAN's tool table (line 197) gets a dated annotation pointing here; its execution note (line 2008), the 0002 release-preparation report and 0019's R23 are history and stay as written | `git grep -n -F 11.20.0 -- ':!docs'` prints nothing at the commit; the 0002 annotation read back | in a scratch copy, `11.20.0` written into `scripts/prepare.py`: the grep prints it |
| N4 | the generator identity chain | decided: refreshed in the same commit, by the route N5 decides. ~~The commit changes exactly `tools/versions.json`, `schema/generation-profile.json` (the `tools/versions.json` entry's `bytes` and `sha256` only), `cmd/mcpgen/internal/profile/pins.go` (`ProfileSHA256` only), `protocol/api.json`, `protocol/generated-manifest.json`, `tools/r2-candidate-migration.json` and a new `tools/r2-candidate-migration-pre-0027.json`; `schema/sdk-map.json` is unchanged (its SDK context hashes `go.mod` and `go.sum`, which do not change)~~ *Amended 2026-12-20 (execution, Phase 1 pass 3; owner ruling, verbatim: "Amend N4; refresh the digest (Recommended)"):* a tool-pin-only change moves no generated file (`go.mod`, `go.sum` and the SDK context are unchanged, so no generated file's hash moves), so the refresher reports "generation already installed" and writes no api.json, manifest or archive. The real chain is `tools/versions.json`, `schema/generation-profile.json` (the `tools/versions.json` entry's `bytes` and `sha256` only), `cmd/mcpgen/internal/profile/pins.go` (`ProfileSHA256` only) and `tools/r2-candidate-migration.json`, whose `profile-sha256` (the only field carrying the profile digest; the archive `tools/r2-candidate-migration-pre-0024.json` is history and stays) the refresher's "already installed" path now refreshes to the profile's new SHA-256, so it equals what `mcpgen check` reports. `protocol/api.json`, `protocol/generated-manifest.json` and `schema/sdk-map.json` are unchanged and no `tools/r2-candidate-migration-pre-0027.json` is written. The refresher change and its test stay inside N5's two files (`scripts/refresh_generation_pins.py`, `scripts/test_refresh_generation_pins.py`); no file outside the Scope list is added | `make generate-check` exits 0; the profile's `sha256` equals `shasum -a 256 tools/versions.json`; `pins.go:9` equals the profile's hash; *added 2026-12-20:* the migration record's `profile-sha256` equals `shasum -a 256 schema/generation-profile.json` and `mcpgen check`'s; `git diff --name-only <base> <commit>` is N4's (amended) list plus N3's annotation, N5's and N9's files, 0020's S24 note and `docs/README.md` | a scratch clone with `versions.json` moved to 12.2.3 and the chain not refreshed: `make generate-check` fails naming the profile or the input hash. *Added 2026-12-20:* **Plant N4-B:** the migration-record update dropped from the refresher: its new case fails |
| N5 | the route that refreshes the identity chain for a non-Go pin | ~~**open** (question N5 below). The refresher refuses the change (facts)~~ **decided (owner ruling 2026-12-20, verbatim: "Hybrid: option 1 now, option 3 next (Recommended)"; question N5's option (a) now, option (c) next).** Now: the refresher's standing route widens to the npm pin. `("conformance", "npm")` joins `MASKED_PINS` (`scripts/refresh_generation_pins.py:38`), the docstring (`:2-8`) names it beside the Go pins, and `scripts/test_refresh_generation_pins.py` gains two cases: a `versions.json` edit of `conformance.npm` alone is accepted and refreshes the chain; an edit of another `conformance` key (`node`) is still refused. The refresher runs as `python3 -B scripts/refresh_generation_pins.py --base <parent> --label 0027` in the live checkout under its heavy-run queue. 0020's MADR gets a dated note at S24. **Follow-up record (dated 2026-12-20; not drafted now):** right after `v0.2.0` is tagged, a new record takes the tool pins out of the generator's input (option (c)) and deletes the masked `conformance.npm` entry | the npm case red against the unchanged refresher (`tools/versions.json changes more than the Go pins`) and green after; the `node` case green before and after; then N4's checks | **Plant N5-A:** on a scratch copy, the `("conformance", "npm")` entry removed from `MASKED_PINS`: the npm case fails with the refusal message. **Plant N5-B:** a scratch copy masking the whole `conformance` object: the `node` case fails (the refusal is gone) |
| N6 | the conformance build under npm 12.2.3 | decided: the pinned runner (commit `96a6f94…`, `package-lock.json` SHA-256 `e9d0405b…`) must build with `npm ci --ignore-scripts` and `npm run build` under 12.2.3, and `verify_source` must still find the lockfile hash unchanged after `npm ci`. This is unverified today; the PLAN's step 0 probes it on a scratch clone before any edit, and a failure, or a changed lockfile, stops the build for the owner (no lockfile or runner pin moves under this record) | `make setup-network` in a scratch clone with only `versions.json:56` changed: `pass setup.npm: 12.2.3` and `pass setup.conformance`; then `make conformance` on this macOS machine at the commit exits 0 | — (the hash check is the existing `verify_source`; seen failing only if npm 12 rewrites the lockfile, which stops the build) |
| N7 | a runner prepared under 11.20.0 in an existing clone | decided (consequence of `verify_prepared`): it is rejected because its receipt names the old npm; `make setup-network` rebuilds it, and offline setup refuses until then. Each clone and each CI job runs `make setup-network` once after the move. No receipt is edited or carried over | the first `make setup-network` on each host logs `pass setup.conformance` with a new runner hash | — (rule) |
| N8 | npm 12.2.3 on the three hosts | **decided: done by the owner, 2026-12-20, verbatim: "npm install -g npm@12.2.3 has been run on all hosts."** The builder does not install or reinstall anything. It reads back, through `run-on-host` or `ssh -o BatchMode=yes -o ConnectTimeout=5 <alias>` per the `available-dev-hosts` skill: `npm --version` on this macOS machine, the Linux machine and the Windows laptop; and, on the Windows laptop, the version the gate's own path reports, `node <dir of the npm.CMD that native where npm finds first>/node_modules/npm/bin/npm-cli.js --version` (on 2026-12-19 that path said 11.20.0 while Git Bash's `npm` said 12.1.0). Any read other than `12.2.3` stops the build for the owner. WSL is never used | the read-back output, recorded in the PLAN's execution record | — (a read-back) |
| N9 | npm 12.2.3 in CI | ~~**open** (question N9 below). Without a change, every `verify` job fails `setup.npm` (facts)~~ **decided (owner ruling 2026-12-20, verbatim: "Make goal installs pinned npm (Recommended)"; question N9's option (a)).** A new Make goal, `setup-ci-npm` (~~the name is the writer's, for the owner's confirmation at acceptance~~ *the name is confirmed: owner ruling 2026-12-20, verbatim: "Accept, goal name setup-ci-npm (Recommended)"*), installs `npm@<conformance.npm>` globally from an argument list and then requires `npm --version` to print the pin. It refuses to run unless `CI` and `GITHUB_ACTIONS` are both `true`, so it never changes a developer host (N8 stays the owner's). It runs inside each job's existing step "Prepare pinned tools, dependencies and the conformance runner", whose `run:` becomes `make setup-ci-npm setup-network` in the three jobs `native`, `race` and `conformance`; no step is added or renamed, so 0024 V63's step-name lists stand. **The CI-contract files, five, and their three tests:** `Makefile` (the goal); `scripts/make_tasks.py` (the goal, its leaf and the CI refusal); `tools/cicd-profile.json` (the alias and leaf; `test_cicd_contract.py` holds the profile's graph equal to `make_tasks.py`'s, 0002 LC13); `.github/workflows/verify.yml` (the three `run:` lines); `scripts/verify_workflow.py` (`SEQUENCES` gains the goal at the head of each job, and the Go-version rule that matches the literal `make setup-network`, `:327-329`, matches the new `run:`); tests `scripts/test_make_tasks.py`, `scripts/test_verify_workflow.py` and `scripts/test_cicd_contract.py`. `scripts/test_make_tasks.py` is shared with 0024 V64's fix, which lands first (0024's Phase 4); this commit adds to it and never rewrites it. CI's own result is seen only in 0024's `verify` run of C after the `main` push (0024 V58); a red job there is 0024 V41, and the global install on the Windows runners is verified only there. *Amended 2026-12-21 (red CI; owner ruling, verbatim: "Install into resolved npm's prefix (Recommended)"):* `verify` run 50861478776 on `5c71651` was red on both Windows jobs (`native` and `race`): each logged `npm: 11.20.0`, `pass setup-ci-npm.install`, then `FAIL setup-ci-npm: want 12.2.3; got '11.20.0'`, `FAIL setup.npm: want 12.2.3; got '11.20.0'` and `FAIL setup.conformance: required tool identities unavailable`; Linux and darwin passed. Cause: `npm install -g` lands in npm's configured global prefix (a per-user directory on the Windows runners), while `PATH` resolves the `npm` in Node's own directory first, and the gates run the `npm-cli.js` beside that one (`scripts/gate_common.py:70-75`); the same split the owner's laptop installs met (N8, the PLAN's Phase 1 pass 2). The goal now installs into the resolved npm's own prefix and re-checks it: row N16 | `test_make_tasks.py`: outside CI the goal exits non-zero naming the refusal and never calls `npm`; in CI it calls ~~`npm install -g npm@12.2.3`~~ *(amended 2026-12-21, N16)* `npm install -g --prefix <the resolved npm's prefix> npm@12.2.3` and then `npm --version`, and a version other than the pin fails. `test_verify_workflow.py`: the committed `verify.yml` passes; a scratch workflow whose step runs `make setup-network` alone is refused naming the job's sequence. `test_cicd_contract.py` passes with the new goal | **Plant N9-A:** the CI refusal removed: the outside-CI case fails. **Plant N9-B:** `SEQUENCES` without the goal while the workflow keeps it: `test_verify_workflow.py` fails naming the sequence. **Plant N9-C:** the alias dropped from a scratch `tools/cicd-profile.json`: `test_cicd_contract.py` fails |
| N10 | the `CHANGELOG.md` | decided (writer's default; *accepted with the record 2026-12-20*): no item. The npm pin is a development tool of the conformance gate; it reaches no consumer's build, unlike 0020's `go` line | `git diff <base> <commit> -- CHANGELOG.md` is empty | — |
| N11 | where the move lands against 0024 and 0025 | decided (writer; *accepted with the record 2026-12-20*; the owner's ruling "Switch to v0.2.0 (Recommended)" puts 0024's joint Phase 5 next): its own commit on `main`, built and staged under this pair and committed by the owner, after the record commit of 2026-12-20 and before 0024's Phase 5 (0025's Phase 4) starts. It is independent of 0024's Phase 4 and 0025's Phases 0 to 3 (no shared file), but the refresher publishes in the live checkout under its heavy-run queue, so the build runs only while the live clone is clean between two of those phases' commits, never beside one. 0024's and 0025's PLANs carry it as a Phase 5 (Phase 4) prerequisite. It reaches `origin` with 0024's `main` push and is certified by the same Phase 6 preflight and `verify` run. *Note, 2026-12-20:* the phase order for `v0.2.0` (0024's PLAN Prerequisites) places it after 0024's Phase 4, 0019's Phase 6 and 0025's Phases 1 to 3, and immediately before the joint Phase 5 | `git merge-base --is-ancestor <0027 commit> <0024 Phase 5 candidate>` exits 0; `git status --porcelain` of the live clone is empty before the build starts | — |
| N12 | the gates for the pin commit | decided: on each host, never WSL, one heavy run per host: `make setup-network pre-add-check generate-check gate-selftest check-records markdownlint` (this macOS machine unwrapped, as `make_tasks.py` queues through `run-heavy` itself; the Linux machine through `run-on-host --need linux --no-wsl --with-git`; the Windows laptop through `run-on-host --need windows --with-git`); `make conformance` on this macOS machine through `run-heavy`. Pass: exit 0 and no line beginning `FAIL`. Any failure stops the build for the owner with its log; none is skipped or re-run. A failure already known on `main` is named as such: 0019's R35 Windows `test_make_tasks.py` defect (`Path.home()` under a cleared environment) is on `main` and is expected in the Windows leg's `gate-selftest` unless a record has fixed it first. *Amended 2026-12-20 (owner ruling "Into 0024 Phase 4/5"):* 0024 V64 fixes it in 0024's Phase 4, which lands before this commit, so the Windows leg is expected to pass `gate-selftest`; a failure there stops for the owner like any other | the logs, exit statuses captured before any filter | N1's and N4's plants (*added 2026-12-20:* and N5's and N9's) |
| N13 | 0024 V35's and 0025 H31's scope check meets the pin commit | ~~**open** (question N13 below)~~ **decided (owner ruling 2026-12-20, verbatim: "Skip the pin commit by SHA (Recommended)"; question N13's option (a)).** With P this record's commit: `git diff --name-only 23c8bca P^` and `git diff --name-only P <candidate>` must each name only files in the union of 0024's and 0025's Scope lists (`CLAUDE.md` left out, 0024 D3), and `git diff --name-only P^ P` must equal this commit's list (the PLAN's step 9). 0024 V35 (and its PLAN's Phase 5 step 2) and 0025 H31 (and its PLAN's Phase 4 step 2) carry the amended check, dated, from 2026-12-20. 0019's Phase 6 commit, which also lands before that check, is ~~0019's open row L13, not this row~~ *0019's row L13, not this row; ruled 2026-12-20, verbatim: "Skip it by SHA, like the pin commit (Recommended)": the check skips it by SHA too (0024 V35, plant P60); this commit's own list and the ranges around it are unchanged* | 0024 Phase 5 step 2 as amended | 0024's plant P59 (a non-Scope path in the range after P is reported; one extra path in P's own list is reported) |
| N14 | markdownlint-cli2 `0.23.2`, which `setup.markdown` fetches with `npm cache add` and runs through `npx` | decided: the pin stays. Under npm 12.2.3 `setup.markdown` and `make markdownlint` must pass; a failure stops the build for the owner | N12's logs | — |
| N15 | the `v0.1.0` line | out of scope: `v0.1.1` is withdrawn (0019, record pass 5), so no other line carries the pin | — | — |
| N16 | *(added 2026-12-21)* `PATH`'s npm differs from npm's global prefix (the Windows runners: Node's directory first on `PATH`, a per-user global prefix; run 50861478776, N9's amendment) | **decided (owner ruling 2026-12-21, verbatim: "Install into resolved npm's prefix (Recommended)")**: installed into the resolved npm's prefix; verified. `setup-ci-npm` resolves the npm the gates run through the resolver `gate_common.run` itself uses (`npm_entry`: on native Windows the `node_modules/npm/bin/npm-cli.js` beside the first `npm` on `PATH`; elsewhere the real path of the `PATH` `npm`), derives that npm's own prefix by npm's layout (`<prefix>/node_modules/npm` on Windows, `<prefix>/lib/node_modules/npm` elsewhere; any other layout is refused before `npm` is called), prints it, runs `npm install -g --prefix <prefix> npm@<pin>` from an argument list, requires the entry point resolved after the install to be the same file, and reads the version back through `run(["npm", "--version"])`, the read `setup.npm` makes. Where the resolved prefix is already npm's global prefix (the Linux and macOS runners, and a host whose npm was installed in place) the install lands where it did before | `test_make_tasks.py`, fake trees for both layouts: a Windows layout (`npm.cmd` in the prefix, `node_modules/npm` beside it) and a POSIX layout (`bin/npm` a symlink into `lib/node_modules/npm`) each install with `--prefix` naming that prefix, whose npm package directory is the resolved one; the post-install read follows the same entry point, and the native-Windows command translation runs that same `npm-cli.js`; an unrecognised layout is refused without calling `npm`; an entry point that moves during the install fails. The `verify` run of the fix commit logs `pass setup-ci-npm: 12.2.3` and `pass setup.npm: 12.2.3` on both Windows jobs | **Plant N16-A:** `--prefix` dropped from the install on a scratch copy: both layout cases fail. **Plant N16-B:** the post-install re-resolution check removed on a scratch copy: the moved-entry case fails |

### Open questions for the owner

Each list is kept as it was put, with the ruling under its heading.

**N5, the route that refreshes the identity chain.**

*Ruled 2026-12-20, verbatim: "Hybrid: option 1 now, option 3 next
(Recommended)": option (a) in this commit, and option (c) in a follow-up
record right after `v0.2.0` that also deletes the masked entry. Row N5.*

`scripts/refresh_generation_pins.py` refuses any `versions.json` change but the
three Go pins.

* (a) *Recommended:* widen the refresher's standing route to the npm pin: add
  `("conformance", "npm")` to `MASKED_PINS`, update its docstring, add a case
  to `scripts/test_refresh_generation_pins.py` (a pure npm-pin edit accepted;
  a change to another `conformance` key still refused), and run it with
  `--base <parent> --label 0027`. Cost: a script and test change in the pin
  commit; the refresher stops being Go-only, and 0020 S24 gets a dated note.
* (b) Refresh by a one-off script in the scratch directory that repeats the
  refresher's plan and publication for this one change. Cost: committed hashes
  produced by unreviewed one-off code; the next tool-pin move repeats the work.
* (c) Take the conformance tool pins out of the byte-pinned generator input
  (a separate pins file outside `generation-profile.json`). Cost: a generator
  input-policy change (`cmd/mcpgen/internal/profile/profile.go:36`, its tests,
  0002 and 0020 notes), larger than the pin move; later tool-pin moves no
  longer touch the chain.

**N9, npm 12.2.3 in CI.**

*Ruled 2026-12-20, verbatim: "Make goal installs pinned npm (Recommended)":
option (a), inside the existing setup step. Row N9 names the five contract
files and three tests.*

`actions/setup-node` with node 26.13.0 gives npm 11.20.0 on the runners, and
`verify_workflow.py` refuses any `run:` that is not a Make gate.

* (a) *Recommended:* a Make goal that installs the pinned npm globally on a CI
  runner (refusing to run outside CI), placed in each job's existing "Prepare
  pinned tools, dependencies and the conformance runner" step before
  `setup-network`; `verify_workflow.py`'s `SEQUENCES`, `tools/cicd-profile.json`
  and their tests updated, with a plant for each. Cost: a CI-contract change
  in four to six files; 0024 V63's step names are unchanged.
* (b) Setup acquires the pinned npm inside the clone when the host's differs
  (as it builds the linters in the clone) and every npm call uses it by path.
  Cost: `prepare.py`, `gate_common.run`'s Windows resolution, `conformance.py`
  and their tests change; the larger gate change; the owner's host installs
  become unnecessary.
* (c) A workflow step `npm install -g npm@<pin>` after `Set up Node`, with a
  `verify_workflow.py` exception for exactly that command. Cost: a second gate
  path that CI01 forbids, and a new step name that 0024 V63's lists must learn.

**N13, 0024 V35's scope check and the pin commit.**

*Ruled 2026-12-20, verbatim: "Skip the pin commit by SHA (Recommended)":
option (a). Row N13; 0024 V35 and 0025 H31 amended the same day.*

* (a) *Recommended:* the check skips the pin commit by SHA: the names of
  `git diff --name-only 23c8bca <0027 commit>^` and of
  `git diff --name-only <0027 commit> <candidate>` must each lie in Scope, and
  the pin commit's own name list must equal N4's list. Cost: a dated amendment
  of 0024 V35 and 0025 H31's check text, put to the owner with this pair.
* (b) Leave the pin commit's paths out of the check by path, as D3 did for
  `CLAUDE.md`. Cost: `protocol/generated-manifest.json` and
  `tools/r2-candidate-migration.json`, which 0024 also changes, would no longer
  be checked for 0024's own edits.
* (c) Fold the pin move into the joint candidate: add N4's and N9's files to
  0024's and 0025's Scope, and land it in the Phase 5 commit. Cost: the release
  commit carries a tooling pin and a CI change; 0024's "Out: … any pin" is
  reversed, and the move cannot be reverted alone.

## Consequences

* Good, because the gates name the npm the hosts run, and this macOS machine's
  setup passes again.
* Good, because the identity chain is refreshed in the same commit, so
  `make generate-check` keeps holding.
* Bad, because a tool pin with no effect on consumers still moves ~~seven~~
  *(amended 2026-12-20, N4: four)* generator-chain files, and the refresher's route must widen or be bypassed
  (N5). *Amended 2026-12-20 (N5 ruled):* the route widens to the npm pin now,
  and the follow-up record after `v0.2.0` takes tool pins out of the
  generator's input, so later tool-pin moves stop touching the chain.
* Bad, because CI needs a change to get npm 12.2.3 (N9), certified only by
  0024's `verify` run after the `main` push. *Amended 2026-12-20 (N9 ruled):*
  five contract files and three tests change, and the Windows runners' global
  npm install is seen working only in that run. *Amended 2026-12-21 (N16):*
  that run was red on the two Windows jobs, which cost a fix commit and a
  second pass of 0025's Phases 4 and 5; the fix also touches
  `scripts/gate_common.py`, whose npm resolver `setup-ci-npm` now shares.
* Bad, because every clone's prepared conformance runner is rebuilt once (N7).
* Neutral, because the conformance build under npm 12.2.3 is unverified until
  the PLAN's step 0 probe (N6).

## Confirmation

The PLAN's step 0 re-grounds the facts, reads npm back on the three hosts (N8)
and probes the conformance build under 12.2.3 (N6). Every decided row maps to a
check in the PLAN, each plant is seen failing on a scratch copy, and N12's gates
pass on all three hosts before the owner's commit.

## More Information

* Pair: [0027-PLAN-move-the-npm-pin-to-12-2-3.md](0027-PLAN-move-the-npm-pin-to-12-2-3.md).
* Related: [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)
  (R36, closed by this ruling), [0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)
  (S24, the identity chain), [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  (V35, V58, V63) and [0025-MADR-add-a-pre-observation-request-hook.md](0025-MADR-add-a-pre-observation-request-hook.md) (H31).
