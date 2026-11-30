package recall

import (
	"context"
	"time"
)

// NextBackoff exposes the reconnect delay sequence to the external tests.
var NextBackoff = nextBackoff

// SetSleep replaces how Run waits out a reconnect delay, so a test observes
// the delays without sleeping. Call it before Run.
func SetSleep(c *Client, wait func(context.Context, time.Duration) error) { c.sleep = wait }
