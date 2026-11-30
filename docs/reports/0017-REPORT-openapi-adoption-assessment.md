# OpenAPI adoption assessment for the go-mcp-lib API

Date: 2026-11-29

Status: complete — the owner ruled on 2026-11-29: "we will not adopt openapi
standards." The ruling is recorded in
[0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md)
(rows OA01 and OA02).

## Finding

go-mcp-lib does not need OpenAPI. Its library API is Go, described by godoc
and fixed by the API inventory and drift checks. Its wire API is MCP: JSON-RPC
2.0 over stdio and Streamable HTTP. The authoritative contract for MCP is its
TypeScript schema and the generated JSON Schema 2020-12 file, and this
repository already generates from that file. OpenAPI describes REST-style HTTP
operations, keyed by path and HTTP method. It cannot express JSON-RPC method
dispatch over one endpoint or the stdio transport. Adopting it would add a
second contract that has to be kept consistent with the first, with no consumer
asking for it.

The overlap that matters is already in place. OpenAPI 3.1 and later use JSON
Schema 2020-12 for schema objects, and MCP tool `inputSchema` and
`outputSchema` use the same dialect. Tool schemas from this library can be
embedded in an OpenAPI document by whoever needs one, without conversion.

This report decides nothing. If the owner wants an OpenAPI bridge, that needs a
MADR.

## Method and limits

- Read the pinned MCP schema input: `schema/inputs/2026-07-28/schema.json`
  declares `"$schema": "https://json-schema.org/draft/2020-12/schema"`.
- Searched the non-test Go sources and `go.mod` of `mcp-server-magictools`,
  `mcp-server-recall`, `mcp-server-duckduckgo`, `gobble-cli` and `mcplib` for
  `openapi`, ignoring case. The only hit was a comment in a magictools secret-redaction
  pattern list (`internal/redact/redact.go:96`). No consumer produces or
  consumes OpenAPI documents.
- External facts come from public documentation fetched 2026-11-29 (sources
  below). Nothing was built or run.

## Standards compared

| Standard | Describes | Fit for go-mcp-lib |
| :--- | :--- | :--- |
| [OpenAPI 3.2.0](https://spec.openapis.org/oas/v3.2) (Sept 2025; 3.1+ fully aligned with JSON Schema 2020-12) | HTTP APIs as paths × HTTP methods × request/response bodies | Poor. MCP has one HTTP endpoint with the method in the JSON-RPC body (the 2026-07-28 `Mcp-Method` header mirrors it), plus a stdio transport OpenAPI cannot describe |
| [OpenRPC 1.4.x](https://spec.open-rpc.org/) | JSON-RPC 2.0 services as methods with params and results; discovery through `rpc.discover` | Closer in shape, but MCP already publishes its own contract and its own discovery RPC (`server/discover`). A second description would duplicate it |
| MCP schema (TypeScript + [JSON Schema 2020-12](https://modelcontextprotocol.io/specification/2026-07-28/schema)) | The protocol itself | Authoritative. Already the generator's input (0002) |
| Go API (godoc, API inventory, `apidiff`) | The library's public surface | Already in place. This is what consumers program against |

## Where OpenAPI could still earn a place

These are optional extensions, outside the core. None of the three planned
consumers needs any of them today. gobble-cli was searched too, but it is not a
consumer.

| Use | What it would be | Placement if wanted |
| :--- | :--- | :--- |
| OpenAPI → MCP tools | Import an existing REST service's OpenAPI document and register each operation as an MCP tool (a common bridge pattern) | A separate package in `fleet/` or its own module, never in `mcp`; its own MADR |
| MCP tools → OpenAPI | Publish a server's tool catalog as an OpenAPI document for non-MCP clients | Same. Tool schemas embed directly, since the dialects match |
| Fleet REST endpoints | A fleet service that also exposes ordinary REST APIs | That service's own repository; unrelated to this library |

## Recommendation

- Do not adopt OpenAPI or OpenRPC as the API description for go-mcp-lib. Keep
  the MCP schema as the single contract source and the Go API inventory as the
  library contract.
- Keep tool schemas valid JSON Schema 2020-12, as 0002 and
  [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](../decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
  FA04 already require. That keeps them directly usable inside OpenAPI 3.1+
  documents.
- If a consumer later needs an OpenAPI bridge, record it as a new MADR scoped
  to an optional package outside the core closure.

## Related records

- [0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md)
- [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](../decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
