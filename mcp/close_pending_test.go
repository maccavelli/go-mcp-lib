package mcp

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// injectedBound replaces the drain bound in the bubble tests. It differs from
// the production 5 s, so their elapsed time proves the seam decides the bound.
const injectedBound = 2 * time.Minute

// endedByClose expects a call that Close ended at its drain bound to return
// the session's closed error: ErrCancelled "connection terminated" with the
// abort cause in its chain (0029 R66).
func endedByClose(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrCancelled) || !abortedChain(err) {
		t.Errorf("FAIL %s: %v; want the session's closed error, ErrCancelled with the client close incomplete cause", what, errorChain(err))
	}
}

// 0029 R66: an HTTP Close that reaches its drain bound ends a call whose POST
// still awaits its response headers, on either era, without the call's own
// context ending; an idle Close is unchanged. The legs run in a bubble over an
// in-memory network, so the bound passes in the bubble's time.
func TestClientCloseEndsPendingPOST(t *testing.T) {
	for _, test := range []struct {
		name     string
		versions []string
	}{
		{"legacy", []string{"2025-11-25"}},
		{"modern", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := startHeld(t, 1, test.versions, heldOptions{bubble: true})
				if f.session.legacy() != (test.versions != nil) {
					t.Fatalf("FAIL fixture: legacy session %v, want %v", f.session.legacy(), test.versions != nil)
				}
				f.session.drainBound = injectedBound
				start := time.Now()
				if err, ok := within(t, "Close with a POST awaiting its headers", f.session.Close); ok {
					expectBoundAbort(t, test.name+" close", err)
				}
				if elapsed := time.Since(start); elapsed != injectedBound {
					t.Errorf("FAIL Close took %s; want the injected bound, %s", elapsed, injectedBound)
				}
				endedByClose(t, test.name+" pending call", f.outcome(t, 0).err)
				if err := f.session.Err(); !abortedChain(err) {
					t.Errorf("FAIL session error after Close: %v; want the abort cause", errorChain(err))
				}
			})
		})
	}
	t.Run("idle", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			f := startHeld(t, 0, []string{"2025-11-25"}, heldOptions{bubble: true})
			if err, ok := within(t, "an idle Close", f.session.Close); ok && err != nil {
				t.Errorf("FAIL idle close: %v; want nil", errorChain(err))
			}
		})
	})
}

// 0029 R2: the production drain bound is 5 s. The literal pins the decided
// value, and an uninjected Close passes exactly that much of the bubble's time.
func TestClientCloseDrainBoundIsFiveSeconds(t *testing.T) {
	if shutdownLimit != 5*time.Second {
		t.Errorf("FAIL shutdownLimit %s; want the decided 5s", shutdownLimit)
	}
	synctest.Test(t, func(t *testing.T) {
		f := startHeld(t, 1, []string{"2025-11-25"}, heldOptions{bubble: true})
		start := time.Now()
		if err, ok := within(t, "Close with a POST awaiting its headers", f.session.Close); ok {
			expectBoundAbort(t, "close", err)
		}
		if elapsed := time.Since(start); elapsed != 5*time.Second {
			t.Errorf("FAIL Close took %s; want the decided 5s", elapsed)
		}
		endedByClose(t, "pending call", f.outcome(t, 0).err)
	})
}
