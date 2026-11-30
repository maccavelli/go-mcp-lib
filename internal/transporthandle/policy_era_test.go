package transporthandle

import (
	"strings"
	"testing"
)

const (
	legacyInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`
	legacyInitResult = `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-11-25","capabilities":{},"serverInfo":{"name":"server","version":"1"}}}`
	legacyInitDone   = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	legacyRequest    = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	legacyResult     = `{"jsonrpc":"2.0","id":2,"result":{"tools":[]}}`
	modernRequest    = `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	modernResult     = `{"jsonrpc":"2.0","id":3,"result":{"resultType":"complete","tools":[]}}`
)

type policyStep struct {
	name     string
	body     string
	outbound bool
	accept   bool
}

func runPolicy(t *testing.T, era *Era, steps []policyStep) {
	t.Helper()
	for _, step := range steps {
		_, err := defaults(t).check([]byte(step.body), era, step.outbound)
		if (err == nil) != step.accept {
			t.Errorf("FAIL %s: accepted=%t, want %t (%v)", step.name, err == nil, step.accept, err)
		}
	}
}

// EI13: legacy shapes are accepted only on a connection that negotiated a
// legacy revision; a missing resultType there reads as complete.
func TestPolicyLegacyShapesOnLegacyConn(t *testing.T) {
	t.Run("server", func(t *testing.T) {
		runPolicy(t, NewEra(nil), []policyStep{
			{"inbound initialize", legacyInitialize, false, true},
			{"outbound initialize result", legacyInitResult, true, true},
			{"inbound initialized", legacyInitDone, false, true},
			{"inbound request without _meta", legacyRequest, false, true},
			{"outbound result without resultType", legacyResult, true, true},
		})
	})
	t.Run("client", func(t *testing.T) {
		runPolicy(t, NewEra(nil), []policyStep{
			{"outbound initialize", legacyInitialize, true, true},
			{"inbound initialize result", legacyInitResult, false, true},
			{"outbound initialized", legacyInitDone, true, true},
			{"outbound request without _meta", legacyRequest, true, true},
			{"inbound result without resultType", legacyResult, false, true},
		})
	})
	t.Run("strict raw JSON stays", func(t *testing.T) {
		era := NewEra(nil)
		runPolicy(t, era, []policyStep{
			{"inbound initialize", legacyInitialize, false, true},
			{"outbound initialize result", legacyInitResult, true, true},
			{"duplicate member", strings.Replace(legacyRequest, `"id":2`, `"id":2,"id":3`, 1), false, false},
		})
	})
}

func TestPolicyLegacyShapesRejectedOnModernConn(t *testing.T) {
	steps := []policyStep{
		{"inbound modern request", modernRequest, false, true},
		{"outbound modern result", modernResult, true, true},
		{"inbound initialize", legacyInitialize, false, false},
		{"inbound request without _meta", legacyRequest, false, false},
		{"outbound result without resultType", legacyResult, true, false},
		{"inbound initialized", legacyInitDone, false, false},
	}
	runPolicy(t, NewEra(nil), steps)
	// Before negotiation, legacy shapes other than initialize are not legacy.
	runPolicy(t, NewEra(nil), []policyStep{
		{"request without _meta before negotiation", legacyRequest, false, false},
		{"result without resultType before negotiation", legacyResult, false, false},
		{"initialized before initialize", legacyInitDone, true, false},
	})
	// A failed initialize leaves the connection unnegotiated.
	runPolicy(t, NewEra(nil), []policyStep{
		{"outbound initialize", legacyInitialize, true, true},
		{"inbound initialize error", `{"jsonrpc":"2.0","id":1,"error":{"code":-32022,"message":"unsupported","data":{"supported":["2026-07-28"],"requested":"2025-11-25"}}}`, false, true},
		{"outbound request without _meta", legacyRequest, true, false},
	})
}

// EI07 at the wire: a modern-only era never completes a legacy handshake.
func TestEraModernOnlyNarrowingPolicy(t *testing.T) {
	modernOnly := []string{"2026-07-28"}
	runPolicy(t, NewEra(modernOnly), []policyStep{
		{"outbound initialize from a modern-only client", legacyInitialize, true, false},
	})
	runPolicy(t, NewEra(modernOnly), []policyStep{
		{"inbound initialize reaches the server's version error", legacyInitialize, false, true},
		{"outbound legacy initialize result", legacyInitResult, true, false},
		{"inbound request without _meta", legacyRequest, false, false},
	})
	// The strict policy (no negotiated era) keeps 0002 G12 behaviour.
	if _, err := defaults(t).message([]byte(validRequest)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"initialize":       strings.Replace(validRequest, "server/discover", "initialize", 1),
		"wrong-revision":   strings.Replace(validRequest, "2026-07-28", "2025-11-25", 1),
		"missing-revision": strings.Replace(validRequest, `"io.modelcontextprotocol/protocolVersion":"2026-07-28",`, "", 1),
		"downgrade":        strings.Replace(validResponse, "2026-07-28", "2025-11-25", 1),
		"legacy-result":    strings.Replace(validResponse, `"resultType":"complete",`, "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := defaults(t).message([]byte(body)); err == nil {
				t.Error("FAIL legacy or downgrade accepted by the strict modern policy")
			}
			// A modern-only client never sends initialize; a modern-only server
			// answers an inbound one with its supported versions instead.
			if _, err := defaults(t).check([]byte(body), NewEra(modernOnly), name == "initialize"); err == nil {
				t.Error("FAIL legacy or downgrade accepted by a modern-only era")
			}
		})
	}
}

func TestPolicyMultiVersionDiscover(t *testing.T) {
	discover := func(versions string) string {
		return `{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","supportedVersions":` + versions + `,"capabilities":{}}}`
	}
	for _, era := range []*Era{nil, NewEra(nil)} {
		runPolicy(t, era, []policyStep{
			{"several versions including the pinned revision", discover(`["2026-07-28","2025-11-25","2025-06-18"]`), false, true},
			{"only the pinned revision", discover(`["2026-07-28"]`), false, true},
			{"downgrade to legacy only", discover(`["2025-11-25","2025-06-18"]`), false, false},
			{"empty list", discover(`[]`), false, false},
			{"not a list", discover(`"2026-07-28"`), false, false},
		})
	}
}
