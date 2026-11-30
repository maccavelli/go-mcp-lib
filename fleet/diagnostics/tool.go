package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// ToolName is the fleet's diagnostic tool.
const ToolName = "get_internal_logs"

// Default tool bounds, matching mcplib's defaults for lines.
const (
	DefaultToolLines      = 25
	DefaultToolMaxLines   = 1000
	DefaultMaxOutputBytes = 256 << 10

	maxDomainBytes = 150
)

// Result texts for nothing to show, as mcplib returned them.
const (
	NoLogs           = "[NO LOGS AVAILABLE]"
	NoLogsForSession = "[NO LOGS AVAILABLE FOR SESSION]"
)

// ToolOptions bound get_internal_logs. A zero field selects its default; a
// negative field is rejected.
type ToolOptions struct {
	// DefaultLines is returned when the caller omits max_lines or sends a
	// value of zero or less. It must not exceed MaxLines.
	DefaultLines int
	// MaxLines caps max_lines.
	MaxLines int
	// MaxOutputBytes caps the result text; the newest lines are kept.
	MaxOutputBytes int
}

func (o *ToolOptions) resolved() (ToolOptions, error) {
	var resolved ToolOptions
	if o != nil {
		resolved = *o
	}
	if resolved.DefaultLines < 0 || resolved.MaxLines < 0 || resolved.MaxOutputBytes < 0 {
		return resolved, errors.New("diagnostics: tool bounds must not be negative")
	}
	if resolved.DefaultLines == 0 {
		resolved.DefaultLines = DefaultToolLines
	}
	if resolved.MaxLines == 0 {
		resolved.MaxLines = max(DefaultToolMaxLines, resolved.DefaultLines)
	}
	if resolved.MaxOutputBytes == 0 {
		resolved.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if resolved.DefaultLines > resolved.MaxLines {
		return resolved, errors.New("diagnostics: DefaultLines must not exceed MaxLines")
	}
	return resolved, nil
}

// ToolInput is get_internal_logs' input, as mcplib's DiagnosticInput.
type ToolInput struct {
	// SessionID keeps only lines containing this correlation ID.
	SessionID string `json:"session_id,omitzero"`
	// MaxLines asks for this many of the newest lines.
	MaxLines int `json:"max_lines,omitzero"`
}

// RegisterTool registers get_internal_logs on server, serving buffer's
// newest lines. domain names the server in the tool description, which is
// templated as mcplib templated it so the orchestrator's index stays stable.
// Unlike mcplib, an empty domain or one longer than 150 bytes is a
// registration error rather than a silent placeholder or truncation.
//
// The input schema is an open object with the optional members session_id
// and max_lines, as today. The result is text only: no structuredContent and
// no output schema.
func RegisterTool(server *mcp.Server, buffer *Buffer, domain string, options *ToolOptions) error {
	if server == nil || buffer == nil {
		return errors.New("diagnostics: server and buffer are required")
	}
	domain = strings.TrimSpace(domain)
	if domain == "" || len(domain) > maxDomainBytes || !utf8.ValidString(domain) {
		return fmt.Errorf("diagnostics: domain must be valid UTF-8 of 1 to %d bytes", maxDomainBytes)
	}
	bounds, err := options.resolved()
	if err != nil {
		return err
	}
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"session_id": map[string]any{
				"type":        "string",
				"description": "Optional CSSA session correlation ID. If provided, filters logs to only include lines containing this ID, isolating concurrent orchestrator telemetry.",
			},
			"max_lines": map[string]any{
				"type":        "integer",
				"description": fmt.Sprintf("Optional number of recent log lines to retrieve (0-%d). Defaults to %d.", bounds.MaxLines, bounds.DefaultLines),
				"default":     0,
			},
		},
	}
	return mcp.AddTool(server, &mcp.ToolRegistration{Name: ToolName, Description: description(domain), InputSchema: schema},
		func(_ context.Context, _ *mcp.ToolRequest, input ToolInput) (*p.CallToolResult, any, error) {
			result, err := textResult(logs(buffer, input, bounds))
			return result, nil, err
		})
}

func description(domain string) string {
	var builder strings.Builder
	builder.WriteString("[DIRECTIVE: ")
	builder.WriteString(strings.ToUpper(strings.ReplaceAll(domain, " ", "_")))
	builder.WriteString(" TELEMETRY] Retrieves diagnostic logs natively from the ")
	builder.WriteString(domain)
	builder.WriteString(" ecosystem memory buffer. [PROSE: Use this tool to retrieve internal system logs specifically for the ")
	builder.WriteString(domain)
	builder.WriteString(" server when diagnosing failures or verifying execution telemetry.] Keywords: diagnostic, logs, telemetry, ")
	builder.WriteString(strings.ReplaceAll(strings.ToLower(domain), " ", "-"))
	builder.WriteString(", system-buffer, debug-server")
	return builder.String()
}

// logs selects the newest matching lines within the line and byte bounds.
func logs(buffer *Buffer, input ToolInput, bounds ToolOptions) string {
	lines, _ := buffer.snapshot()
	if strings.TrimSpace(strings.Join(lines, "")) == "" {
		return NoLogs
	}
	if input.SessionID != "" {
		matched := lines[:0:0]
		for _, line := range lines {
			if strings.Contains(line, input.SessionID) {
				matched = append(matched, line)
			}
		}
		if len(matched) == 0 {
			return NoLogsForSession
		}
		lines = matched
	}
	count := input.MaxLines
	if count <= 0 {
		count = bounds.DefaultLines
	}
	count = min(count, bounds.MaxLines, len(lines))
	lines = lines[len(lines)-count:]
	// Drop the oldest whole lines until the text fits.
	size := len(lines) - 1
	for _, line := range lines {
		size += len(line)
	}
	for len(lines) > 1 && size > bounds.MaxOutputBytes {
		size -= len(lines[0]) + 1
		lines = lines[1:]
	}
	text := strings.Join(lines, "\n")
	if len(text) > bounds.MaxOutputBytes {
		// One line alone is too long: keep its newest bytes.
		start := len(text) - bounds.MaxOutputBytes
		for start < len(text) && !utf8.RuneStart(text[start]) {
			start++
		}
		text = text[start:]
	}
	if strings.TrimSpace(text) == "" {
		return NoLogs
	}
	return text
}

func textResult(text string) (*p.CallToolResult, error) {
	block, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: text})
	if err != nil {
		return nil, err
	}
	return &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{block}}, nil
}
