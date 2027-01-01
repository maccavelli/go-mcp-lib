---
status: accepted
date: 2026-12-28
decision-makers: the owner
consulted: "this repository at 0b3f473 (main), read only; mcp-server-magictools at 5fa32a3 (records 0053, 0056, 0061, 0062); mcp-server-recall at 4f79a8c (records 0016, 0018); mcplib at 940a332 (recall_client.go, socratic_client.go, orchestrator.go); mcp-server-brainstorm 0b983df, mcp-server-go-modernizer dab536a, mcp-server-socratic-thinker b959d4f, mcp-server-magicdev 2338243, mcp-server-evolve-plan 85e96fe; go-schemagen at 83794ea (record 0001); the MCP 2026-07-28 schema vendored here; MCP SEP-2127 and the MCP Registry server.json reference (web)"
informed: "0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md (peer tool access, built on this record); mcp-server-magictools 0062 (paused), whose RC25 this record's S18 contradicts; every fleet MCP server, each declaring its own identity (S2) through its own adoption record; the follow-up record for the fleet identity union tool (S35)"
---

# Define a canonical, schema-based server identity and peer-endpoint object in go-mcp-lib

*Release note, 2026-12-27: the go-sdk v1.9.1 bump ships first as `v0.3.0` and record 0029's releases become `v0.3.1` and `v0.3.2`, so this record's release moves to ~~`v0.4.0`~~ `v0.5.0`; the `v0.3.0` and `v0.2.3` numbers below (S28, Release state) are superseded.*

*Release note, 2026-12-31: `0037-MADR-add-a-json-rpc-error-code-accessor.md` adds an exported accessor, released as `v0.4.0` under the owner's ruling on its row WC30 ("v0.4.0 per precedent (Recommended)": a new export is a minor bump, per `0032-MADR-move-the-go-sdk-pin-to-1-9-1.md` U21 and U31), so this record's release moves from `v0.4.0` to `v0.5.0`. `0029-PLAN-optimise-owned-validation-passes.md` keeps `v0.3.1`.*

## Amendment 2026-12-28: peers map shape and strict decoding

The owner ruled on the shape of `peers` on 2026-12-28, verbatim: "Map, closed values (Recommended)".

* `Identity.peers` stays a map keyed by peer name. Any key is allowed, subject to S1 (the name pattern) and S12 and
  S15 (no self peer; no duplicate name or variable). Each value is an `Endpoint` object, and that object is closed.
* The top-level `Identity` object and every fixed-member object (`Endpoint`, `Declaration`, `PeerDeclaration`) are
  closed (`additionalProperties: false`). The map itself is not closed: it has no fixed members, so closing it would
  refuse every peer. This is the defect the review found: "every object closed" read literally, applied to the map.
* ~~The declaration's `peers` (an array of closed `PeerDeclaration` objects, "The design") is not changed by this
  ruling. Its objects are closed under S14 and S39.~~ *Superseded by the next amendment (declaration peers map).*
* Strict decoding, which the record relies on, is go-schemagen's rule, recorded in go-schemagen
  `0001-MADR-shared-go-stdlib-schema-generator.md` row S54 (decided 2026-12-28): the generated decoders refuse an
  unknown member of every object whose schema says `additionalProperties: false`, with no flag; member names match
  exactly (case-sensitive) on closed objects, so `Required` is refused; this ships in go-schemagen `v0.1.0`.
  go-mcp-lib adds no decoder flag of its own.
* Consequence: a misspelt or wrongly cased member inside a peer object (`requird`, `Required`) makes `Parse` fail with
  `ErrConfig` naming the JSON path (S14, S39).

## Amendment 2026-12-28: the declaration's peers are a map too

The owner ruled on the shape of the declaration file's `peers` on 2026-12-28, verbatim: "Map in both". The question
was whether `mcp-identity.json` (the file go-schemagen generates types for) keeps an array of peers beside the loaded
`Identity.peers` map.

* `peers` in the declaration is a JSON object keyed by peer name (a `ServerName`, S1). Each value is a closed
  `PeerDeclaration` object: `env` (a `PeerEnv`) and `required` (boolean, default `false`). It has **no `name`
  member**, because the key is the name; a `name` member inside a peer value is an unknown member and is refused
  (S14, S39).
* `Identity.peers` is the same map shape, with `Endpoint` values. Name uniqueness holds by construction. A repeated
  key in the file is refused by the decoder, not by a second check (S40).
* Duplicate keys: go-schemagen `0001-MADR-shared-go-stdlib-schema-generator.md` S54 (strict decoding) owns the
  decoder; its rule for a repeated member name of any object, a map included, is refusal, the same rule S14 already
  states for a duplicate member. If that decoder keeps the first or last value instead, `Parse` carries a
  duplicate-key scan of its own; Phase 2's confirmation step names which, and `TestParseDeclaration/duplicate-peer-key`
  fails either way if neither refuses (S40).
* The declaration map has no `additionalProperties: false` (its keys are names, not members), and its key pattern is
  `ServerName`'s (`propertyNames`), so a bad key is refused by the schema and by `Parse` (S1). `maxProperties` is 64.
  Each value is closed under go-schemagen `0001` S54 (exact, case-sensitive member names).
* go-schemagen's `v0.1.0` contents line, "a map keyed by peer name with closed values", is unchanged and now describes
  the declaration as well.
* Rows changed: S1, S2, S12, S14, S15 and S39 (struck through where decided before); new row S40.

## Amendment 2026-12-28: post-acceptance review cases

The post-acceptance missing-case review found two cases in this record. The owner ruled on them on 2026-12-28,
verbatim; each is a decided row (S37, S38) with its test, and its plant is in the PLAN. The status stays `accepted`;
the PLAN stays `proposed`.

* S37 (Windows environment names, S32 and S34): "magictools upper-cases on Windows (Recommended)". Windows
  environment-variable names ignore case, so an inherited `Mcp_Rec_Url` survives a case-sensitive strip and the
  child still reads it as `MCP_REC_URL`. `identity.IsPeerVariable` stays exact and case-sensitive (S34), and its doc
  comment states the Windows rule: on Windows the caller upper-cases the name before matching.
* S38 (loopback URL forms, S10 and S11): "Write the rule (Recommended)". The accepted and refused forms are listed in
  the row, one subtest each in `TestLoadHostPolicy`.

Dependency outside this repository, recorded here and not edited here: **mcp-server-magictools** upper-cases each
inherited name on Windows before `identity.IsPeerVariable` matches it, in its 0062 amendment (the amendment that
already carries S34's filter), with a Windows test leg there (the PLAN's rollout names it). magictools is not edited
by this record.

## Amendment, 2026-12-28 (final): S33 and S34 ruled; the record accepted

The owner ruled on the last two rows of this record on 2026-12-28, verbatim:

* S33: "Optional self, recall adds /internal (Recommended)". `Self()` reports not set when the self variable is
  unset; `Unset()` lists it; recall's CLI derives `/internal` itself; no schema change.
* S34: "Strip by pattern (Recommended)". go-mcp-lib exports `identity.IsPeerVariable`, the pattern
  `^MCP_[A-Z0-9_]+_URL$` and no names; magictools strips every inherited variable it matches before applying each
  server's own `servers[].env`.

Rulings on 0031's rows PA4, PA29, PA30, PA31 and PA32 of the same date are recorded in
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md).
No row remains open in either record, so this record is `accepted` (2026-12-28, decision-makers: the owner). Its PLAN
stays `proposed` until the owner approves it.

Dependencies outside this repository, recorded here and not edited here:

* **mcp-server-magictools:** an amendment to its record 0062 (which is paused) adds the strip filter, built on
  `identity.IsPeerVariable`, with its own test, and removes `MCP_SOC_URL` from `serviceEnvKeys` (S18). That
  amendment is a dependency of the magictools adopter record. This record's PLAN Phase 3 ships the function; the
  filter lands in magictools after this record's release.
* **mcp-server-recall:** its CLI derives `/internal` from `Self()` in its own adopter record (S33); no go-mcp-lib
  change.

The "Still open" and "open rows" statements in the amendments below are history.

## Amendment, 2026-12-28 (later): S2 and S7 ruled; the record re-grounded on consumer-declared identity

The owner ruled on the two re-opened rows on 2026-12-28, verbatim:

* S2: "Declaration file per server (Recommended)".
* S7: "Per-peer 'required' flag (Recommended)".

Rulings that still stand: S10 "Loopback only (Recommended)"; S22 "Wait for go-schemagen's first tag
(Recommended)"; `MCP_REC_URL` and `MCP_SOC_URL` are set per server in `mcp.json` or `servers.yaml` `env`, never
pushed by magictools (coordinator `fleet/rulings.md`, 2026-12-28); servers call peers' tools directly through
go-mcp-lib ([0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md)).
The owner's direction for the model, 2026-12-28: "clean and idempotent"; "flexible, and dynamic, not hard coded or
require lists or static registry management. the registry should be built based on the consumers, not the other way
around."

What the rulings change:

* **go-mcp-lib holds the shape and the rules only.** The `identity` package ships the schema, its go-schemagen
  types, `Parse`, `Load`, the variable pattern `^MCP_[A-Z0-9_]+_URL$` and the loopback checks. It holds no server
  name, no list, no variable name, no port, no default and no package-level mutable state (S2, S36).
* **Each server holds its own facts.** It embeds `mcp-identity.json`: `name` (its repository name, which is also its
  `serverInfo` name), an optional `selfEnv`, and `peers`, ~~each `{ "name", "env", "required" }`~~ an object keyed by
  peer name whose values are `{ "env", "required" }` *(amended 2026-12-28, "Map in both")*, with `required`
  defaulting to false (S2, S7, S12).
* **Withdrawn**, struck through below and kept as history: the embedded registry and its eleven-id table, the
  `RegistryEntry` and `Registry` schema definitions, `defaultPort` and `defaultPath`, the `ServerID` constants and
  `LoadOptions.Peers`.
* **The fleet-wide view** is a read-only union of the declarations, built by a separate tool in its own follow-up
  record and never read at run time (S35).
* **Rows re-grounded:** S1, S3, S4, S5, S6, S12, S14, S15, S21, S24, S26, S29, S31; the design's Schema, Registry
  and Loader; "The two ideas, reconciled"; Decision Drivers; Decision Outcome; "Consequences per consumer";
  Consequences; Confirmation. **Moved out of scope:** S30 (moot: the core gains no fleet names, so 0016's rule holds
  with no note). **New rows:** S33 and S34 (open, from the record review of 2026-12-27 re-grounded), S35 and S36
  (decided, from the S2 ruling).
* **Still open** (listed once in "Open rows across 0030 and 0031" at the end): S33 and S34 here; PA4, PA29, PA30,
  PA31 and PA32 in 0031. This record stays `proposed` until they are ruled.

## Amendment, 2026-12-28: S2 and S7 re-opened, S10 and S22 ruled

The owner ruled on the four open rows on 2026-12-28, verbatim:

* S2: "we need to research and re-consider these options. i do not want to hard code any of this into the
  go-mcp-lib as i want to keep it as clean and idempotent as possible."
* S7: "we need to re-assess these options also. this needs to be flexible, and dynamic, not hard coded or require
  lists or static registry management. the registry should be built based on the consumers, not the other way
  around."
* S10: "Loopback only (Recommended)". Decided; the row below records it.
* S22: "Wait for go-schemagen's first tag (Recommended)". Decided; the row below records it.

The research is [0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md](../reports/0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md).
It finds that the closed registry of eleven ids in go-mcp-lib fails the owner's criteria (nothing hard-coded in
go-mcp-lib, no list to manage, idempotent loading, a registry built from the consumers), and recommends a
consumer-declared model: go-mcp-lib keeps the schema, its generated types, `Parse`, `Load`, the variable-name
pattern and the URL checks, with no server name, variable name, port or default; each server declares its own name,
its peers and each peer's variable in an embedded `mcp-identity.json`; the fleet-wide registry is a read-only union
of those declarations, computed from the consumer repositories and never read at run time. The design below
(Registry, Loader, the eleven-id table) is kept as history until S2 and S7 are ruled; the rows marked "to re-ground
after S2/S7" change with them.

**S2 (re-opened): where a server's identity and its peer set are declared.** *Ruled 2026-12-28 (later): option
1 ("Declaration file per server (Recommended)"); see the row.*

1. *Recommended: a consumer declaration file, schema-validated by go-mcp-lib.* Each server embeds
   `mcp-identity.json` (`name`, its implementation name and id; optional `selfEnv`; `peers` ~~as
   `{name, env, required}`~~ as an object keyed by name, each value `{env, required}`, 2026-12-28) and passes it to `identity.Parse` and `identity.Load`. go-mcp-lib holds no name or list.
   The fleet view comes from a read-only tool (go-shared `scripts/` or the coordinator's survey) that unions the
   declarations and fails on one name claimed twice, one peer under two variables, or one variable for two peers.
   Cost: one small file and one `Parse` call per server; the tool is its own record; disagreements between servers
   surface when the tool runs (CI or pre-push), not at compile time. Tests: `TestParseDeclaration` (each schema
   defect refused), `TestNoFleetNames`, `TestLoadIdempotent`, `TestLoadOrderIndependent`, `TestLoadNoSideEffects`.
2. *A consumer Go value.* Each server passes an `identity.Declaration{…}` literal; no file. Cost: cheapest to build,
   but a fleet view needs Go source parsing or a print flag in every binary, so the consumer-built registry is
   harder to produce; "schema based" holds through the generated types only. Tests: as option 1 minus
   `TestParseDeclaration`.
3. *No declaration.* A server's identity is whatever `Implementation` it passes; peers are bare variables read by a
   helper `identity.Endpoint(env)`; a peer's identity is learned live from its `serverInfo`. Cost: no static fleet
   view at all; the specification says clients "SHOULD NOT use it to change their behavior", so nothing can be
   checked; the five name forms found today stay. Tests: `TestEndpointHelper` only.

**S7 (re-opened): a declared peer's variable unset, empty or whitespace only.** *Ruled 2026-12-28 (later): option 1
("Per-peer 'required' flag (Recommended)"); see the row.*

1. *Recommended: a per-peer `required` flag in the consumer's declaration, default false.* Optional and unset:
   `Peer(name)` reports not configured, `Identity.Unset()` lists the variable for one start-up log line, and the
   feature is off. Required and unset: `Load` fails with `ErrConfig` naming the variable. Cost: one boolean in the
   schema (it mirrors `server.json`'s `isRequired`) and two tests; each consumer chooses per peer. Tests:
   `TestLoadUnsetOptionalPeerAbsent`, `TestLoadUnsetRequiredPeerRefused`.
2. *Always absent; go-mcp-lib has no `required`.* Cost: a consumer that cannot run without a peer writes its own
   refusal, so wording and timing differ per server, the drift this record set out to remove. Test:
   `TestLoadUnsetPeerAbsent`.
3. *A consumer-declared default URL per peer*, used when unset and still checked as loopback. Cost: each consumer
   hard-codes a provider's port and path, the drift observed today (five consumers default recall to `/mcp`, which
   recall answers with `410 Gone`), and a server silently talks to whatever listens there. Test:
   `TestLoadUnsetPeerDeclaredDefault`.

**Rows to re-ground after S2/S7.** In this record: the design's Registry and Loader sections; S1, S3, S4, S5, S6,
S12, S14, S15, S21, S24, S26, S29, S30, S31; "Consequences per consumer"; Consequences; Confirmation; and the
paired PLAN's Phases 1 to 4, test map and plants PI1 and PI7. In
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md):
the design's `identity.Load(identity.GoModernizer, …)` example and `Set.Peer(id identity.ServerID)`; PA1, PA3,
PA4 (open then; ruled 2026-12-28 (final)), PA11 (compares with the declared peer name;
recall reports `mcp-server-recall-readonly` on `/api`), PA16 and PA28; and the record-review cases on `Self()` and
on recall's `serverInfo` name, which rest on S4 and S12. *Done 2026-12-28 (later); see the amendment above.*

**Fact corrected.** The facts row "Defaults drift" is amended below: go-modernizer and evolve-plan also default.

## Context and Problem Statement

Fleet MCP servers reach two other servers over Streamable HTTP: mcp-server-recall (the store) and
mcp-server-socratic-thinker. Each server finds them through two environment variables, `MCP_REC_URL` and
`MCP_SOC_URL`, and each reads them its own way. Nothing names a server canonically: a server's identity is
whatever string it passes to mcplib's client constructor, and a peer's endpoint is whatever that server's own
config code returns.

The owner, ruling on mcp-server-magictools `0062-MADR-remove-recall-from-magictools.md` on 2026-12-27, verbatim:

1. "MCP_REC_URL is going to continue to exist, and point other mcp servers directly to mcp-server-recall so they
   can use it as a backend for various use cases, but the current design and implementation (depending on a recall
   client, rather than just calling the available tooling directly) is going to be completely and totally
   refactored."
2. "this needs to be completely redesigned and refactored so it does not use env vars that may change. it needs to
   be a static, codified schema based, standardized object, such as server-id or similar, and built in go-mcp-lib
   so it is canonical across all mcp servers going forward."
3. "the env var MCP_REC_URL and MCP_SOC_URL will be built into the mcp subservers themselves so they can work with
   recall directly even in standalone mode. magictools no longer sets those and pushes them to subservers, they will
   be configured as env vars in each mcp server's environment per configuration in the IDE mcp server configs (eg:
   mcp.json) or in the magictools servers.yaml env vars sections for each sub server so they work regardless of
   orchestrator managed status."
4. Choices: "New go-mcp-lib record first (Recommended)" for the identity object, and "A fleet record in go-mcp-lib
   (Recommended)" for the recall-access redesign.

This record is (4)'s identity record. The peer tool access that (1) asks for is
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md).

### Why two records

The identity object is data and a loader: a schema, a registry of well-known servers, and one function that reads
a server's own environment into a validated, immutable value. It has no network, no goroutine and no session state,
and it is useful alone (a server's `serverInfo`, a CLI that needs its own server's URL). Peer access is a runtime:
connections, failure, concurrency, closing and result decoding. Their state tables meet different cases, their
reviews need different readers, and the owner asked for them as two choices with the identity first. 0031 imports
this record's package; nothing here depends on 0031.

### Facts grounded at the heads listed in the frontmatter (2026-12-27)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| How recall is reached today | mcplib v1.4.1 `RecallClient`: a go-sdk Streamable HTTP client to a URL, a background reconnect loop with a circuit-breaker flag (`RecallEnabled`), eight sharded async write queues with 15 retries, and about twenty typed wrappers over recall's tools (`SearchScoped`, `SaveToRecallWithNamespace`, `AggregateSessionFromRecall`, `GetOperationalProfile`, …). Its `clientInfo` is `{Name: <caller string>, Version: "1.0.0"}` | mcplib `recall_client.go:24-62`, `:81-189`, `:286-437`, `:583-1090`, `:107-111` |
| How socratic-thinker is reached | mcplib `SocraticClient`, the same pattern, calling the tools `socratic_thinker` and `fetch_hfsc_logs` | mcplib `socratic_client.go:69`, `:259-260`, `:329-330` |
| Who builds a recall client | brainstorm, go-modernizer, socratic-thinker, magicdev, evolve-plan, and magictools until its 0062 lands | `mcplib.NewRecallClient` in each `serve.go` (brainstorm `:170`, go-modernizer `:86`, socratic-thinker `:64`, magicdev `:347`, evolve-plan `:77`); magictools `cmd/mcp-server-magictools/main.go:389` |
| Who builds a socratic client | go-modernizer only | go-modernizer `serve.go:110-111` |
| Calls per server (non-test files) | brainstorm 41 (`AggregateSessionFromRecall` 12, `SaveToRecall` 13, `RecallEnabled` 14); go-modernizer 22; magicdev 9; socratic-thinker 6; evolve-plan 3; magictools 14 | a read-only tally script over each tree (scratch, not committed) |
| How the URL is read: five ways | magictools: `os.Getenv` then trim (`internal/config/config.go:32-48`). brainstorm: viper `BindEnv` plus a second `os.Getenv` path (`internal/config/config.go:33-34`, `:51-96`). socratic-thinker: viper `BindEnv`, also readable from its YAML file (`internal/config/config.go:43-52`, `:93-113`). evolve-plan: viper (`internal/config/config.go:44-45`, `:87-106`). go-modernizer and magicdev: `os.Getenv` (go-modernizer `internal/config/config.go:618`, `:634`; magicdev `internal/config/config.go:909`) | the files |
| Defaults drift | ~~When unset, socratic-thinker, brainstorm and magicdev default recall to `http://localhost:47669/mcp` and socratic to `http://localhost:47779/mcp`; magictools and go-modernizer default to nothing.~~ *Corrected 2026-12-28 (0033 REPORT, F1):* when unset, socratic-thinker, brainstorm, go-modernizer, magicdev and evolve-plan default recall to `http://localhost:47669/mcp`, and all but magicdev default socratic to `http://localhost:47779/mcp` (go-modernizer `config.go:620`, `:638`; evolve-plan `config.go:93`, `:104`); only magictools defaults to nothing. recall now serves `/api` only and answers `/mcp` with `410 Gone`, so every built-in recall default is stale | socratic-thinker `config.go:99`, `:110`; brainstorm `config.go:58`, `:70`, `:81`, `:92`; magicdev `config.go:912`; mcp-server-recall `0018-MADR-serve-http-endpoints-on-api.md` rows A1, A3, A8 |
| Orchestrator coupling | brainstorm uses recall only when `mcplib.IsOrchestratorOwned()` (env `MCP_ORCHESTRATOR_OWNED=true`) is also true, in fourteen handlers | brainstorm `internal/handler/design/tools.go:53-54` and thirteen like it; mcplib `orchestrator.go:13-20` |
| magictools pushes the values | magictools copies its own `MCP_REC_URL` and `MCP_SOC_URL` into the launchd, systemd and Windows service definitions, and children inherit magictools' environment before their `servers[].env` | magictools `service_definition.go:37-41`, `service_task_definition.go:48`, `:75-79`, `service.go:272-273`; 0062's "Who else uses Recall" (`internal/client/lifecycle.go:714-718`) |
| What `MCP_SOC_URL` is | The Streamable HTTP endpoint of mcp-server-socratic-thinker (`mux.Handle("/mcp", …)`, port `MCP_ENDPOINT_API_PORT`, default 47779). socratic-thinker reads its own `MCP_SOC_URL` too, as well as `MCP_REC_URL` | socratic-thinker `cmd/mcp-server-socratic-thinker/serve.go:327-330`, `internal/config/config.go:44-50` |
| recall's doors | `/api` (tools limited by `safeTools`, memories behind `apiallowmemories`) and `/api/internal` (admin); both loopback-only on `127.0.0.1:<MCP_ENDPOINT_API_PORT>`, default 47669. recall's own `export`, `import` and `prune` CLI read `MCP_REC_URL` and append `/internal` | mcp-server-recall 0018 rows A1, A2, A5, A7, A8 |
| A bespoke client was tried and dropped | go-mcp-lib's `fleet/recall` (`New`, `Run`, `WaitReady`, `Get`, `List`, `Search`, `Metrics`, `Save`, `Call`) moved to magictools and was deleted there with zero importers | magictools `0056-MADR-remove-the-execute-pipeline-and-dag-orchestration.md` row D18 (`1854ec7`, `fleet/v0.3.0`); magictools 0053 row R8 |
| This repository's docs still point at it | `docs/guides/migrate-from-mcplib.md:26-29` maps `RecallClient` to `recall.New` (fleet) | the file |
| The MCP spec on identity, 2026-07-28 | `Implementation` (`name`, `version` required; `title`, `description`, `icons`, `websiteUrl` optional). The server's identity travels as `_meta["io.modelcontextprotocol/serverInfo"]` on every result ("Servers SHOULD include this field on every response"), the client's as `_meta["io.modelcontextprotocol/clientInfo"]` on every request. Both are "self-reported … not verified by the protocol … Clients SHOULD NOT use it to change their behavior, and SHOULD NOT rely on it for security decisions". The legacy era carries `serverInfo` in the `initialize` result | `schema/inputs/2026-07-28/schema.json` (`Implementation`, `ResultMetaObject`, `RequestMetaObject`) |
| Spec work on static identity | SEP-2127 (Final, Extensions Track) defines Server Cards: static identity (`name`, `version`, …) plus remote transport endpoints, for pre-connection discovery of remote servers; "If they disagree, clients SHOULD prefer the live `server/discover` values". The MCP Registry's `server.json` names servers in a reverse-DNS `namespace/name` form and declares package `environmentVariables` (`name`, `description`, `isRequired`, `isSecret`, `default`) and `remotes` (`type: streamable-http`, `url`) | <https://modelcontextprotocol.io/seps/2127-mcp-server-cards>; <https://github.com/modelcontextprotocol/experimental-ext-server-card>; <https://github.com/modelcontextprotocol/registry/blob/main/docs/reference/server-json/generic-server-json.md> |
| This repository's shape | Public packages `mcp`, `transport`, `codec`, `protocol`; the layout gate admits exactly two modules (root and `cmd/mcpgen`) and a fixed package map, and refuses any import or `require` of the fleet module | `docs/architecture.md`; `scripts/library_layout.py:9-22`; 0016 rows FR11, FR25 |
| Generators | `cmd/mcpgen` (stdlib only) generates the MCP protocol package only. go-schemagen (stdlib only, Apache-2.0) is the fleet's shared generator; it has no tag and is in its PLAN's lift phases; go-mcp-lib's own adoption of it (protocol parity) is its adoption 2 | go-schemagen `README.md`; its `0001-MADR-shared-go-stdlib-schema-generator.md` rows S22, S34, S40 and Confirmation item 2; its PLAN `status: in-progress` |
| Release state | Tags `v0.2.0`, `v0.2.1`; record 0029 plans `v0.2.2` then `v0.2.3`. The owner paused this repository's active development except named work (coordinator `fleet/rulings.md`, 2026-12-06) and named this record on 2026-12-27 | `git tag`; 0029's README row |

### The two ideas, reconciled

The owner asked for two things that read as opposites: no "env vars that may change", and `MCP_REC_URL` /
`MCP_SOC_URL` set per server in `mcp.json` or `servers.yaml`. They fit once the parts are separated:

* **What is static and codified (in go-mcp-lib, by schema):** the server-id type and the set of well-known ids; for
  each well-known server, its implementation name and, when it serves peers, the one environment variable that
  carries its endpoint and the shape that endpoint must have. A server's own id is a compiled constant. None of
  this can drift: it changes only by a go-mcp-lib release.
* **What is configured (per server, per host):** the endpoint *values*, in the environment a server is started with,
  whether an IDE's `mcp.json` or magictools' `servers[].env` puts them there. That is the owner's third ruling, and
  it is the only way a server works the same standalone and under magictools.
* **The join:** one go-mcp-lib loader reads exactly the variables the registry names, for exactly the peers a
  server declares, validates them, and returns one immutable object. No server calls `os.Getenv` or binds viper for
  these names again, and no server has its own default.

What "may change" meant in the owner's words is read here as the names, meanings and defaults that each server
invented for itself (five readers, three defaults, one of them stale), not the existence of per-host values. Row
S7 is where a residual disagreement could remain (should an unset variable have a codified default?), and it is
open.

*Re-grounded 2026-12-28 (S2 and S7 ruled).* The first bullet above (ids and well-known servers in go-mcp-lib) is
withdrawn. What is static and codified is now in two places, each compiled in: **in go-mcp-lib**, the schema, the
generated types, the loader, the variable pattern `^MCP_[A-Z0-9_]+_URL$` and the URL rules; **in each server**, its
embedded, schema-checked `mcp-identity.json` naming itself, its peers and each peer's variable, which changes only
by that server's own release. What is configured stays the values, per server, per host. The join is `Parse` then
`Load`, which reads exactly the variables the server's own declaration names. S7 is ruled: no default URL anywhere;
an unset optional peer is off, an unset required peer stops the start.

## Decision Drivers

* Canonical across servers: ~~one definition of a server id, one registry of well-known servers, one loader~~
  *(re-grounded 2026-12-28)* one schema, one declaration shape, one loader; the facts are each server's own.
* Clean and idempotent (owner, 2026-12-28): no fleet name, list or default in go-mcp-lib; loading is a pure function
  of the declaration and the environment; the registry is built from the consumers.
* Works standalone and under magictools, with the same configuration path (the owner's third ruling).
* No env drift: names, meanings, validation and defaults live in one schema, not in each server.
* MCP-spec alignment: identity maps onto `Implementation` and `serverInfo` / `clientInfo`, never a competing wire
  field; field names align with SEP-2127 and `server.json` where they overlap.
* Stdlib-only generation (fleet ruling "Generators are Go stdlib", as go-schemagen is).
* go-mcp-lib keeps go-sdk; servers use go-mcp-lib, not go-sdk directly (coordinator `fleet/rulings.md`, 2026-12-13).
* No backward-compatibility engineering (owner, 2026-11-12, reaffirmed 2026-12-05).
* No secrets in configuration values or logs (organization ADR 007).
* Token and request cost: the smallest object that serves both records.

## Considered Options

* A schema-defined identity package in go-mcp-lib with a closed registry and one environment loader
* A schema-defined identity package in go-mcp-lib loading each server's own embedded declaration (added 2026-12-28)
* Codified names only: exported Go constants for the variable names, each server keeps its own reader
* A per-server identity file (JSON or YAML) validated against the schema, replacing the environment variables
* Leave identity to the fleet module in mcp-server-magictools

## Decision Outcome

~~Chosen option: "A schema-defined identity package in go-mcp-lib with a closed registry and one environment loader",
because it is the only option that is static and schema-based (ruling 2), lives in go-mcp-lib (ruling 4), and keeps
the per-server environment variables (ruling 3), while removing every per-server reader and default.~~

*Re-grounded 2026-12-28 (S2 ruled):* Chosen option: "A schema-defined identity package in go-mcp-lib loading each
server's own embedded declaration", because it keeps the object static and schema-based (ruling 2) with its shape
and rules built in go-mcp-lib (ruling 4), keeps the per-server environment variables (ruling 3), removes every
per-server reader and default, and holds no fleet name, list or default in go-mcp-lib, so the registry is built from
the consumers (owner, 2026-12-28).

### The design

**Package.** A new public package `github.com/maccavelli/go-mcp-lib/identity` in the root module. It imports
`protocol` (for `Implementation`) and the standard library; it does not import `mcp` or `transport` (S27).

**Schema.** `identity/server-identity.schema.json`, JSON Schema 2020-12, embedded with `//go:embed` and returned by
`identity.Schema()`. It defines:

* ~~`ServerID`: a string, pattern `^[a-z][a-z0-9-]{0,62}$`.~~ *Re-grounded 2026-12-28:* `ServerName`: a string,
  pattern `^[a-z][a-z0-9-]{0,62}$`, the form of a fleet repository name (S1).
* `Endpoint`: `{ "transport": "streamable-http", "url": <string, maxLength 2048> }`, no other members. The pair
  mirrors a `server.json` / Server Card remote (`type`, `url`).
* ~~`RegistryEntry`: `id` (a `ServerID`), `implementationName` (string), and an optional `peerEnv` object for a
  server that serves peers: `variable` (matching `^MCP_[A-Z0-9_]+_URL$`), `defaultPort` (integer) and
  `defaultPath` (string).~~ *Withdrawn 2026-12-28 (S2).*
* ~~`Registry`: `servers`, an array of `RegistryEntry`.~~ *Withdrawn 2026-12-28 (S2).*
* `PeerEnv` *(added 2026-12-28)*: a string matching `^MCP_[A-Z0-9_]+_URL$`.
* `PeerDeclaration` *(added 2026-12-28)*: ~~`name` (a `ServerName`, the peer's repository name),~~ `env` (a `PeerEnv`)
  and `required` (boolean, default `false`; it mirrors `server.json`'s `isRequired`). *(Amended 2026-12-28, "Map in
  both": no `name` member; the peer's name is its key in `peers`.)*
* `Declaration` *(added 2026-12-28)*: `name` (a `ServerName`, required), `selfEnv` (a `PeerEnv`, optional; S12) and
  `peers` (~~an array of `PeerDeclaration`, optional, at most 64 items~~ an object keyed by peer name, whose
  `propertyNames` match `ServerName` and whose values are closed `PeerDeclaration` objects; optional, at most 64
  properties; *amended 2026-12-28, "Map in both"*).
* `Identity`: ~~`id` (a `ServerID`)~~ `name` (a `ServerName`), `implementation` (`name`, `version`), an optional
  `self` (an `Endpoint`) and `peers` (an object whose keys are ~~`ServerID` values~~ declared peer names and whose
  values are closed `Endpoint` objects). *Amendment 2026-12-28 (peers map shape, S39):* the `peers` map is open on
  its keys (S1, S12, S15) and each value is closed.

Every object with fixed members has `additionalProperties: false`; the two `peers` maps (the declaration's and
`Identity`'s) have none, because their keys are names, not members.

**Declaration (added 2026-12-28, S2).** Each server keeps `mcp-identity.json` in its `main` package directory (where
`//go:embed` can reach it; the fleet tool finds it by its fixed name) and passes the embedded bytes to
`identity.Parse`. go-modernizer's, for example:

```json
{
  "name": "mcp-server-go-modernizer",
  "peers": {
    "mcp-server-recall": { "env": "MCP_REC_URL" },
    "mcp-server-socratic-thinker": { "env": "MCP_SOC_URL" }
  }
}
```

*Amended 2026-12-28 ("Map in both"): this example was an array, `"peers": [ { "name": "mcp-server-recall", "env":
"MCP_REC_URL" }, … ]`; the key is now the name and a `name` member is refused.*

The values (`MCP_REC_URL=http://127.0.0.1:47669/api`) stay in `mcp.json` or `servers.yaml` `env` (ruling 3).

*2026-12-28: the Registry and Loader below are to re-ground after S2/S7; the recommended consumer-declared model has no registry in go-mcp-lib (see the amendment).*
*Re-grounded 2026-12-28 (later): the Registry is withdrawn (S2); the table and the old Loader are kept as history;
the Loader in force follows them.*

~~**Registry.**~~ *Withdrawn 2026-12-28 (S2): no registry, no `registry.json` and no `ServerID` constants exist in
go-mcp-lib; the text and table below are history.* `identity/registry.json`, embedded, validated against `Registry` in a test, and the source of the
`ServerID` constants. Initial content (S2 decides whether the set is closed):

| id | implementationName | peerEnv |
| :--- | :--- | :--- |
| `magictools` | `mcp-server-magictools` | none |
| `recall` | `mcp-server-recall` | `MCP_REC_URL`, port 47669, path `/api` |
| `socratic-thinker` | `mcp-server-socratic-thinker` | `MCP_SOC_URL`, port 47779, path `/mcp` |
| `brainstorm` | `mcp-server-brainstorm` | none |
| `go-modernizer` | `mcp-server-go-modernizer` | none |
| `magicdev` | `mcp-server-magicdev` | none |
| `evolve-plan` | `mcp-server-evolve-plan` | none |
| `duckduckgo` | `mcp-server-duckduckgo` | none |
| `filesystem` | `mcp-server-filesystem` | none |
| `sequential-thinking` | `mcp-server-sequential-thinking` | none |
| `magicskills` | `mcp-server-magicskills` | none |

`defaultPort` and `defaultPath` record where each provider listens by default today, so providers and consumers read
one number; whether a consumer uses them when the variable is unset is S7.

~~**Loader.**~~ *Superseded 2026-12-28 (S2, S7): history; the Loader in force follows.* One entry point:

```go
func Load(self ServerID, opts LoadOptions) (*Identity, error)

type LoadOptions struct {
    Version string                       // build version; required (Implementation.version)
    Peers   []ServerID                   // the peers this server calls, declared in code
    Lookup  func(string) (string, bool)  // nil means os.LookupEnv; tests inject a map
}
```

It reads only the `peerEnv.variable` of each declared peer, plus `self`'s own variable when `self` has one (S12),
trims, validates (S9, S10), and returns an immutable `*Identity` with `ID()`, `Implementation()` (a
`*protocol.Implementation` built from the registry name and `Version`), `Self() (Endpoint, bool)`,
`Peer(ServerID) (Endpoint, bool)` and `Peers()`. Errors wrap `identity.ErrConfig` and name the variable and the
defect, never the value (S25).

**Loader (in force, re-grounded 2026-12-28, S2 and S7).** Two entry points and no package state:

```go
func Parse(b []byte) (*Declaration, error)               // strict decode, schema rules, S14, S15, S12 checks
func Load(d *Declaration, opts LoadOptions) (*Identity, error)

type LoadOptions struct {
    Version string                      // build version; required (Implementation.version)
    Lookup  func(string) (string, bool) // nil means os.LookupEnv; tests inject a map
}

func IsPeerVariable(name string) bool   // S34: reports whether name matches ^MCP_[A-Z0-9_]+_URL$; no name list
// Doc comment (S37, 2026-12-28): the match is exact and case-sensitive. Windows environment names ignore case, so a
// caller that strips inherited variables on Windows upper-cases each name before calling IsPeerVariable.
```

`Load` re-checks the declaration (a hand-built `*Declaration` gets the same checks as a parsed one), then reads
exactly the variables the declaration names, `selfEnv` and each peer's `env`, through `Lookup`; trims; treats empty
as unset; validates each set value (S9, S10, S11); and returns an immutable `*Identity` with `Name()`,
`Implementation()` (a `*protocol.Implementation` built from the declaration's `name` and `Version`),
`Self() (Endpoint, bool)`, `Peer(name string) (Endpoint, bool)`, `Peers()` and `Unset() []string` (the variables
of optional peers that were unset, sorted, for the server's own one start-up log line; S7; `selfEnv` per S33). An unset required peer fails `Load` (S7). `Load` writes nothing: no environment,
file, log or network (S36). Errors wrap `identity.ErrConfig` and name the variable, or the declaration's JSON
path, and the defect, never a value (S25).
**Spec alignment.** A server passes `Identity.Implementation()` as `ServerOptions.Implementation` and, through 0031,
as a peer client's `ClientOptions.Implementation`, so `serverInfo` and `clientInfo` carry the canonical name. No new
`_meta` key and no wire change: the spec makes `serverInfo` self-reported and advisory, so identity checks against
it are diagnostics only (0031 row PA11).

### State table

| ID | Input or state | Resolution | Verification |
| :--- | :--- | :--- | :--- |
| S1 | A ~~`ServerID`~~ `ServerName` value (the declaration's `name` and each ~~peer's `name`~~ key of `peers`, 2026-12-28 "Map in both") | decided: pattern `^[a-z][a-z0-9-]{0,62}$`; empty, upper case, a leading digit or hyphen, a dot, a slash and 64+ characters are refused by the schema and by ~~`ParseServerID`~~ `Parse`. *Re-grounded 2026-12-28:* the pattern admits every fleet repository name (the longest, `mcp-server-socratic-thinker`, is 27 characters) | `TestServerNamePattern` (each refused form; the fleet repository names in `testdata/` accepted) |
| S2 | ~~Which ids exist~~ Where a server's identity and its peers are declared | ~~**open** (options below)~~ ~~**re-opened 2026-12-28**, open~~ decided (owner, 2026-12-28: "Declaration file per server (Recommended)"): each server embeds a schema-checked `mcp-identity.json` with its own `name` (its repository name, which is also its `serverInfo` name), its peers and each peer's variable, and passes it to `Parse` and `Load`. go-mcp-lib holds only the schema, the generated types, `Parse` / `Load`, the pattern `^MCP_[A-Z0-9_]+_URL$` and the loopback checks: no server name, list, variable name, port, default or package-level mutable state. A new server or peer edge needs no go-mcp-lib change | `TestParseDeclaration` (one subtest per schema defect: no `name`, a bad name, an unknown member, a bad `env`, a non-boolean `required`, ~~`peers` not an array~~ `peers` not an object *(2026-12-28)*, 65 peers); `TestNoFleetNames` (no fleet server name and no `MCP_…_URL` literal in the package's non-test sources or embedded files; `testdata/` excepted); `TestNoPackageState` (S36) |
| S3 | Where a server's own ~~id~~ name comes from | decided: ~~a compiled constant passed to `Load` (`identity.Recall`, …)~~ *(re-grounded 2026-12-28)* the `name` of the server's own embedded declaration; never an environment variable, flag or runtime file. That the name equals the repository name is checked by the fleet tool (S35), not at run time | `TestLoadSelfFromDeclaration` (`Name()` equals the declaration's `name`; a recording `Lookup` sees no name variable); API review |
| S4 | `serverInfo` / `clientInfo` | decided: `Implementation()` returns `name` = ~~the registry's `implementationName`~~ the declaration's `name` *(re-grounded 2026-12-28)*, `version` = `LoadOptions.Version`; `Load` refuses an empty version (the runtime refuses one too, `mcp/client.go:76`, `mcp/server.go:87`). Optional `title`, `description`, `icons`, `websiteUrl` stay the server's to set on the returned copy (brainstorm's `Brainstorm Analyzer` can move to `title`) | `TestImplementationFromIdentity`, `TestLoadRefusesEmptyVersion` |
| S5 | The variable for each ~~well-known~~ declared peer | decided ~~(owner rulings 1 and 3): `recall` → `MCP_REC_URL`, `socratic-thinker` → `MCP_SOC_URL`, fixed in the registry; names are unique and match `^MCP_[A-Z0-9_]+_URL$`~~ *(re-grounded 2026-12-28, S2)*: each consumer declares it as the peer's `env`; go-mcp-lib checks the pattern `^MCP_[A-Z0-9_]+_URL$` and uniqueness within one declaration (S15). `MCP_REC_URL` and `MCP_SOC_URL` keep their names (owner rulings 1 and 3) and appear only in consumer declarations, docs and `testdata/`. One peer under two variables across servers is the fleet tool's finding (S35) | `TestParseDeclaration/env-pattern`; `TestLoadDuplicatePeer/env`; `TestNoFleetNames` |
| S6 | Which variables a server reads | decided: only ~~those of the peers it declares in `LoadOptions.Peers`, plus its own (S12)~~ *(re-grounded 2026-12-28)* the `env` of each peer in its declaration, plus its `selfEnv` (S12). A server that declares no peer and no `selfEnv` reads nothing. `LoadOptions.Peers` is withdrawn | `TestLoadReadsOnlyDeclared` (a recording `Lookup` sees exactly the declared names) |
| S7 | A declared peer's variable unset, empty, or whitespace only | ~~**open** (options below)~~ ~~**re-opened 2026-12-28**, open~~ decided (owner, 2026-12-28: "Per-peer 'required' flag (Recommended)"): each peer carries `required`, default `false`. Optional and unset (empty or whitespace-only after the trim counts as unset): `Load` succeeds, `Peer(name)` reports not configured, `Unset()` lists the variable so the server logs one line at start, and the feature that needs the peer is off. Required and unset: `Load` fails with `ErrConfig` naming the variable. No default URL exists anywhere | `TestLoadUnsetOptionalPeerAbsent` (unset, empty and whitespace subtests; listed in `Unset()`); `TestLoadUnsetRequiredPeerRefused` (`errors.Is(err, ErrConfig)`; the message names the variable; no `Identity` returned) |
| S8 | Surrounding whitespace in a value | decided: trimmed (today's behaviour in magictools and socratic-thinker), then validated | `TestLoadTrimsValue` |
| S9 | A malformed value: not a URL, relative, scheme other than `http` / `https`, userinfo present, a fragment, a query, or over 2,048 bytes | decided: `Load` fails with `ErrConfig` naming the variable and the defect class; no partial `Identity` is returned; the server fails to start with that message. Silent disabling is drift | `TestLoadMalformed` (one subtest per defect; `errors.Is(err, ErrConfig)`; the message names the variable) |
| S10 | The URL's host | ~~**open** (options below)~~ decided (owner, 2026-12-28: "Loopback only (Recommended)"): the host is `localhost`, an address in `127.0.0.0/8` or `::1`; any other host fails `Load` with `ErrConfig` naming the variable and the defect class, never the value. *(2026-12-28: the accepted and refused forms are written out in S38)* | ~~per the ruling~~ `TestLoadHostPolicy` (loopback names accepted; a LAN address and a public name refused; one subtest per form of S38) |
| S11 | The URL's path | decided: any absolute path is kept byte for byte; no rewriting, no `/mcp` → `/api` alias. A stale recall path reaches recall's `410 Gone` hint (recall 0018 A3) and surfaces as a peer error in 0031 | `TestLoadKeepsPath` (`/api`, `/mcp`, `/`, a nested path) |
| S12 | A server's own variable (socratic-thinker reads `MCP_SOC_URL`; recall's CLI reads `MCP_REC_URL`) | decided: *(re-grounded 2026-12-28)* declared as the declaration's optional `selfEnv`; read into `Self()`, never into `Peers()`; a peer whose ~~`name`~~ key *(2026-12-28)* equals the declaration's `name`, or whose `env` equals `selfEnv`, is a declaration defect and `Parse` / `Load` fail with `ErrConfig`. What `Self()` gives when `selfEnv` is unset, and a provider with two doors, is S33 | `TestLoadSelfVariable` (value lands in `Self`, absent from `Peers`); `TestLoadRefusesSelfPeer` (~~name~~ name-key and env subtests) |
| S13 | A well-known variable present but not declared (magictools passes its environment to children) | decided: ignored, not read | `TestLoadReadsOnlyDeclared` |
| S14 | ~~A declared peer id that is not in the registry, or has no `peerEnv`~~ *(re-grounded 2026-12-28)* A malformed declaration | ~~decided: `Load` fails with `ErrConfig` (programming error)~~ decided: the registry half is moot (no registry exists). A missing `mcp-identity.json` fails the server's build (`//go:embed`); invalid JSON, a duplicate member name, a schema defect or an unknown member makes `Parse` fail with `ErrConfig` naming the JSON path and the defect. The decode is strict on purpose: the file is the server's own and compiled in, so a misspelt member (`requird`) must fail the build's tests, not silently drop a rule. *Amendment 2026-12-28 (peers map shape):* the strictness is the generated decoder's rule for every closed object, peer objects included: an unknown member is refused with no flag, names match exactly and case-sensitively (`Required` is refused), and the rule ships in go-schemagen `v0.1.0` (go-schemagen `0001-MADR-shared-go-stdlib-schema-generator.md` S54); S39 tests it. `Load` given a nil or hand-built `*Declaration` runs the same checks. Whether a peer `name` belongs to a real server is the fleet tool's (S35) | `TestParseDeclaration` (S2's subtests plus invalid JSON, a duplicate member, an unknown member; the duplicate peer key is `duplicate-peer-key`, S40); `TestLoadValidatesDeclaration` (nil and a zero `Declaration` refused) |
| S15 | A peer declared twice | decided *(re-grounded 2026-12-28)*: within one declaration, ~~two peers with one `name`, or~~ two peers with one `env` make `Parse` / `Load` fail with `ErrConfig`. *(2026-12-28, "Map in both": one name twice is a repeated key, refused by the decoder, S40; the name half of `TestLoadDuplicatePeer` becomes `TestParseDeclaration/duplicate-peer-key`.)* Otherwise the order of `peers` does not change the result (S36) | `TestLoadDuplicatePeer` (~~name and~~ env subtest; the name case is S40) |
| S16 | Where values come from | decided (owner ruling 3): the process environment only, through `Lookup`. No YAML, viper or flag source for these names; an adopter that reads them from its own config file today drops that path | `TestLoadUsesLookupOnly` (a temp config file with the key changes nothing); each adopter's record |
| S17 | Orchestrator status (`MCP_ORCHESTRATOR_OWNED`, service mode, magictools present or not) | decided (owner ruling 3): no effect on `Load` | `TestLoadIgnoresOrchestratorSignals` (same result with each signal set and unset) |
| S18 | magictools' role | decided (owner ruling 3): magictools never sets, copies or forwards `MCP_REC_URL` or `MCP_SOC_URL`; a sub-server gets them from its own `servers[].env` or the IDE's config. Generic environment inheritance is magictools' business (0062 RC13). This contradicts 0062 RC25, which keeps `MCP_SOC_URL` in `serviceEnvKeys`; 0062 is amended in magictools, not here | magictools' own record (its `TestServiceEnvKeysExact` loses `MCP_SOC_URL`); this record's PLAN rollout step names it |
| S19 | The value after `Load` | decided: immutable; accessors return copies; safe for concurrent reads; the environment is read once, and a changed variable takes effect at the next start | `TestIdentityImmutable` (mutating a returned map or `Implementation` does not change the next read); `-race` on a concurrent-reader test |
| S20 | Era | decided: identity is the same for the modern (2026-07-28) and legacy eras; the runtime already places `Implementation` where each era carries it | `TestImplementationFromIdentity` reused by 0031's two-era tests |
| S21 | The schema artifact | decided: JSON Schema 2020-12, embedded, returned by `Schema()`; ~~the registry is checked against it~~ *(re-grounded 2026-12-28)* it defines `ServerName`, `Endpoint`, `PeerEnv`, `PeerDeclaration`, `Declaration` and `Identity`, and no `Registry`; the declarations in `testdata/` are checked against it with this repository's validator (`internal/validation`) in a test, so the schema and `Parse` agree | `TestSchemaExported` (bytes equal the file); `TestDeclarationSchema` (each valid `testdata/` declaration accepted and each defective one refused by both the schema validator and `Parse`) |
| S22 | How the Go types are produced, given go-schemagen has no release | ~~**open** (options below)~~ decided (owner, 2026-12-28: "Wait for go-schemagen's first tag (Recommended)"): the phases after the schema phase start when go-schemagen publishes a tag whose engine renders this schema; a small generator `main` in the `cmd/mcpgen` module runs it, with a `check` mode in `make generate-check` | ~~per the ruling~~ the generated-file check and its plant PI4 |
| S23 | A wire field for identity | decided: none. `serverInfo` / `clientInfo` carry the name (S4); the spec forbids relying on them for behaviour or security | review; 0031 PA11 |
| S24 | SEP-2127 Server Cards and `server.json` | out of scope: they describe public, remote discovery; fleet peers are local *(re-grounded 2026-12-28: they are provider-published and declare no dependency on another server, so they cannot be the consumer-built registry either; 0033 REPORT F2, F4 E)*. Names align where they overlap: `Endpoint` (`transport` ≈ `type`, `url`) and a peer's `required` (≈ `server.json`'s `isRequired`), so a later record can render a card from an `Identity` | none |
| S25 | Secrets and logging | decided: userinfo is refused (S9), no header or token field exists, and no error, log or diagnostic carries a value; messages name the variable only | `TestLoadErrorNamesVariableNotValue` (a sentinel value never appears in any error string) |
| S26 | Docs | decided: package doc comments; a new guide `docs/guides/server-identity.md` (schema, ~~registry~~ *(re-grounded 2026-12-28)* writing and embedding `mcp-identity.json`, `required` and the start-up log line from `Unset()`, `mcp.json` and `servers.yaml` examples setting each peer's variable, and a pointer to the fleet tool's record, S35); `docs/architecture.md` package list; `README.md`; `CHANGELOG.md`; `docs/guides/migrate-from-mcplib.md:26-29` loses the deleted `fleet/recall` rows and points at this record and 0031 | the docs gate; G-docs in the PLAN |
| S27 | Package boundaries | decided: `identity` joins `PACKAGES` in `scripts/library_layout.py`; it imports neither `mcp` nor `transport`; the fleet-module rule (0016 FR25) is unchanged | layout gate case `identity-runtime` (a planted `mcp` import fails); `make gate-selftest` |
| S28 | Release | decided: a minor release, `v0.3.0`, after 0029's `v0.2.3`; the tag is the owner's word | the PLAN's release phase |
| S29 | Adopters | decided: each server adopts in its own small record *(re-grounded 2026-12-28: the record adds its `mcp-identity.json`, embeds it, calls `Parse` then `Load`, logs `Unset()` once at start, and removes its own readers and defaults)*. Servers on hold (coordinator `fleet/rulings.md`, focus list) adopt only on the owner's word | the PLAN's rollout table |
| S30 | 0016's "fleet policy stays out of the core" | ~~decided (owner ruling 2: "built in go-mcp-lib so it is canonical"): the registry is not orchestrator policy and the fleet module stays forbidden; 0016 gets a dated note naming this record~~ out of scope *(re-grounded 2026-12-28)*: moot. Under S2 the core holds no fleet name, list or default, so 0016's rule holds as written and needs no note; the fleet-module rule (0016 FR25) is unchanged | `TestNoFleetNames` (S2) keeps it true |
| S31 | ~~A registry change (a new server, a renamed variable, a new default)~~ *(re-grounded 2026-12-28)* A new server, a new peer edge, or a renamed variable | ~~decided: a go-mcp-lib minor release in v0; adopters move by bumping. A renamed variable is breaking and named in the CHANGELOG~~ decided: a change to that server's own `mcp-identity.json` and its operators' `mcp.json` / `servers.yaml`; no go-mcp-lib change or release. A change to the schema itself (a new member) is a go-mcp-lib minor release in v0, named in the CHANGELOG | `TestNoFleetNames` (nothing fleet-specific to change here); release review for schema changes |
| S32 | Windows | decided: variable names are exact; `os.LookupEnv` is case-insensitive on Windows, which the test accepts | `TestLoadReadsOnlyDeclared` in the pre-push native Windows run |
| S33 | *(added 2026-12-28, record review re-grounded)* `selfEnv` declared but unset; and a provider with two doors (recall serves `/api` and `/api/internal`; its CLI appends `/internal` to `MCP_REC_URL`) | ~~**open**~~ decided (owner, 2026-12-28: "Optional self, recall adds /internal (Recommended)"): `selfEnv` is optional at run time. Declared and unset (empty or whitespace-only after the trim): `Load` succeeds, `Self()` reports not set, and `Unset()` lists the variable. The schema is unchanged: `self` has no `required` flag and no list of doors. recall's CLI derives `/internal` from `Self()` in its own code and refuses in its own words when it is unset; go-mcp-lib holds no path or door | `TestLoadUnsetSelfAbsent` (unset, empty and whitespace subtests: `Load` succeeds, `Self()` reports not set, the variable is in `Unset()`, `Peers()` unaffected); `TestLoadSelfKeepsPath` (a set `selfEnv` value with a path comes back byte for byte; S11); plant PI21 |
| S34 | *(added 2026-12-28, record review re-grounded)* magictools' children inherit its environment before their `servers[].env` (0030 facts), so a peer variable in magictools' own environment reaches every child, and go-mcp-lib holds no list of names to strip | ~~**open**~~ decided (owner, 2026-12-28: "Strip by pattern (Recommended)"): go-mcp-lib exports `identity.IsPeerVariable(name string) bool`, true exactly when `name` matches `^MCP_[A-Z0-9_]+_URL$` (anchored, case-sensitive, no name list, no state). magictools strips every inherited variable it matches before applying each server's own `servers[].env`; that filter and its test are magictools' (a 0062 amendment, a dependency of the magictools adopter record; magictools is not edited here). The same pattern is the one S5 checks in a declaration's `env`. *(2026-12-28, S37: on Windows, where environment names ignore case, magictools upper-cases each inherited name before it calls `IsPeerVariable`; the function itself stays exact and case-sensitive)* | `TestIsPeerVariable` (accepts `MCP_REC_URL`, `MCP_SOC_URL`, `MCP_X1_URL`, `MCP___URL`; refuses the empty string, `MCP_URL`, `MCP__URL`, a lower-case name, `MCP_REC_URL_`, `XMCP_REC_URL`, `MCP_REC_URLS` and a name with a trailing newline); `TestIsPeerVariableMatchesDeclarationPattern` (the function and `Parse`'s `env` check agree over the same cases); plant PI22 |
| S35 | *(added 2026-12-28, S2)* The fleet-wide view: which servers exist, their peer edges and variables | decided (owner, 2026-12-28, S2: the registry "built based on the consumers"): a read-only union of every registered repository's `mcp-identity.json`, built by a separate tool that reports as FAIL lines one name claimed by two repositories, a declared name that differs from its repository's name, one peer under two variables, one variable for two peers, and a peer no repository declares as itself. Nothing reads it at run time. The tool, its placement (go-shared `scripts/` or the coordinator's `tools/`) and its tests are a follow-up record, "fleet identity union tool"; it is outside this record's build | that follow-up record |
| S36 | *(added 2026-12-28, S2)* Idempotence and state | decided (owner, 2026-12-28: "clean and idempotent"): `Parse` and `Load` are pure functions of (the declaration bytes or value, a snapshot of the environment through `Lookup`): equal inputs give deep-equal results; loading twice gives equal values; the order of `peers` does not change the result; neither writes an environment variable, file, log line or network request; the package has no `init` and no package-level `var` other than the embedded schema bytes and the compiled pattern, so two servers in one test binary load independently | `TestLoadIdempotent` (two loads, deep-equal); `TestLoadOrderIndependent` (peers permuted); `TestLoadNoSideEffects` (a recording `Lookup`; `os.Environ()` and the default `log` output unchanged); `TestNoPackageState` (a `go/ast` scan of the package's non-test files finds no `init` and only the two allowed package-level `var` names) |
| S37 | *(added 2026-12-28, post-acceptance review)* Windows environment-variable names ignore case, so an inherited `Mcp_Rec_Url` survives magictools' case-sensitive strip (S34) and the child's lookup of `MCP_REC_URL` still finds it (S32) | decided (owner, 2026-12-28: "magictools upper-cases on Windows (Recommended)"): `IsPeerVariable` stays exact and case-sensitive on every platform; its doc comment states that on Windows the caller upper-cases the name before matching. magictools upper-cases each inherited name on Windows before the strip, in its 0062 amendment, with a Windows test leg there; an adopter dependency, not a go-mcp-lib change. `Load` is unaffected: it reads the declared name through `Lookup` | `TestIsPeerVariable` gains subtests `mixed-case-refused` (`Mcp_Rec_Url`) and `lower-case-refused` (`mcp_rec_url`) on every platform, so the doc comment's premise stays true; the magictools Windows leg is magictools' own test (rollout dependency); plant PI23 |
| S38 | *(added 2026-12-28, post-acceptance review)* Which loopback URL forms S10 and S11 admit | decided (owner, 2026-12-28: "Write the rule (Recommended)"): **accepted** host forms: `localhost` in any letter case; a dotted four-part IPv4 address in `127.0.0.0/8`; `[::1]` (any textual spelling that parses to `::1`). **Refused**, each with `ErrConfig` naming the variable and the defect class `host` (or `path`), never the value: an IPv4-mapped address (`[::ffff:127.0.0.1]`); a zoned address (`[::1%25lo0]`); `localhost.` (trailing dot); IPv4 shorthand (`127.1`); a wildcard (`0.0.0.0`, `[::]`); and a missing or empty path (`http://127.0.0.1:47669`), class `path`, because S11 keeps the path byte for byte and a missing one fails later with a misleading peer error. A path of `/` is a path and stays accepted (S11). The check parses the host with `net/netip` (which rejects shorthand and leading zeros) and compares `localhost` with the case folded, so no prefix or string match decides it | `TestLoadHostPolicy` subtests, one per form: `localhost`, `LOCALHOST`, `127.0.0.1`, `127.255.255.254`, `ipv6-loopback` (accepted); `ipv4-mapped`, `zoned`, `localhost-trailing-dot`, `ipv4-shorthand`, `wildcard-v4`, `wildcard-v6`, `no-path`, `empty-path` (refused: `errors.Is(err, ErrConfig)`, the message names the variable and the class and carries no value); plus the existing LAN and public-name subtests; plant PI24 |
| S39 | *(added 2026-12-28, peers-map ruling)* The shape of `peers` and the closing of its objects | decided (owner, 2026-12-28: "Map, closed values (Recommended)"): `Identity.peers` is a map keyed by declared peer name; each value is a closed `Endpoint` object; the map has no `additionalProperties`, since its keys are names. ~~The declaration's `peers` array of closed `PeerDeclaration` objects is unchanged.~~ *(Superseded 2026-12-28, S40: the declaration's `peers` is a map keyed by peer name too, with closed `PeerDeclaration` values.)* `Parse` refuses an unknown member inside a peer object under go-schemagen `0001` S54 (exact, case-sensitive member names, so `Required` is refused). Two peers in one declaration decode and both reach `Peers()` | `TestParseDeclaration/two-peers` (the map form `{"peers": {"a": {"env": …}, "b": {"env": …}}}` decodes; `Load` gives both in `Peers()`); `TestParseDeclaration/peer-unknown-member` (an extra member and the `Required` spelling in a peer value refused, `errors.Is(err, ErrConfig)`; also a `name` member, S40); plant PI25 |
| S40 | *(added 2026-12-28, "Map in both")* The declaration's `peers` shape; a repeated peer key | decided (owner, 2026-12-28: "Map in both"): `peers` is an object keyed by peer name (key pattern `ServerName`, at most 64 keys); each value is a closed `PeerDeclaration` (`env`, `required`) with no `name` member; `Identity.peers` is the same map. A repeated key is refused with `ErrConfig` naming the JSON path (not the value): by go-schemagen's strict decoder (`0001-MADR-shared-go-stdlib-schema-generator.md` S54 and its duplicate-member rule), confirmed in Phase 2; if that decoder does not refuse, `Parse` scans the raw tokens itself. A `name` member in a peer value is an unknown member and is refused (S14) | `TestParseDeclaration/duplicate-peer-key` (`{"peers": {"a": {"env": "MCP_A_URL"}, "a": {"env": "MCP_B_URL"}}}` refused, `errors.Is(err, ErrConfig)`); `TestParseDeclaration/peer-name-member` (the old array form's `name` member inside a value refused); `TestParseDeclaration/peers-array` (the old array form refused); `TestParseDeclaration/peer-bad-key` (a key failing `ServerName`); plant PI26 |

#### Open rows

*2026-12-28 (later): every row in this list is ruled; the open rows are now S33 and S34, with 0031's, in "Open
rows across 0030 and 0031" at the end of this record.* *2026-12-28 (final): S33 and S34 are ruled too; no row is open.*

* ~~**S2, which ids exist.**~~ *Superseded 2026-12-28: re-opened under the consumer-declared model; the options are in the 2026-12-28 amendment. The options below are history. Ruled later that day: see the row.*
  1. ~~*Recommended: a closed registry.* `ServerID` values outside `registry.json` are refused by `ParseServerID`
     and `Load`; a new fleet server is a registry line and a minor release. Cost: one go-mcp-lib release per new
     server; nothing outside the fleet can use `Load` with its own id. Test: `TestLoadUnknownSelf`.~~
  2. ~~*Open ids, closed peers.* Any id matching S1 may call `Load`; only peers must be registered. Cost: two servers
     can claim one id with no check; "canonical" holds for peers only. Test: `TestLoadOpenSelf`.~~
  3. ~~*Open ids with a reverse-DNS form* (`io.github.<owner>/<name>`, as `server.json`). Cost: longer ids, a second
     pattern, and the fleet's short names change. Test: `TestServerIDReverseDNS`.~~
* ~~**S7, a declared peer's variable unset or empty.**~~ *Superseded 2026-12-28: re-opened under the consumer-declared model; the options are in the 2026-12-28 amendment. The options below are history. Ruled later that day: see the row.*
  1. ~~*Recommended: absent.* `Peer(id)` reports not configured; the feature that needs it is off; the server logs one
     line at start naming the variable. Cost: a standalone server without the variable has no recall, as today in
     magictools and go-modernizer. Test: `TestLoadUnsetPeerAbsent`.~~
  2. ~~*The registry default.* `http://127.0.0.1:<defaultPort><defaultPath>`. Cost: a server silently talks to
     whatever listens on that port; and every consumer depends on the provider keeping its default. Test:
     `TestLoadUnsetPeerDefault`.~~
  3. ~~*Refuse to start.* Cost: every server that declares a peer needs the variable set even when the feature is
     unused. Test: `TestLoadUnsetPeerRefused`.~~
* **S10, the URL's host.** *Ruled 2026-12-28: option 1 (owner: "Loopback only (Recommended)"); see the row.*
  1. *Recommended: loopback only* (`localhost`, `127.0.0.0/8`, `::1`). Matches recall's `127.0.0.1` binding and
     localhost guard; the fleet has no authentication model. Cost: a remote recall needs a later record. Test:
     `TestLoadHostPolicy` (loopback names accepted; a LAN address and a public name refused).
  2. *Loopback over `http`, any host over `https`.* Cost: a remote peer is reachable with no authentication,
     which 0031 does not provide. Test: `TestLoadHostPolicyHTTPS`.
  3. *Any host.* Cost: the same, over plain `http` too. Test: `TestLoadHostPolicyAny`.
* **S22, how the Go types are produced.** *Ruled 2026-12-28: option 1 (owner: "Wait for go-schemagen's first tag (Recommended)"); see the row.*
  1. *Recommended: wait for go-schemagen.* Phases after the schema phase start when go-schemagen publishes a tag
     whose engine renders this schema (enums as constants, closed objects, `Validate`, its neutral runtime, row
     S51); a small generator `main` in the `cmd/mcpgen` module (stdlib, no third module) runs it, with a `check`
     mode in `make generate-check`. Cost: the build waits on go-schemagen's P2 to P5; go-mcp-lib is paused anyway.
     Test: the generated-file check and its plant.
  2. *Pin go-schemagen at a commit pseudo-version now.* Cost: an untagged engine still being lifted; regeneration
     at every bump; go-schemagen's S40 says adopters pin exact versions, which this does. Test: as option 1.
  3. *Hand-write the types now, generate later.* Cost: a second change and a byte diff when go-schemagen lands;
     "schema based" holds only through a conformance test until then. Test: `TestTypesMatchSchema` (each schema
     property has one field with the same JSON name and type).

### Consequences per consumer

*To re-ground after S2/S7 (2026-12-28): under the recommended consumer-declared model each adopter also adds an
`mcp-identity.json`, and `Load` takes its declaration instead of a library constant.*

*Re-grounded 2026-12-28 (later), in force.* Each adopter writes its `mcp-identity.json`, embeds it, and calls
`identity.Parse` then `identity.Load` with its build version; the table below shows each declaration's content. The earlier table
follows it as history.

| Consumer | Its declaration (`name`; `peers` as a map of peer name to `env` / `required`, 2026-12-28) | Other migration | Its record |
| :--- | :--- | :--- | :--- |
| mcp-server-duckduckgo (focus) | `mcp-server-duckduckgo`; no peers | `Implementation()` into `ServerOptions` (today it reports whatever name its caller passes) | its own adoption record |
| mcp-server-magictools (focus) | `mcp-server-magictools`; no peers after 0062 | templates and docs show each sub-server's peer variables under its `servers[].env`; `MCP_SOC_URL` leaves `serviceEnvKeys` and the service definitions (S18); it strips every inherited variable matching `identity.IsPeerVariable` before each child's own `servers[].env` (S34) | 0062 amendment, then its adoption record |
| mcp-server-recall (on hold) | `mcp-server-recall`; `selfEnv` `MCP_REC_URL`; no peers | its CLI's base URL is `Self()` (S12, S33); its `serverInfo` becomes `mcp-server-recall` on stdio, and on `/api` and `/api/internal` as 0031 PA32 is ruled; its listen port stays its own setting | its own record |
| mcp-server-socratic-thinker (on hold) | `mcp-server-socratic-thinker`; `selfEnv` `MCP_SOC_URL`; peer `mcp-server-recall` / `MCP_REC_URL` / optional | `serverInfo` changes from `socratic-thinker`; its viper keys, YAML path and stale defaults go | its own record |
| mcp-server-go-modernizer (on hold) | `mcp-server-go-modernizer`; peers recall / `MCP_REC_URL` and socratic-thinker / `MCP_SOC_URL`, both optional | its two stale defaults go | its own record |
| brainstorm, magicdev, evolve-plan (on hold) | each its repository name; peer recall / `MCP_REC_URL`, optional (none of them builds a socratic client today, so their `MCP_SOC_URL` defaults go undeclared) | brainstorm drops the `IsOrchestratorOwned` gate (S17) and reports `mcp-server-brainstorm` instead of `Brainstorm Analyzer` (S4); magicdev reports `mcp-server-magicdev` instead of `magicdev` | each its own record |
| filesystem, sequential-thinking, magicskills (on hold) | each its repository name; no peers | identity only | each its own record, when the owner resumes them |
| mcplib (not on the focus list) | none | unchanged; its `RecallClient` and `SocraticClient` retire when their last caller has adopted 0031 | none here |

Whether a peer is `required` is each adopter's choice in its own record; every row above shows the default, optional,
because each of these servers already runs with recall unreachable (mcplib's `RecallEnabled` gate).

*History (before 2026-12-28 (later)):*

| Consumer | Migration | Its record |
| :--- | :--- | :--- |
| mcp-server-duckduckgo (focus) | `Load(identity.DuckDuckGo, {Version})`, `Implementation()` into `ServerOptions`; no peers | its own adoption record |
| mcp-server-magictools (focus) | `Load(identity.Magictools, …)` for `serverInfo`; no peers after 0062; templates and docs show `MCP_REC_URL` / `MCP_SOC_URL` under each sub-server's `servers[].env`; `MCP_SOC_URL` leaves `serviceEnvKeys` and the service definitions (S18) | 0062 amendment, then its adoption record |
| mcp-server-recall (on hold) | `Load(identity.Recall, …)`; the CLI's base URL is `Self()` (S12) instead of `ResolveRecallURL`; its listen port stays its own setting, matching `defaultPort` | its own record |
| mcp-server-socratic-thinker (on hold) | `Load(identity.SocraticThinker, {Peers: [Recall]})`; its viper `mcp_rec_url` / `mcp_soc_url` keys and stale defaults go | its own record |
| mcp-server-go-modernizer (on hold) | `Peers: [Recall, SocraticThinker]` | its own record |
| brainstorm, magicdev, evolve-plan (on hold) | `Peers: [Recall]`; brainstorm drops the `IsOrchestratorOwned` gate (S17) | each its own record |
| filesystem, sequential-thinking, magicskills (on hold) | identity only | each its own record, when the owner resumes them |
| mcplib (not on the focus list) | unchanged; its `RecallClient` and `SocraticClient` retire when their last caller has adopted 0031 | none here |

## Consequences

*To re-ground after S2/S7 (2026-12-28): the two "Bad" items about fleet names in the core and a release per new
server do not apply to the recommended consumer-declared model; a conflict between two servers' declarations is
caught by the fleet tool instead of the compiler.*

*Re-grounded 2026-12-28 (later), in force:*

* Good, because every server names itself and its peers one way, in one schema-checked file, and a name changes only
  by that server's own release.
* Good, because go-mcp-lib holds no fleet name, list or default: a new server or peer edge needs no go-mcp-lib
  release, and 0016's rule holds (S2, S30, S31).
* Good, because loading is stateless and idempotent, so tests and multi-server binaries load independently (S36).
* Good, because whether a missing peer stops a server is each consumer's choice per peer (S7).
* Good, because the same environment variable works under an IDE and under magictools, and orchestrator status
  stops mattering.
* Good, because five readers and five stale defaults become one loader, and a malformed value fails loudly.
* Neutral, because the variable names do not change, so an earlier binary still reads the same configuration.
* Bad, because two servers' declarations can disagree (one peer under two variables) until the fleet tool runs; the
  compiler and the runtime do not catch it, and the tool is its own record (S35).
* Bad, because each server carries one more file and one more start-up step.
* Bad, because the build waits on go-schemagen's first tag (S22).
* Bad, because servers whose `serverInfo.name` is not their repository name today (`socratic-thinker`, `magicdev`,
  `Brainstorm Analyzer`, recall's door names) change their reported name at adoption.

*History (before 2026-12-28 (later)):*

* Good, because every server names itself and its peers one way, and the names cannot drift without a release.
* Good, because the same environment variable works under an IDE and under magictools, and orchestrator status
  stops mattering.
* Good, because five readers and three defaults (one stale) become one loader, and a malformed value fails loudly.
* Good, because `serverInfo` / `clientInfo` become canonical with no wire change.
* Neutral, because the variable names do not change, so an earlier binary still reads the same configuration.
* Bad, because go-mcp-lib's core gains fleet-specific names, which 0016 kept out; the owner's ruling decides it (S30).
* Bad, because with S2 option 1 every new fleet server costs a go-mcp-lib release.
* Bad, because the build may wait on go-schemagen (S22 option 1).
* Bad, because a server whose `serverInfo.name` differs from its registry name today (for example the short names
  passed to mcplib) changes its reported name at adoption.

## Confirmation

The record is confirmed when every decided row's test exists and passes, each seen to fail on its plant in the
paired PLAN, the layout gate refuses a planted `identity` → `mcp` import, the docs gate passes, and the open rows
S2, S7, S10 and S22 are ruled and recorded as rows (S10 and S22 ruled 2026-12-28; S2 and S7 re-opened that day). *To re-ground after S2/S7 (2026-12-28).*
*Re-grounded 2026-12-28 (later), in force:* the record is confirmed when every decided row's test exists and passes,
each seen to fail on its plant in the paired PLAN; `TestNoFleetNames` and `TestNoPackageState` pass and each fails on
its plant (a fleet name in a source file; a package-level cache); the layout gate refuses a planted `identity` →
`mcp` import; the docs gate passes; S2, S7, S10 and S22 are recorded as decided rows (done 2026-12-28); and the open
rows S33 and S34 are ruled and recorded as rows (done 2026-12-28 (final)); `TestIsPeerVariable` and `TestLoadUnsetSelfAbsent` pass and each fails on its plant (PI22, PI21); S37 and S38 recorded as decided rows (done 2026-12-28, post-acceptance review) with `TestIsPeerVariable`'s case subtests and `TestLoadHostPolicy`'s per-form subtests passing, each failing on its plant (PI23, PI24). The fleet tool (S35) is confirmed by its own record. The paired plan is
[0030-PLAN-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-PLAN-define-a-canonical-server-identity-and-peer-endpoint-schema.md).

## Pros and Cons of the Options

### A schema-defined identity package in go-mcp-lib with a closed registry and one environment loader

*Not chosen as of 2026-12-28 (owner: "i do not want to hard code any of this into the go-mcp-lib").*

* Good, because it is static, schema-based and in go-mcp-lib, as ruled, and keeps the per-server variables.
* Good, because the loader removes every per-server reader and default.
* Neutral, because it adds a public package and a layout-gate entry.
* Bad, because it puts fleet names in the core library.
* Bad, because every new server or peer edge needs a go-mcp-lib release (added 2026-12-28).

### A schema-defined identity package in go-mcp-lib loading each server's own embedded declaration

*Added 2026-12-28; chosen (S2).*

* Good, because the shape, the loader and the rules are canonical in go-mcp-lib (rulings 2 and 4) while every fleet
  fact lives in the server that owns it, so the registry is built from the consumers.
* Good, because a fixed file name lets a read-only tool union the fleet's declarations without compiling or running
  anything (S35).
* Good, because `Load` is stateless and idempotent (S36).
* Neutral, because it adds a public package and a layout-gate entry.
* Bad, because cross-server disagreements wait for the fleet tool instead of failing a build.

### Codified names only: exported Go constants for the variable names, each server keeps its own reader

* Good, because it is a few lines.
* Bad, because validation, trimming and defaults stay per server, which is the drift ruling 2 names.
* Bad, because nothing is schema-based.

### A per-server identity file (JSON or YAML) validated against the schema, replacing the environment variables

* Good, because the whole object is one validated document.
* Bad, because it contradicts ruling 3: the values are environment variables in `mcp.json` or `servers.yaml`.
* Bad, because every server needs a file location rule on three operating systems.
* Neutral (added 2026-12-28), because the chosen option keeps this option's validated file for the *names* only,
  compiled into the binary, so the values stay in the environment and no run-time file location exists.

### Leave identity to the fleet module in mcp-server-magictools

* Good, because the core library stays fleet-free.
* Bad, because ruling 2 says "built in go-mcp-lib", and ruling 3 says servers must work without magictools; a
  standalone server importing magictools' module to learn its own name inverts that.

## More Information

* Read-only grounding on 2026-12-27; no binary, service or configuration file was run or read beyond source.
* Related here: 0016 (FR11, FR25), 0029 (release order), the peer-access record 0031.
* Related elsewhere: mcp-server-magictools `0062-MADR-remove-recall-from-magictools.md` (RC13, RC25, RC26),
  `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` (R2, R4, R8),
  `0056-MADR-remove-the-execute-pipeline-and-dag-orchestration.md` (D18); mcp-server-recall
  `0018-MADR-serve-http-endpoints-on-api.md`; go-schemagen `0001-MADR-shared-go-stdlib-schema-generator.md`.
* Finding outside this record's cases, for socratic-thinker's own record: it listens on `:<port>` (all
  interfaces, `serve.go:330`), not loopback, unlike recall.
* Finding outside this record's cases, for brainstorm's own record: `peer_review.go:93` calls `run_pipeline`
  through its recall client; recall has no such tool.
* Research behind the 2026-12-28 re-grounding:
  [0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md](../reports/0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md).
* Follow-up record named by S35 (not yet written): "fleet identity union tool", the read-only tool that unions every
  registered repository's `mcp-identity.json` and reports conflicts; its placement (go-shared `scripts/`, by the
  2026-11-29 shared-tooling ruling, or the coordinator's `tools/survey.py`) is decided there.

## Open rows across 0030 and 0031

*2026-12-28 (final): all seven rows below are ruled by the owner; the ruling is the first line of each row, and the options are kept as history. No row is open.*

*Added 2026-12-28 (later). The same list closes both records, so the owner gets one prompt. Seven rows: S33 and S34
in [0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md);
PA4, PA29, PA30, PA31 and PA32 in
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md).
Options are recommended first, each with its cost and its test. S33, S34 and PA29 to PA32 come from the 2026-12-27
record review, re-grounded on the S2 and S7 rulings; the owner has not ruled on any of them.*

**0030 S33: `selfEnv` declared but unset, and a provider with two doors.** *Ruled 2026-12-28: option 1, "Optional self, recall adds /internal (Recommended)".* recall's CLI reads `MCP_REC_URL` and
appends `/internal` (mcp-server-recall `cmd/mcp-server-recall/export.go:83`, 0018 A8); recall's server listens on
its own port setting, not on that variable (`internal/config/config.go:316`); socratic-thinker reads its own
`MCP_SOC_URL`.

1. *Recommended: optional, one self endpoint.* Unset: `Load` succeeds, `Self()` reports not set, `Unset()` lists the
   variable. recall's CLI derives `/internal` from `Self()` in recall's own code, as today, and refuses in its own
   words when unset. Cost: no schema change, one test; a recall command run without the variable fails in recall,
   not in `Load`. Test: `TestLoadUnsetSelfAbsent`.
2. *`self` as `{ "env", "required" }`, mirroring a peer.* Required and unset fails `Load`. Cost: one more object and
   two tests; recall's server serves without the variable, so it could not set `required`, and the flag helps only a
   CLI-only binary. Test: `TestLoadUnsetRequiredSelfRefused`.
3. *`self` as a list of doors, each `{ "path", "env", "required" }`.* recall declares `/api` and `/api/internal`
   under two variables. Cost: a new operator variable for recall beside the two the owner kept, a schema array and a
   recall CLI change, for the one server with two doors. Test: `TestLoadSelfDoors`.

**0030 S34: peer variables inherited through magictools.** *Ruled 2026-12-28: option 1, "Strip by pattern (Recommended)".* magictools' children inherit its environment before
their `servers[].env` (0030 facts, "magictools pushes the values"); 0030 S18 leaves generic inheritance to
magictools (0062 RC13); go-mcp-lib has no list of names to strip (0030 S2).

1. *Recommended: strip by the pattern.* go-mcp-lib exports `identity.IsPeerVariable` (the pattern
   `^MCP_[A-Z0-9_]+_URL$`, no names); magictools removes every inherited variable it matches before applying each
   child's `servers[].env`, in its 0062 amendment. Cost: one function and one test here, one filter and its test in
   magictools; an operator who set a peer variable once on magictools sets it per child, which ruling 3 already asks;
   a non-fleet child that expects an inherited `MCP_…_URL` loses it. Test: `TestIsPeerVariable` here; magictools'
   own.
2. *magictools strips `MCP_REC_URL` and `MCP_SOC_URL` by name.* go-mcp-lib unchanged. Cost: a name list in magictools
   that misses any variable a consumer declares later, the list the owner ruled out, moved. Test: magictools' own.
3. *No stripping (0030 S18 and 0062 RC13 as written).* Cost: a peer variable in magictools' own environment (an IDE entry,
   an old service definition) reaches every child and turns optional peers on without their own configuration, the
   push the owner ruled out, by inheritance. Test: none.

**0031 PA4: connection lifecycle and readiness** *(ruled 2026-12-28: option 1, "Connect on first call (Recommended)")* (re-grounded on 0030 S7: an unset optional peer is never available; a
required peer cannot be unset, because `Load` fails). mcplib's background loop makes `RecallEnabled()` a free check
that fourteen brainstorm handlers make.

1. *Recommended: lazy connect, cached last outcome.* No goroutine; the first call connects; every call records its
   outcome; `Peer.Available()` returns the last one (unknown before the first call, reported as "try") and never
   blocks. Cost: the first call after a peer restart pays one failed attempt; callers wanting certainty call `Probe`.
   Test: `TestAvailableTracksLastOutcome` (unknown, true, false after `ErrUnavailable`, true after recovery; no
   goroutine left after `Close`).
2. *A background monitor per peer.* Cost: a goroutine and a timer per peer per process, idle traffic to recall, and a
   race-test surface. Test: `TestMonitorUpdatesAvailability` under `-race -count=50`.
3. *Lazy connect only, no `Available()`.* Cost: callers call `Probe` (one round trip per handler) or call and handle
   `ErrUnavailable`; brainstorm's pattern changes shape. Test: none beyond PA5.

**0031 PA29: a legacy session made stale by a peer restart.** *Ruled 2026-12-28: option 1, "Reconnect + resend once (Recommended)".* go-sdk v1.9.1 returns `ErrSessionMissing` when a
request carrying a session id is answered HTTP 404 (go-sdk `mcp/streamable.go:2839-2843`); the 404 means the peer
never dispatched that request.

1. *Recommended: one reconnect and one resend on `ErrSessionMissing` only.* The session is discarded, one new
   connection is made and the same request is sent once more; every other failure follows PA5 (no retry). Cost: one
   code path and a test with a restarted legacy fixture; safe for writes because the first request reached no
   handler. Test: `TestLegacySessionMissingResendsOnce` (the fixture counts one dispatched call; a second 404 returns
   `ErrUnavailable`).
2. *No resend.* `ErrUnavailable`, the session discarded, the caller retries. Cost: after each recall restart every
   legacy caller's next call fails, and a write is lost unless the caller retries. Test:
   `TestLegacySessionMissingUnavailable`.
3. *One resend on any transport failure.* Cost: can double a non-idempotent `save_to_recall` when the failure came
   after dispatch, which PA5 forbids. Test: `TestResendOnceOnFailure`.

**0031 PA30: where closing a session runs.** *Ruled 2026-12-28: option 1, "Off the call path, in parallel (Recommended)".* A session's close is bounded by `shutdownLimit`, 5 s, in record 0029's
uncommitted Phase 3 tree (`mcp/client.go:407-419`, `mcp/subscriptions.go:20`); a legacy close sends `DELETE`.

1. *Recommended: off the call path, `Set.Close` in parallel.* A session discarded by PA5 or PA29 closes in a
   goroutine under the runtime's bound; `Set.Close` closes every peer at once, waits for those and for any off-path
   closes, and returns the joined errors; nothing outlives `Set.Close`. Cost: goroutines under the repeat-race rule,
   two tests. Tests: `TestDiscardClosesOffPath` (the failing call returns before a stalled close ends);
   `TestSetCloseParallel` (two stalled peers finish within one bound; the goroutine count returns to its baseline).
2. *On the call path; `Set.Close` in sequence.* Cost: a failed call can return up to 5 s after its error, and
   `Set.Close` takes up to 5 s per peer. Test: `TestSetCloseSequential`.
3. *Discarded sessions are not closed; `Set.Close` in parallel.* Cost: a legacy peer keeps an orphan session until
   its own expiry, with no `DELETE`. Test: `TestDiscardDoesNotClose`.

**0031 PA31: unknown members in a decoded result.** *Ruled 2026-12-28: option 3, "Caller chooses per call" (not the recommended option); the API is designed in 0031's PA31 row.* PA9 says "strict decoder", but `codec.Unmarshal` calls JSON v2
`json.Unmarshal` without `RejectUnknownMembers` (`codec/v2.go:45-50`): an unknown member is skipped, a duplicate
member is refused (`ValidateRaw`), and names match by exact case.

1. *Recommended: tolerant, stated.* `CallToolAs` skips unknown members and refuses duplicates and type mismatches,
   as `codec.Unmarshal` does today, so a peer adds a result field without breaking callers, which suits recall's
   run-time tool set. Cost: a caller's misspelt field decodes as zero; its own tests catch that. Tests:
   `TestCallToolAsUnknownField` (skipped, decode succeeds); `TestCallToolAsDuplicateMember` (refused).
2. *Strict.* An unknown member is refused. Cost: every field a peer adds breaks every caller until each updates its
   type, a lockstep release across the fleet. Test: `TestCallToolAsUnknownField` (refused).
3. *The caller's choice.* Tolerant by default, a `peer.Strict()` call option. Cost: a wider API and both tests.
   Test: both subtests.

**0031 PA32: recall's per-door `serverInfo` names under PA11.** *Ruled 2026-12-28: option 1, "Keep check exact; recall fixes its names (Recommended)".* recall reports `mcp-server-recall-readonly` on
`/api` and `mcp-server-recall-internal` on `/api/internal` (`cmd/mcp-server-recall/serve.go:272-284`); its
consumers declare the peer `mcp-server-recall` (0030 S2: a server's name is its repository name).

1. *Recommended: PA11 stays exact; recall reports its declared name on every door.* recall's own adoption record
   makes `serverInfo.name` `mcp-server-recall` on each door (a door may differ in `title`), and the rollout adopts
   recall before its callers (0030 PLAN rollout order 3, callers 4 and 5). Cost: a change in recall's on-hold record;
   a caller that adopts first sees one diagnostic per session until then. Test: `TestServerInfoMismatchDiagnostic`
   unchanged.
2. *PA11 accepts the declared name or the declared name plus `-` and a suffix.* Cost: a naming rule in go-mcp-lib
   that guesses fleet suffixes; a real mismatch such as `mcp-server-recall-old` passes. Test:
   `TestServerInfoSuffixAccepted`.
3. *Drop PA11.* Cost: a variable pointing at the wrong server (`MCP_REC_URL` at socratic-thinker's port) shows only
   as PA8 unknown-tool errors. Test: none.
