---
status: complete
date: 2026-12-28
---

# Consumer-declared server identity and peer discovery

## Purpose, scope, and authority

The owner re-opened two rows of
[0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](../decisions/0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md)
on 2026-12-28 and asked for the identity and registry model to be researched again. This report records that
research: what the fleet does today, what the MCP specification and its registry work offer, the candidate models
measured against the owner's criteria, and a recommended model. It also lists the rows of 0030 and of
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](../decisions/0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md)
that the new model changes.

This report decides nothing. It changes no code, dependency, tag, service or configuration. The rulings it asks
for are posed as open rows S2 and S7 in the 0030 MADR's dated amendment of 2026-12-28.

The owner's words, 2026-12-28, verbatim:

- On S2 (which server ids exist; the draft proposed a closed registry of eleven ids in go-mcp-lib): "we need to
  research and re-consider these options. i do not want to hard code any of this into the go-mcp-lib as i want to
  keep it as clean and idempotent as possible."
- On S7 (a declared peer whose variable is unset): "we need to re-assess these options also. this needs to be
  flexible, and dynamic, not hard coded or require lists or static registry management. the registry should be
  built based on the consumers, not the other way around."
- On S10: "Loopback only (Recommended)". On S22: "Wait for go-schemagen's first tag (Recommended)". Both decided.

Rulings that still stand (coordinator `fleet/rulings.md`, 2026-12-28, and 0030's context): `MCP_REC_URL` and
`MCP_SOC_URL` continue to exist, configured per server in an IDE's `mcp.json` or in magictools' `servers.yaml`
`env`, so a server works standalone or orchestrated; magictools no longer pushes them; servers call peers' tools
directly through go-mcp-lib (0031), not through bespoke client libraries.

## The owner's criteria, made testable

The owner's words name four properties. Each is restated here as a check a design either passes or fails.

| ID | Criterion | What it means here | How a build would show it |
| :--- | :--- | :--- | :--- |
| C1 | Clean: nothing hard-coded in go-mcp-lib | go-mcp-lib's source and embedded data hold no server name, no id list, no variable name such as `MCP_REC_URL`, no port and no default URL | a test scans the `identity` package's sources and embedded files for any fleet name or variable and fails on one |
| C2 | No list, no static registry to manage | adding, renaming or removing a server or a peer edge needs no go-mcp-lib change and no go-mcp-lib release | the adoption of a new server touches only that server's repository |
| C3 | Idempotent | loading is a pure function of (the consumer's declaration, a snapshot of its environment): the same inputs give an equal result; loading twice gives equal values; the order of declared peers does not change the result; loading writes nothing (no environment, file, log or network) and keeps no package-level mutable state, so two loads in one process cannot interact | `TestLoadIdempotent` (two loads, deep-equal), `TestLoadOrderIndependent`, `TestLoadNoSideEffects` (a recording `Lookup`, no writes), and the package has no package-level `var` other than immutable embedded bytes and a compiled pattern |
| C4 | The registry is built from the consumers | the fleet-wide set of known servers and peer edges is the union of what each server declares in its own repository; nothing upstream of a consumer defines it | a read-only tool derives the set from the consumer repositories and reports conflicts; no runtime reads it |
| C5 | Flexible and dynamic | whether a missing peer is tolerated is the consumer's choice per peer, not a library rule; a server that declares a peer still runs without it unless it says otherwise | S7's ruling, per peer |
| C6 | Canonical and schema-based (owner, 2026-12-27, ruling 2 on magictools 0062) | one standardized object shape, defined by a JSON Schema and built in go-mcp-lib, used by every server | the schema and its generated types live in go-mcp-lib; every declaration validates against it |
| C7 | Standalone equals orchestrated (2026-12-27, ruling 3) | values come from the server's own environment, whoever starts it | unchanged from 0030 S16, S17 |
| C8 | The two variable names stay | `MCP_REC_URL` and `MCP_SOC_URL` keep their names | each consumer declaration names them |

C1 and C6 read as opposites until the parts are separated. The 2026-12-27 ruling asks for a standardized *object*
built in go-mcp-lib; the 2026-12-28 words forbid the *data* being hard-coded there. Both hold when go-mcp-lib owns
the shape (schema, types, loader, validation, the variable-name rule) and each consumer owns its values (its own
name, its peers, their variable names). This is this report's reading of the two rulings, and S2's options put it
to the owner.

## Findings

### F1. How each fleet server refers to recall and socratic-thinker today

Read-only at each repository's checked-out head on 2026-12-28, non-test Go files, by a scratch survey script (not
committed). magictools moved from `5fa32a3` (0030's grounding) to `e8fe1e1`; the others are at 0030's heads.

| Server (head) | Its own `serverInfo.name` | How it reads the peer URLs | Default when unset | When it builds a peer client |
| :--- | :--- | :--- | :--- | :--- |
| mcp-server-recall (`4f79a8c`) | `mcp-server-recall` on stdio (`internal/server/server.go:60-61`, `config.go:24`); `mcp-server-recall-readonly` on `/api` and `mcp-server-recall-internal` on `/api/internal` (`cmd/mcp-server-recall/serve.go:272-284`) | its own CLI reads `MCP_REC_URL` as its own base URL (`internal/config/config.go:320-322`, `cmd/mcp-server-recall/export.go:83`) | none for the URL; listen port 47669 (`config.go:316`) | CLI only: `NewRecallClient(endpoint, "recall-cli")` (`export.go:39`, `import.go:37`, `prune.go:45`) |
| mcp-server-socratic-thinker (`b959d4f`) | `socratic-thinker` (`cmd/mcp-server-socratic-thinker/constants.go:5`, `serve.go:75`) | viper keys `mcp_rec_url`, `mcp_soc_url` bound to the variables (`internal/config/config.go:22-23`, `:45-46`) | recall `http://localhost:47669/mcp`, socratic `http://localhost:47779/mcp` (`config.go:99`, `:110`) | always (`serve.go:62-64`) |
| mcp-server-magictools (`e8fe1e1`) | `mcp-server-magictools` (`cmd/mcp-server-magictools/main.go:407`) | `os.Getenv` then trim (`internal/config/config.go:32-48`) | none | always when set (`main.go:389`); copies both into service definitions (`service_definition.go:38`, `:41`; `service_task_definition.go:48`, `:76`, `:79`; `service.go:272-273`) |
| mcp-server-brainstorm (`0b983df`) | `Brainstorm Analyzer` (`cmd/mcp-server-brainstorm/serve.go:114`, `internal/config/config.go:15`) | viper plus a second `os.Getenv` path (`internal/config/config.go:33-34`, `:51-92`) | recall `…:47669/mcp`, socratic `…:47779/mcp` (`config.go:58`, `:70`, `:81`, `:92`) | only when `IsOrchestratorOwned()` (`serve.go:108-110`, `:166-170`) |
| mcp-server-go-modernizer (`dab536a`) | `mcp-server-go-modernizer` (`cmd/mcp-server-go-modernizer/names.go:4`, `serve.go:118`) | `os.Getenv` (`internal/config/config.go:617-639`) | recall `http://localhost:47669/mcp`, socratic `http://localhost:47779/mcp` (`config.go:620`, `:638`) | always, recall and socratic (`serve.go:84-115`) |
| mcp-server-magicdev (`2338243`) | `magicdev` (`cmd/mcp-server-magicdev/serve.go:95`) | `os.Getenv` (`internal/config/config.go:909`) | recall `…:47669/mcp` (`config.go:912`) | only when `IsOrchestratorOwned()` (`serve.go:344-347`) |
| mcp-server-evolve-plan (`85e96fe`) | `mcp-server-evolve-plan` (`internal/server/server.go:26`) | viper (`internal/config/config.go:44-45`, `:87-105`) | recall `…:47669/mcp`, socratic `…:47779/mcp` (`config.go:93`, `:104`) | only when `IsOrchestratorOwned()` (`serve.go:74-77`) |
| mcp-server-duckduckgo (`fd0887d`) | the name its caller passes (`internal/mcpserver/server.go:17`) | none | none | none |

What this shows:

- **Five self-reported name forms.** Repository names (`mcp-server-magictools`, `mcp-server-go-modernizer`,
  `mcp-server-evolve-plan`, recall on stdio), short names (`socratic-thinker`, `magicdev`), a display phrase
  (`Brainstorm Analyzer`), and door-suffixed names (`mcp-server-recall-readonly`, `-internal`). The one form every
  server already has, and the one `server.json` and Server Cards end their names with, is the repository name.
- **Defaults drift is wider than 0030 recorded.** 0030's facts row "Defaults drift" says magictools and
  go-modernizer default to nothing. At the same head `dab536a`, go-modernizer defaults recall to
  `http://localhost:47669/mcp` and socratic to `http://localhost:47779/mcp`, and evolve-plan (absent from that row)
  does the same. Five of six consumers carry the stale recall default that recall answers with `410 Gone`; only
  magictools has none. The 0030 amendment corrects the row.
- **The orchestrator already keeps a consumer-side name map.** magictools stamps each child with
  `MCP_ORCHESTRATOR_SERVER_NAME=<name>` from its own `servers.yaml` (`internal/client/owner_stamp.go:139`,
  `lifecycle.go:58`). Names there come from the operator's configuration, not from any library.
- **The two variable names cannot be derived from server names.** `MCP_REC_URL` and `MCP_SOC_URL` abbreviate
  `recall` and `socratic-thinker`; no mechanical rule (upper-case, dashes to underscores, as Kubernetes does) turns
  either server name into them.

### F2. What the MCP specification offers for identity and discovery

- **`serverInfo` is advisory.** In the 2026-07-28 revision vendored here, a server's identity travels as
  `_meta["io.modelcontextprotocol/serverInfo"]` (an `Implementation`, `name` and `version` required) on results,
  including the `server/discover` result. The schema says: "The value is self-reported by the server and is not
  verified by the protocol. It is intended for display, logging, and debugging. Clients SHOULD NOT use it to
  change their behavior, and SHOULD NOT rely on it for security decisions." (`schema/inputs/2026-07-28/schema.json`,
  `ResultMetaObject`; the draft discovery page repeats it.)
- **`server/discover` is live, post-connection discovery.** "Servers **MUST** implement it"; it returns
  `supportedVersions`, `capabilities`, `_meta` `serverInfo`, optional `instructions`, `ttlMs` and `cacheScope`.
  Calling it is optional for clients. It answers "who is at this URL", never "where is server X": a client must
  already have the endpoint. (<https://modelcontextprotocol.io/specification/draft/server/discover>)
- **SEP-2127 Server Cards (Final, Extensions Track)** give static, pre-connection metadata for *remote* servers:
  identity (`name`, `version`, `description`, …) and `remotes` (`type`, `url`, headers, variables,
  `supportedProtocolVersions`). Cards "can be hosted at any unreserved URI, with `<streamable-http-url>/server-card`
  reserved as the recommended location", and "If they disagree, clients SHOULD prefer the live `server/discover`
  values". Cards are public and must not carry "internal network topology". Neither cards nor `server.json`
  declare a dependency on another server. (<https://modelcontextprotocol.io/seps/2127-mcp-server-cards>)
- **The card's `name` rule** is reverse-DNS: length 3 to 200, pattern `^[a-zA-Z0-9.-]+/[a-zA-Z0-9._-]+$`, "exactly
  one forward slash separating namespace from server name" (`schema.ts` in
  <https://github.com/modelcontextprotocol/experimental-ext-server-card>).
- **The MCP Registry's `server.json`** describes installable packages with `environmentVariables` (`name`,
  `description`, `isRequired`, `isSecret`, `default`, `choices`) and `remotes` (`type`, `url`). Examples use
  `io.github.<owner>/<server>` names. It has no field for a server's dependency on another server.
  (<https://github.com/modelcontextprotocol/registry/blob/main/docs/reference/server-json/generic-server-json.md>)

Conclusion: the specification gives a server a way to *say* who it is (advisory) and gives a client a way to *ask*
who is at a URL it already holds. It gives no way to find a peer's URL, and nothing that names peers or
dependencies. Where a fleet server finds its peers is outside MCP: configuration, which the owner has already ruled
is each server's environment. The specification's own vocabulary that fits is `server.json`'s per-variable
`isRequired` / `default`, which maps directly onto S7's question.

### F3. Prior art outside MCP

- **Twelve-factor backing services.** "A *backing service* is any service the app consumes over the network as part
  of its normal operation … accessed via a URL or other locator/credentials stored in the config … only the resource
  handle in the config needs to change." The consumer names what it consumes; the platform supplies the locator.
  (<https://12factor.net/backing-services>)
- **Kubernetes service environment variables.** The platform injects `{SVCNAME}_SERVICE_HOST` and
  `{SVCNAME}_SERVICE_PORT` "where the Service name is upper-cased and dashes are converted to underscores", with the
  caveat that a Service created after the Pod is not in the Pod's environment.
  (<https://kubernetes.io/docs/concepts/services-networking/service/#environment-variables>) A derived name works
  when the platform both names the variable and sets it; here the operator sets it by hand in `mcp.json` or
  `servers.yaml`, and the two names the owner kept are not derivable (F1).
- **Go's own registries** (`database/sql.Register`, `image.RegisterFormat`) keep a package-level map filled by
  `init`. That is the form C3 excludes: a second registration in one process changes what a later lookup sees.

### F4. The candidates, measured

| Candidate | C1 | C2 | C3 | C4 | C5 | C6 | C8 | Verdict |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| A. 0030 as drafted: closed registry of eleven ids in go-mcp-lib | fails | fails (a release per server) | passes | fails (built upstream) | per S7 | passes | passes | rejected by the owner's words |
| B. Consumer declaration (self name, peers, each peer's variable) validated by go-mcp-lib's schema and loader; fleet view derived from consumers | passes | passes | passes | passes (derived union) | passes (per-peer flag) | passes | passes (declared) | **recommended** |
| C. Naming convention only: `MCP_<PEER>_URL` derived from the peer's id | passes | passes | passes | partly (no declaration to union) | per S7 | partly | fails unless ids are `rec` and `soc`, which are then the variable names in another form | rejected as the sole mechanism; kept as the validation pattern `^MCP_[A-Z0-9_]+_URL$` |
| D. Discovery through MCP (`initialize` / `server/discover`) | passes | passes | passes | fails (nothing to union before connecting) | n/a | fails (advisory only) | n/a | complementary: a post-connect diagnostic in 0031 (PA11), not a model |
| E. `server.json` / Server Cards as the registry | passes | passes | passes | fails (provider-published, the other way round) | partly (`isRequired`) | partly | passes | out of scope: public, remote, provider-side; field names borrowed where they overlap |
| F. A process-wide `identity.Register` in go-mcp-lib that consumers fill | passes | passes | fails (package-level mutable state) | passes | per S7 | passes | passes | rejected on C3 |

## Recommended model: consumer-declared identity

**go-mcp-lib holds the shape and the rules; each server holds its own facts.** go-mcp-lib's `identity` package
ships a JSON Schema, its generated types, `Parse` and `Load`, the variable-name pattern and the URL checks (S8 to
S11, loopback only); each server declares its own name, the peers it calls and each peer's variable in its own
repository, and the fleet-wide registry is a read-only union of those declarations, computed from the consumers
and never read at run time.

### In go-mcp-lib

- **Schema** `identity/server-identity.schema.json` (JSON Schema 2020-12, embedded): `Declaration` = `name` (the
  server's implementation name, which is also its id; S1's pattern widened as needed for `mcp-server-…`), optional
  `selfEnv` (a provider's own variable, for recall's CLI; S12), and `peers`, an array of `{ name, env, required }`
  where `env` matches `^MCP_[A-Z0-9_]+_URL$` and `required` defaults to false (S7 option 1). `Endpoint` and
  `Identity` as in 0030. No `Registry` definition and no registry file.
- **Types** generated by go-schemagen once it is tagged (S22, decided).
- **API**: `Parse(b []byte) (Declaration, error)` validates a declaration against the schema;
  `Load(d Declaration, opts LoadOptions) (*Identity, error)` with `LoadOptions{Version, Lookup}` reads exactly the
  declared variables through `Lookup`, trims, validates and returns an immutable value. `Identity.Implementation()`
  gives `serverInfo` / `clientInfo` its `name` from the declaration. No exported server name, constant or default.
- **No state**: no `init`, no package-level map, no `Register`. Two servers in one test binary load independently.
- **Checks that prove C1 and C3**: `TestNoFleetNames` (no fleet server name or `MCP_…_URL` literal in the package's
  sources or embedded files, test data excepted), `TestLoadIdempotent`, `TestLoadOrderIndependent`,
  `TestLoadNoSideEffects`.

### In each server

A file with a fixed name, `mcp-identity.json`, beside the server's `main` package, embedded with `//go:embed` and
passed through `identity.Parse`. For example, go-modernizer:

```json
{
  "name": "mcp-server-go-modernizer",
  "peers": [
    { "name": "mcp-server-recall", "env": "MCP_REC_URL" },
    { "name": "mcp-server-socratic-thinker", "env": "MCP_SOC_URL" }
  ]
}
```

A file rather than a Go literal because a fixed filename lets the fleet view read every declaration without
compiling or running anything, and the file is the schema-validated "standardized object" of the 2026-12-27
ruling. The values (`MCP_REC_URL=http://127.0.0.1:47669/api`) stay in `mcp.json` or `servers.yaml`, as ruled.

### The consumer-built registry

A read-only tool reads each registered repository's `mcp-identity.json` and prints the union: servers, peer edges
and variables. It reports, as FAIL lines: one name claimed by two repositories; one peer name declared under two
variables; one variable declared for two peers; a peer name that no repository declares as itself (a typo or an
outside server). Placement: go-shared `scripts/`, by the 2026-11-29 ruling that tooling more than one repository
runs lives there, or the coordinator's `tools/survey.py`, which already walks the fleet. Its output can feed
magictools' `servers.yaml` template comments and docs; nothing loads it at run time.

### Peer validation at run time

None that changes behaviour. After 0031 connects, it may compare the peer's `serverInfo.name` with the declared
peer `name` and emit one diagnostic on a mismatch (0031 PA11, re-grounded), as the specification allows. A Server
Card fetched from `<url>/server-card` would be the pre-connection equivalent; it is out of scope while fleet peers
are loopback only.

### What it costs

- One small JSON file per server and one `Parse` call; no go-mcp-lib release to add a server or a peer.
- Conflicts between consumers are caught by the fleet tool (in CI or a pre-push check), not by the compiler and not
  at run time; two servers can disagree until the tool runs.
- A new tool in go-shared or the coordinator, its own record.
- recall's two door names (`-readonly`, `-internal`) differ from its declared name; under PA11 that is a diagnostic
  on every session unless recall's adoption reports its declared name on both doors (a recall record).

## S7 under the new model

The question: a declared peer's variable is unset, empty or whitespace only. Options, recommended first:

1. **Per-peer `required` in the consumer's declaration, default false.** Unset and optional: `Peer(name)` reports
   not configured, `Identity.Unset()` lists the variable so the server logs one line at start, and the feature that
   needs the peer is off. Unset and required: `Load` fails with `ErrConfig` naming the variable. Cost: one boolean
   in the schema (it mirrors `server.json`'s `isRequired`), two tests; each consumer chooses per peer.
2. **Always absent; no `required` in go-mcp-lib.** Cost: a consumer that cannot run without a peer writes its own
   refusal, so refusal wording and timing differ per server (the drift 0030 set out to remove); the library is one
   field smaller.
3. **A consumer-declared default URL per peer**, used when unset and still checked as loopback. Cost: every consumer
   hard-codes a provider's port and path, which is the drift F1 found (five consumers default recall to `/mcp`,
   which recall answers with `410 Gone`), and a consumer silently talks to whatever listens on that port; it is the
   "hard coded" form the owner ruled out, moved from the library into the consumer.

Not offered: re-reading the variable during the run. A process's environment does not change after start, so a
"dynamic" re-read adds a code path that never sees a new value; a changed value takes effect at the next start
(0030 S19).

## Rows that change under the new model

0030 (marked "to re-ground after S2/S7" in its 2026-12-28 amendment): the design sections "Registry" and "Loader";
S1 (pattern must admit implementation names), S3 (self comes from the declaration, not a library constant), S4
(`implementationName` from the declaration), S5 (variables declared by consumers; consistency by the fleet tool),
S6 (reads the declared variables; the declaration replaces `LoadOptions.Peers`), S12 (`selfEnv`), S14 (no registry
to be missing from; becomes a malformed-declaration case), S15 (duplicate peer within one declaration), S21 (schema
loses `Registry`, gains `Declaration`), S24 (closer alignment with `server.json` names), S26 (docs), S29
(adopters add a declaration file), S30 (the conflict with 0016 disappears: no fleet names in the core), S31 (no
library release per registry change), the "Consequences per consumer" table, the Consequences, and the facts row
"Defaults drift" (corrected). Its PLAN's Phases 1 to 4, test map and plants PI1 and PI7 follow.

0031: the design's `identity.Load(identity.GoModernizer, …)` example and `Set.Peer(id identity.ServerID)` (a peer
is named by its declared name, not a library constant); PA1 and PA16 (configured means declared and set); PA3
(`clientInfo` from the declaration); PA4 (open; its readiness answer meets S7's optional and required peers); PA11
(the comparison is with the declared peer name, and recall's door names trigger it until recall changes); PA28
(rests on S12). The record-review cases on `Self()` and on recall's `serverInfo` name rest on S4 and S12 and are
re-grounded with them.

## Method and evidence

- Read-only, 2026-12-28: this repository at `ce833c0` with 0030 and 0031 as untracked drafts; the consumer
  repositories at the heads in F1. The survey script and its output are in the session scratch directory, not
  committed.
- Web: the MCP draft discovery page, SEP-2127, the Server Card `schema.ts`, the Registry's generic `server.json`
  reference, twelve-factor and the Kubernetes Service page, each cited at its finding.
- No binary, service or configuration file was run or read; no environment variable was printed.
