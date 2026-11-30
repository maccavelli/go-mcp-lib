package diagnostics

import (
	"regexp"
	"strings"
)

// The patterns are mcplib/logging's, so get_internal_logs keeps redacting what
// the fleet's servers redact today. The tool returns logs to a client and on to
// a model, so secrets must never survive into the buffer.
var (
	// redactAuth matches "[Authorization:] (Bearer|Basic|Token) <credential>";
	// group 1 keeps the optional label.
	redactAuth = regexp.MustCompile(`(?i)((?:authorization\s*[:=]\s*)?)(?:bearer|basic|token)\s+[A-Za-z0-9._~+/=-]{8,}`)

	// redactAssignment matches key=value and "key": "value" secret
	// assignments; group 1 keeps the key and separator.
	redactAssignment = regexp.MustCompile(`(?i)(\b(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?key|client[_-]?secret|token|authorization)\b["']?\s*[:=]\s*["']?)[^"'\s,}]{4,}`)

	// redactDSN matches credentials in a URI (scheme://user:pass@host); the
	// scheme is kept.
	redactDSN = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^:@/\s]*:[^@/\s]+@`)

	// redactToken matches self-identifying secrets, removed whole.
	redactToken = regexp.MustCompile(strings.Join([]string{
		`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`,
		`\b(?:AKIA|ASIA|AGPA|AIDA|AROA|ANPA|ANVA)[0-9A-Z]{16}\b`,
		`\bgh[posru]_[A-Za-z0-9]{20,}\b`,
		`\bgithub_pat_[A-Za-z0-9_]{20,}\b`,
		`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`,
		`\b(?:sk|rk|pk)_(?:live|test)_[A-Za-z0-9]{16,}\b`,
		`\bAIza[0-9A-Za-z_-]{35}\b`,
		`-----BEGIN (?:RSA |EC |OPENSSH |DSA |PGP |ENCRYPTED )?PRIVATE KEY-----`,
		`\b(?i:token_|sk_|key_|secret_)[A-Za-z0-9._/+=-]{6,}`,
	}, "|"))
)

// Redact is the default redactor: it replaces common credential formats in
// one log line with [REDACTED] and returns clean lines unchanged.
func Redact(line []byte) []byte {
	if redactAuth.Match(line) {
		line = redactAuth.ReplaceAll(line, []byte("${1}[REDACTED]"))
	}
	if redactAssignment.Match(line) {
		line = redactAssignment.ReplaceAll(line, []byte("${1}[REDACTED]"))
	}
	if redactDSN.Match(line) {
		line = redactDSN.ReplaceAll(line, []byte("${1}[REDACTED]@"))
	}
	if redactToken.Match(line) {
		line = redactToken.ReplaceAll(line, []byte("[REDACTED]"))
	}
	return line
}
