package diagnostics

// BaseInput is the fleet's optional correlation member, embedded in a tool's
// input struct as mcplib's UniversalBaseInput was. The orchestrator sends
// session_id with each call, and get_internal_logs filters on the same value.
// The pointer keeps the member optional in the inferred input schema.
type BaseInput struct {
	SessionID *string `json:"session_id,omitempty" jsonschema:"Optional CSSA correlation ID"`
}

// Session returns the correlation ID, or "" when the caller sent none.
func (b BaseInput) Session() string {
	if b.SessionID == nil {
		return ""
	}
	return *b.SessionID
}
