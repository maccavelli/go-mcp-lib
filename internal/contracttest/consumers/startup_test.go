package consumers

import (
	"testing"
	"time"
)

// slowStartup is the "slow" child's work before it reads stdin: one second
// past the library's five-second stdio discover default (EI08).
const slowStartup = 6 * time.Second

// A stdio child that starts slower than the library's discover default, as
// magictools does under -race on a slow runner (it spawns and connects two
// downstreams first), still connects in its own era: the harness gives every
// stdio child a startup budget derived from the test's deadline (EI15).
// GitHub run 4 failed TestConsumerMagicTools/stdio on windows/amd64 -race with
// "transport error: connect" after 7.58 s.
func TestConsumerStdioSlowStartup(t *testing.T) {
	ctx := deadline(t)
	session := open(t, "stdio", "slow", nil)
	if _, err := session.Discover(ctx); err != nil {
		t.Errorf("FAIL a slow-starting modern child connected as legacy: %v", err)
	}
	listed := tools(t, ctx, session)
	if len(listed) == 0 {
		t.Error("FAIL slow-starting child lists no tools")
	}
}
