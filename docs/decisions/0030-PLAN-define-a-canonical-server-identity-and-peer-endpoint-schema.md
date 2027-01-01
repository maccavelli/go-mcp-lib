---
status: proposed
date: 2026-12-28
associated-madr: "0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md"
---

# Implement: define a canonical, schema-based server identity and peer-endpoint object

Associated MADR: [0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md)

*Release note, 2026-12-27: the go-sdk v1.9.1 bump ships first as `v0.3.0` and record 0029's releases become `v0.3.1` and `v0.3.2`, so this plan's release moves to ~~`v0.4.0`~~ `v0.5.0`; the `v0.3.0` and `v0.2.3` numbers below are superseded.*

*Release note, 2026-12-31: `0037-MADR-add-a-json-rpc-error-code-accessor.md` adds an exported accessor, released as `v0.4.0` under the owner's ruling on its row WC30 ("v0.4.0 per precedent (Recommended)"), so this plan's release moves from `v0.4.0` to `v0.5.0`.*

*Amendment, 2026-12-28: the MADR's S2 ("Declaration file per server (Recommended)") and S7 ("Per-peer 'required'
flag (Recommended)") are ruled, and its rows are re-grounded on consumer-declared identity. Phases 1 to 4, the test
map and plants PI1, PI2 and PI7 are reworked below; the registry, `registry.json`, the `ServerID` constants and the
0016 note are withdrawn (struck through). New plants PI14 to PI20 cover S2, S7 and S36. S33 and S34 are open; their
tests are listed "as ruled".*

*Amendment, 2026-12-28 (final): S33 ("Optional self, recall adds /internal (Recommended)") and S34 ("Strip by
pattern (Recommended)") are ruled and the MADR is `accepted`. S33's test is `TestLoadUnsetSelfAbsent` plus
`TestLoadSelfKeepsPath`, plant PI21; S34's are `TestIsPeerVariable` and
`TestIsPeerVariableMatchesDeclarationPattern`, plant PI22. This PLAN stays `proposed` until the owner approves it.
magictools' filter and the 0062 amendment are not in this PLAN; they are a dependency of the magictools adopter
record (Rollout to adopters).*

*Amendment 2026-12-28: post-acceptance review cases. The MADR's S37 ("magictools upper-cases on Windows
(Recommended)") and S38 ("Write the rule (Recommended)") are decided. Phase 3 gains the case subtests of
`TestIsPeerVariable` and the per-form subtests of `TestLoadHostPolicy`; the test map and plants PI23 and PI24 follow;
the rollout names magictools' Windows dependency. The PLAN stays `proposed`.*

*Amendment 2026-12-28: peers map shape. The MADR's S39 ("Map, closed values (Recommended)") adds the test
`TestParseDeclaration/two-peers` and `TestParseDeclaration/peer-unknown-member` (under Phase 3's S14 entry) and plant
PI25 (`additionalProperties` removed from `PeerDeclaration`). `Identity.peers` stays a map; each peer value is closed.
Strict decoding is go-schemagen's rule (its `0001` S54), so Phase 2's generated types must come from a go-schemagen
tag that ships it (`v0.1.0`). The PLAN stays `proposed`.*

*Amendment 2026-12-28: declaration peers map ("Map in both"). The MADR's S40 makes the declaration's `peers` a map
keyed by peer name with closed `PeerDeclaration` values (`env`, `required`; no `name`), matching `Identity.peers`.
Phase 1 writes the schema and `testdata/` declarations in the map form; Phase 2 confirms, against go-schemagen
`0001-MADR-shared-go-stdlib-schema-generator.md` S54, that the generated decoder refuses a repeated key, and if it
does not, Phase 3's `Parse` scans the tokens itself. Phase 3 adds `TestParseDeclaration/duplicate-peer-key`,
`/peer-name-member`, `/peers-array` and `/peer-bad-key`; `two-peers` and `peer-unknown-member` use the map form.
Plant PI26 is new; PI25 is unchanged. The PLAN stays `proposed`.*

## Goal

~~Add the public package `identity`: an embedded JSON Schema 2020-12, an embedded registry of well-known fleet
servers, generated Go types, and one loader `Load(self, LoadOptions)` that reads exactly the declared peers'
registry-named environment variables into an immutable, validated `*Identity`.~~ *(Re-grounded 2026-12-28.)* Add the
public package `identity`: an embedded JSON Schema 2020-12, generated Go types, `Parse` for a server's own embedded
`mcp-identity.json`, and `Load(declaration, LoadOptions)` that reads exactly the variables that declaration names
into an immutable, validated `*Identity`, with no fleet name, list, default or package-level state in go-mcp-lib.
Every decided row of the MADR maps to a named test and a plant. Release it as `v0.3.0` (S28) on the owner's word,
then hand each adopter its own record.

## Scope

In, by phase:

* Phase 1: `identity/server-identity.schema.json` (new), ~~`identity/registry.json` (new),~~ `identity/doc.go`
  (new), `identity/schema.go` (new: the ~~embeds~~ schema embed and `Schema()`), ~~`identity/registry_test.go`~~
  `identity/schema_test.go` and `identity/source_test.go` (new), `identity/testdata/declarations/` (new: valid and
  defective declarations; the only place fleet names may appear), `tools/test-inventory.json`.
* Phase 2: the generated types file(s) under `identity/` and their manifest entry, produced as S22 is ruled; the
  generator `main` and its `check` mode in the `cmd/mcpgen` module when S22 option 1 or 2 is ruled;
  `scripts/make_tasks.py` (the `generate-check` wiring, one entry); `tools/test-inventory.json`.
* Phase 3: `identity/parse.go` (new, 2026-12-28), `identity/load.go`, `identity/errors.go`, `identity/identity.go`
  (new), `identity/parse_test.go` (new, 2026-12-28), `identity/load_test.go`, `identity/identity_test.go` (new),
  `tools/test-inventory.json`.
* Phase 4: `scripts/library_layout.py` (`PACKAGES` gains `identity`) and `scripts/test_library_layout.py` (case
  `identity-runtime`); `docs/guides/server-identity.md` (new); `docs/architecture.md` (package list and a paragraph);
  `README.md`; `CHANGELOG.md` (`## Unreleased`); `docs/guides/migrate-from-mcplib.md:26-29`; ~~a dated note in
  `docs/decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` (S30);~~ *(withdrawn 2026-12-28: S30 is
  out of scope, no note)* `docs/README.md` rows.
* Phase 5: release preparation only: `CHANGELOG.md` version heading, the pre-push host run, the tag on the owner's
  word.

Out: any file of record 0029; any adopter repository (each adopts in its own record); mcplib; peer access (0031);
the fleet identity union tool (S35, its own follow-up record).

## Grounding Reference

Cited at `0b3f473` (2026-12-27). Phase 0 re-reads each at the head it starts from.

| Cite | Used by |
| :--- | :--- |
| `mcp/client.go:72-86` (`ClientOptions.validate`: name and version required) | S4 |
| `mcp/server.go:33-45`, `:83-87` (`ServerOptions.Implementation`, validate) | S4 |
| `scripts/library_layout.py:9-22` (`PACKAGES`, `MODULE_FILES`, fleet rule) | S27 |
| `scripts/test_library_layout.py:94-139` (import-direction cases) | S27 |
| `docs/guides/migrate-from-mcplib.md:26-29` (stale `fleet/recall` rows) | S26 |
| `schema/inputs/2026-07-28/schema.json` (`Implementation`, `ResultMetaObject`, `RequestMetaObject`) | S4, S23 |
| `internal/validation/validation.go` (validator used by the registry test) | S21 |
| go-schemagen `README.md`, tags, PLAN status | S22 |
| mcp-server-magictools `0062-MADR-remove-recall-from-magictools.md` RC25 | S18 |
| mcp-server-recall `0018-MADR-serve-http-endpoints-on-api.md` A1, A3, A7, A8 | ~~registry defaults,~~ S11, S33 |
| `docs/reports/0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md` F1 (each fleet server's name and readers, at its head) | S1, S2, S4, the rollout table (added 2026-12-28) |
| `codec/v2.go:45-50` (`Unmarshal`), `internal/validation/` (the schema validator) | S14, S21 (added 2026-12-28) |
| go-schemagen `0001-MADR-shared-go-stdlib-schema-generator.md` row S54 (strict decode: closed objects, exact case, `v0.1.0`) | S14, S39 (added 2026-12-28) |

## Prerequisites

1. The MADR is `accepted`: S2, S7, S10 and S22 ruled and recorded as rows *(done 2026-12-28)*; S33 and S34 ruled
   and recorded as rows *(done 2026-12-28 (final))*; the missing-case record review of the re-grounded rows done.
2. This PLAN is approved and the owner says `proceed`, `execute the plan` or `do phase N`.
3. Record 0029's `v0.2.3` is tagged, or the owner rules that this work may interleave with it (it touches none of
   0029's files).
4. For Phase 2 under S22 option 1: a go-schemagen tag whose engine renders this schema.
5. The owner's word lifting go-mcp-lib's pause for this record (coordinator `fleet/rulings.md`, 2026-12-06).

## Phase 0: re-ground

1. Re-read every Grounding Reference cite at HEAD; record held, moved, changed or gone per cite in the Execution
   Record. A changed or gone cite that a decided row rests on stops the phase.
2. ~~Confirm the registry table in the MADR against each listed server's repository name and its current listen
   default (recall 47669 `/api`, socratic-thinker 47779 `/mcp`).~~ *(Re-grounded 2026-12-28.)* Confirm the MADR's
   "Consequences per consumer" declarations against each server's repository name and its current readers (0033
   REPORT F1), and that every fleet repository name matches S1's pattern.
3. Confirm go-schemagen's state against S22's ruling (tag, the forms the engine renders, including a `boolean` with
   a `default` and ~~an array of closed objects for `peers`~~ a map keyed by peer name with closed values for
   `peers`, 2026-12-28 "Map in both"), and that its decoder refuses a repeated member name (S40); record which.

**Exit:** the Execution Record lists every cite with its outcome; no blocker.

## Phase 1: ~~schema and registry~~ schema and declaration test data (data only)

1. ~~Write `server-identity.schema.json` with `ServerID`, `Endpoint`, `RegistryEntry`, `Registry` and `Identity`
   exactly as the MADR's design states; `additionalProperties: false` on every object.~~ *(Re-grounded 2026-12-28.)*
   Write `server-identity.schema.json` with `ServerName`, `Endpoint`, `PeerEnv`, `PeerDeclaration`, `Declaration`
   and `Identity` exactly as the MADR's design states; `additionalProperties: false` on every object; `required`
   defaults to `false`; ~~`peers` at most 64 items~~ `peers` is an object keyed by peer name (`propertyNames`
   `ServerName`, at most 64 properties) whose values are closed `PeerDeclaration` objects with no `name`
   *(2026-12-28, S40)*.
2. ~~Write `registry.json` with the MADR's eleven entries (or the S2 ruling's set).~~ *(Withdrawn 2026-12-28: no
   registry.)* Write `testdata/declarations/`: one valid declaration per row of the MADR's "Consequences per
   consumer" table, and one defective declaration per `TestParseDeclaration` subtest.
3. `schema.go`: `//go:embed` the schema; `Schema() []byte` returns a copy.
4. Tests: ~~`TestRegistryMatchesSchema` (validated with `internal/validation`), `TestRegistryUnique` (ids, names and
   variables unique; variables match the pattern),~~ `TestDeclarationSchema` (each `testdata/` declaration against the
   schema with `internal/validation`: valid accepted, defective refused), `TestSchemaExported`,
   `TestServerNamePattern` (schema half), `TestNoFleetNames` (a scan of the package's non-test `.go` files and embedded
   files, `testdata/` excepted, for any name in `testdata/declarations/` and any `MCP_…_URL` literal).

**Exit:** no blocker; S1 (schema half), S2 (`TestNoFleetNames`), S21 tested; plants PI2, PI3 and PI14 caught.

## Phase 2: generated types

1. As ruled in S22. Option 1 or 2: a generator `main` under `cmd/mcpgen` invokes go-schemagen on the schema, writes
   the types under `identity/` with a manifest, and has a `check` mode; `make generate-check` runs it. Option 3:
   hand-written types plus `TestTypesMatchSchema`.
2. No hand edit of a generated file, ever.

**Exit:** no blocker; the generated-file check passes; plant PI4 caught.

## Phase 3: ~~the loader~~ `Parse` and the loader

1. ~~`Load(self ServerID, opts LoadOptions) (*Identity, error)`, `ParseServerID`, `ErrConfig`, the accessors, in the
   order of the MADR's design.~~ *(Re-grounded 2026-12-28.)* `Parse(b []byte) (*Declaration, error)`,
   `Load(d *Declaration, opts LoadOptions) (*Identity, error)`, `ErrConfig`, and the accessors `Name`,
   `Implementation`, `Self`, `Peer`, `Peers` and `Unset`, in the order of the MADR's "Loader (in force)";
   `IsPeerVariable` (S34, ruled).
2. Implement each decided row S2 to S21, S23, S25, S32 and S36, S33 and S34 (ruled 2026-12-28). No `init`, no
   package-level `var` other than the schema bytes and the compiled pattern.
3. Tests: every Phase 3 entry of the test map.
4. `-race` on the package; `TestIdentityImmutable`'s concurrent-reader case repeats under `-race -count=50` with
   `GOMAXPROCS=2` on one host (fleet rule for new concurrent tests).

**Exit:** no blocker; every Phase 3 row tested; plants PI1 and PI5 to PI12 and PI15 to ~~PI22~~ PI24 *(2026-12-28: PI23 for S37, PI24 for S38)* and ~~PI25 *(S39)*~~ PI25 *(S39)* and PI26 *(S40)* caught. `IsPeerVariable`'s doc comment states the Windows rule (S37).

## Phase 4: gates and docs

1. Layout gate: add `identity` to `PACKAGES`; add case `identity-runtime` to `test_library_layout.py`;
   `make gate-selftest` sees the plant fail.
2. Docs per S26 ~~and the 0016 note per S30~~ *(no 0016 note, 2026-12-28)*; `CHANGELOG.md` `## Unreleased` names the
   package, ~~the registry, the two variables~~ the declaration file `mcp-identity.json`, `required`, and that
   `serverInfo.name` becomes ~~the registry name~~ the declared repository name at each adopter.
3. Write the README rows for 0030.

**Exit:** no blocker; G-docs and the layout selftest pass; plant PI13 caught.

## Phase 5: release preparation

1. The pre-push host run over everything outgoing (the coordinator's "Full host runs before pushes" ruling): the
   repository's preflight on this macOS machine, the Linux machine and the native Windows laptop, never WSL.
2. `CHANGELOG.md` heading `v0.3.0`; the owner tags and pushes.

**Exit:** preflight green on the three hosts; the owner's tag word recorded.

## Test map

*Re-grounded 2026-12-28 (S2, S7 ruled). This map replaces the one drafted 2026-12-27, which was never executed; it
differed in S2 and S7 ("as ruled"), the registry tests of S5, S21 and S31 (`TestRegistryMatchesSchema`,
`TestRegistryUnique`), S3's `TestLoadSelfIsArgument`, S14's `TestLoadUnknownPeer` and `TestLoadPeerWithoutEndpoint`,
and S30's review of the withdrawn 0016 note.*

| Row | Phase | Test |
| :--- | :--- | :--- |
| S1 | 1, 3 | `TestServerNamePattern` |
| S2 | 1, 3 | `TestParseDeclaration` (schema-defect subtests), `TestNoFleetNames`, `TestNoPackageState` |
| S3 | 3 | `TestLoadSelfFromDeclaration` |
| S4 | 3 | `TestImplementationFromIdentity`, `TestLoadRefusesEmptyVersion` |
| S5 | 3 | `TestParseDeclaration/env-pattern`, `TestLoadDuplicatePeer/env`, `TestNoFleetNames` |
| S6, S13 | 3 | `TestLoadReadsOnlyDeclared` |
| S7 | 3 | `TestLoadUnsetOptionalPeerAbsent`, `TestLoadUnsetRequiredPeerRefused` |
| S8 | 3 | `TestLoadTrimsValue` |
| S9 | 3 | `TestLoadMalformed` (subtests: not-a-url, relative, scheme, userinfo, fragment, query, oversize) |
| S10, S38 | 3 | `TestLoadHostPolicy` (2026-12-28: one subtest per form: `localhost`, `LOCALHOST`, `127.0.0.1`, `127.255.255.254`, `ipv6-loopback`, `ipv4-mapped`, `zoned`, `localhost-trailing-dot`, `ipv4-shorthand`, `wildcard-v4`, `wildcard-v6`, `no-path`, `empty-path`, plus LAN and public name) |
| S11 | 3 | `TestLoadKeepsPath` |
| S12 | 3 | `TestLoadSelfVariable`, `TestLoadRefusesSelfPeer` (~~name~~ name-key and env subtests) |
| S14 | 3 | `TestParseDeclaration` (invalid JSON, duplicate member, unknown member), `TestLoadValidatesDeclaration` |
| S15 | 3 | `TestLoadDuplicatePeer` (~~name and~~ env subtest; the name case is S40's `duplicate-peer-key`) |
| S16 | 3 | `TestLoadUsesLookupOnly` |
| S17 | 3 | `TestLoadIgnoresOrchestratorSignals` |
| S18 | adopter | magictools' own record (`TestServiceEnvKeysExact`) |
| S19 | 3 | `TestIdentityImmutable` (with a concurrent-reader case) |
| S20 | 3 | `TestImplementationFromIdentity` |
| S21 | 1 | `TestSchemaExported`, `TestDeclarationSchema` |
| S22 | 2 | the generated-file check |
| S25 | 3 | `TestLoadErrorNamesVariableNotValue` |
| S26 | 4 | G-docs |
| S27 | 4 | layout case `identity-runtime` |
| S28 | 5 | release checklist |
| S31 | 1 | `TestNoFleetNames`; release review for schema changes |
| S32 | 5 | `TestLoadReadsOnlyDeclared` on native Windows |
| S33 | 3 | `TestLoadUnsetSelfAbsent` (unset, empty, whitespace subtests), `TestLoadSelfKeepsPath` |
| S34 | 3 | `TestIsPeerVariable`, `TestIsPeerVariableMatchesDeclarationPattern` |
| S37 | 3 | `TestIsPeerVariable` (2026-12-28: subtests `mixed-case-refused`, `lower-case-refused`); magictools' Windows leg (rollout dependency) |
| S36 | 3 | `TestLoadIdempotent`, `TestLoadOrderIndependent`, `TestLoadNoSideEffects`, `TestNoPackageState` |
| S39 | 1, 3 | `TestParseDeclaration/two-peers` (decodes; `Load` gives both in `Peers()`), `TestParseDeclaration/peer-unknown-member` (an extra member and `Required` refused) (2026-12-28; both in the map form) |
| S40 | 1, 2, 3 | `TestParseDeclaration/duplicate-peer-key`, `/peer-name-member`, `/peers-array`, `/peer-bad-key` (2026-12-28) |

S23, S24, S29, S30 and S35 have no test here: S23 is a non-change reviewed in the API, S24 and S30 are out of scope,
S29 is the rollout, and S35 is the follow-up record's.

## Plants

Each on a scratch copy, never the tree; the expected failure is recorded in the Execution Record.

| Plant | Change | Must fail |
| :--- | :--- | :--- |
| PI1 | ~~a duplicate variable name in `registry.json`~~ *(re-grounded 2026-12-28)* the one-variable-per-peer check removed from `Parse` / `Load`, so one `env` for two peers is accepted | ~~`TestRegistryUnique`~~ `TestLoadDuplicatePeer/env` |
| PI2 | `additionalProperties` removed from ~~`Endpoint` and an extra member added to a registry entry~~ `PeerDeclaration`, with a `testdata/` declaration carrying an extra peer member *(re-grounded 2026-12-28)* | ~~`TestRegistryMatchesSchema`~~ `TestDeclarationSchema` |
| PI3 | `Schema()` returns the embedded slice itself | `TestSchemaExported` (mutation visible) |
| PI4 | one byte of a generated file edited | the generated-file check (or `TestTypesMatchSchema`) |
| PI5 | the trim removed | `TestLoadTrimsValue` |
| PI6 | userinfo accepted | `TestLoadMalformed/userinfo` |
| PI7 | ~~the loader iterates every registry variable, not the declared ones~~ *(re-grounded 2026-12-28)* the loader also looks up a derived `MCP_<NAME>_URL` for each peer (its `name` upper-cased, dashes to underscores) as a fallback, beside the declared `env` | `TestLoadReadsOnlyDeclared` (the recording `Lookup` sees an undeclared name) |
| PI8 | the error message includes the value | `TestLoadErrorNamesVariableNotValue` |
| PI9 | the self variable placed into `Peers()` | `TestLoadSelfVariable` |
| PI10 | `Peers()` returns the internal map | `TestIdentityImmutable` |
| PI11 | `Load` consults `MCP_ORCHESTRATOR_OWNED` | `TestLoadIgnoresOrchestratorSignals` |
| PI12 | an empty version accepted | `TestLoadRefusesEmptyVersion` |
| PI13 | `identity/doc.go` imports `mcp` | layout case `identity-runtime` |
| PI14 | *(added 2026-12-28)* a fleet server name (`"mcp-server-recall"`) and `"MCP_REC_URL"` as constants in `identity/load.go` | `TestNoFleetNames` |
| PI15 | *(added 2026-12-28)* a package-level `map[string]*Identity` cache keyed by declaration name, filled by `Load` | `TestNoPackageState`; `TestLoadIdempotent` (a second load with a changed `Lookup` returns the cached value) |
| PI16 | *(added 2026-12-28)* `required` ignored, so a required unset peer loads as absent | `TestLoadUnsetRequiredPeerRefused` |
| PI17 | *(added 2026-12-28)* an optional unset peer fails `Load` | `TestLoadUnsetOptionalPeerAbsent` |
| PI18 | *(added 2026-12-28)* a whitespace-only value kept as set (trim applied after the unset check) | `TestLoadUnsetOptionalPeerAbsent/whitespace` |
| PI19 | *(added 2026-12-28)* `Load` writes a log line for each unset optional peer | `TestLoadNoSideEffects` |
| PI20 | *(added 2026-12-28)* `Parse` decodes without refusing unknown members | `TestParseDeclaration/unknown-member` |
| PI21 | *(added 2026-12-28 (final))* an unset `selfEnv` makes `Load` fail, or `Self()` reports set with a zero endpoint | `TestLoadUnsetSelfAbsent` |
| PI22 | *(added 2026-12-28 (final))* `IsPeerVariable` drops the end anchor (so `MCP_REC_URLS` matches) or the start anchor, or accepts lower case | `TestIsPeerVariable` and `TestIsPeerVariableMatchesDeclarationPattern` |
| PI23 | *(added 2026-12-28, S37)* `IsPeerVariable` made case-insensitive (the pattern gains `(?i)`), so `Mcp_Rec_Url` matches | `TestIsPeerVariable/mixed-case-refused` and `lower-case-refused` |
| PI24 | *(added 2026-12-28, S38)* the loopback check replaced by a string test, `strings.HasPrefix(host, "127.")` or a `localhost` prefix, and the empty-path check removed | `TestLoadHostPolicy` subtests `ipv4-shorthand`, `localhost-trailing-dot`, `no-path` and `empty-path` |
| PI25 | *(added 2026-12-28, S39)* `additionalProperties: false` removed from `PeerDeclaration` in the schema (and the generated decoder regenerated), so an unknown member inside a peer object is accepted | `TestParseDeclaration/peer-unknown-member` |
| PI26 | *(added 2026-12-28, S40)* the repeated-key refusal removed (the decoder's duplicate check, or `Parse`'s own scan, disabled), so the later of two equal peer keys silently wins | `TestParseDeclaration/duplicate-peer-key` |

Plant runs follow the coordinator's standing plant-run ruling in force at execution time.

## Gates

| Gate | Command | When |
| :--- | :--- | :--- |
| G-pre-add | `make pre-add-check MODULE=runtime` (and `MODULE=generator` when Phase 2 touches `cmd/mcpgen`) | every phase |
| G-tests | `go test ./identity/...` | every phase from 1 |
| G-race | `go test -race ./identity/...`; the repeat run `env GOMAXPROCS=2 go test -race -count=50 -run TestIdentityImmutable ./identity/` | Phase 3 |
| G-generate | `make generate-check` | Phase 2 onwards |
| G-layout | `make gate-selftest` | Phase 4 |
| G-inventory | `make inventory-check` | every phase that adds a test |
| G-docs | `make docs-check` | every phase |
| G-coverage | `make coverage-check` (the package at or above 80%) | Phase 3 and 4 |
| G-preflight | the repository preflight on the three hosts | Phase 5, before the push |

Heavy targets run as this repository already routes them (`run-heavy`) or through `run-on-host` per the fleet rule,
one per host at a time; never WSL.

## Rollout to adopters

Each adopter writes its own small MADR/PLAN in its own repository, citing this record and 0031. *(2026-12-28: each
adds its `mcp-identity.json` as the MADR's "Consequences per consumer" table shows, calls `Parse` then `Load`, and
logs `Unset()` once at start, S29; "`Load` with `Peers: [...]`" below now means those peers in its declaration;
recall's listen default no longer has a `defaultPort` to match.)* Order:

| Order | Adopter | Its record covers | Gate |
| :--- | :--- | :--- | :--- |
| 1 | mcp-server-duckduckgo (focus) | `Load` for `serverInfo`; no peers | its own gates |
| 2 | mcp-server-magictools (focus) | 0062 amended first (S18: `MCP_SOC_URL` leaves `serviceEnvKeys` and the service definitions); then `Load` for `serverInfo`; templates and docs show the two variables in each sub-server's `servers[].env` | its own gates |
| 3 | mcp-server-recall (on hold) | `Load`; CLI base URL from `Self()`; listen default equals `defaultPort` | the owner's word lifting the hold |
| 4 | mcp-server-socratic-thinker (on hold) | `Load` with `Peers: [Recall]`; its YAML keys and defaults removed; adopts 0031 | the owner's word |
| 5 | go-modernizer, brainstorm, magicdev, evolve-plan (on hold) | `Load` with their peers; adopt 0031 | the owner's word, each |
| 6 | filesystem, sequential-thinking, magicskills (on hold) | `Load` only | the owner's word, each |

Dependencies of the adopter records (2026-12-28 (final)): magictools' adopter record waits on its 0062 amendment, which adds
the S34 strip filter on `identity.IsPeerVariable` and drops `MCP_SOC_URL` from `serviceEnvKeys` (S18); recall's
adopter record derives `/internal` from `Self()` (S33). *(2026-12-28, S37)* The same 0062 amendment upper-cases each
inherited variable name on Windows before the strip matches it with `identity.IsPeerVariable`, with a Windows test leg
in magictools (for example a `Mcp_Rec_Url` inherited from the parent is removed); this record does not edit magictools.

## Rollback

* Before a tag: revert the phase commits; nothing outside this repository changes.
* After `v0.3.0`: adopters stay on or return to `v0.2.x`; the variable names are unchanged, so an earlier adopter
  binary reads the same `mcp.json` and `servers.yaml` with no configuration change.
* ~~A defect in the registry: a `v0.3.x` patch; adopters bump.~~ *(2026-12-28: no registry.)* A defect in the schema
  or the loader: a patch release; adopters bump. A wrong declaration: that server's own release.

## Completion Criteria

* The MADR is `accepted` and every decided row has its test passing.
* Plants PI1 to ~~PI13~~ ~~PI22~~ ~~PI25~~ PI26 *(2026-12-28; PI25 for S39, PI26 for S40)*, each caught on a scratch copy.
* G-docs, G-layout, G-inventory and G-generate pass; G-preflight green on the three hosts.
* `v0.3.0` tagged by the owner; the adopters' records are listed in the board by the coordinator.

## Execution Record

Not started. Each pass of each phase is numbered here when it runs.
