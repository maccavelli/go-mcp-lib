// Package fleet is the root of the fleet helper module, which replaces the
// MCP-facing helpers of mcplib for the fleet's servers (0016 FA16 option A).
//
// The module imports the core github.com/maccavelli/go-mcp-lib packages and is
// never imported by them, so fleet policy stays out of the core dependency
// closure. Its packages are:
//
//   - recall: a dual-era client for mcp-server-recall;
//   - diagnostics: a bounded log buffer and the get_internal_logs tool;
//   - orchestrator: owned-mode detection and the orchestrator signal, carried
//     in result _meta (FA17);
//   - stdio: expected-shutdown classification for stdio servers.
//
// This package itself declares nothing.
package fleet
