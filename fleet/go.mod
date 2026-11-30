module github.com/maccavelli/go-mcp-lib/fleet

go 1.27.0

toolchain go1.27.4

require github.com/maccavelli/go-mcp-lib v0.0.0-20261130054319-db2a6cac5baf

require (
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/modelcontextprotocol/go-sdk v1.8.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.20.0 // indirect
	golang.org/x/sys v0.41.0 // indirect
	golang.org/x/text v0.14.0 // indirect
	golang.org/x/time v0.15.0 // indirect
)

// FA16 option A (0016): fleet develops against the root module in place. A
// consumer of a fleet tag resolves the requirement above; replacements apply
// only inside this module.
replace github.com/maccavelli/go-mcp-lib => ../
