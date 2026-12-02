package contracttest

import (
	"net/http/httptest"
	"testing"
)

// GitHub run 5: httputil.ReverseProxy with FlushInterval -1 also flushes from
// a timer goroutine. A fixture that aborts from Flush then panics off the
// handler goroutine, which no server recovers, and the test binary dies. The
// abort must only ever happen on the handler goroutine.
func TestAbortAfterFlushNeverPanicsOffHandler(t *testing.T) {
	writer := &abortAfterFlush{ResponseWriter: httptest.NewRecorder()}
	if _, err := writer.Write([]byte("event: message\n\n")); err != nil {
		t.Fatal(err)
	}
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		writer.Flush()
	}()
	if recovered := <-done; recovered != nil {
		t.Errorf("FAIL fixture aborted off the handler goroutine: %v", recovered)
	}
}
