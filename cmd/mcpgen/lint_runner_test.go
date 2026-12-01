package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runnerLockHold outlasts golangci-lint's own five-second attempt on its
// runner lock, plus its startup before it reaches the lock. It is the
// observation window that tells waiting from giving up, not a speed budget.
const runnerLockHold = 10 * time.Second

// TestRepairA11LintRunnersSerialize pins the repository lint configuration's
// runner policy. A module's test packages run in parallel, and both A11's
// embedded product pre-add and the emitter guard test run golangci-lint, as
// does any gate lint on the same host. golangci-lint guards its cache with a
// host-wide lock file and, by default, gives up after five seconds with
// "parallel golangci-lint is running". The repository configuration sets
// run.allow-serial-runners, so a second instance waits for the lock instead;
// the gate's own command bound still ends a run that never gets it.
func TestRepairA11LintRunnersSerialize(t *testing.T) {
	linter := os.Getenv("GO_MCP_LINTER")
	if linter == "" {
		resolved, err := exec.LookPath("golangci-lint")
		if err != nil {
			t.Fatalf("FAIL pinned linter unavailable: %v", err)
		}
		linter = resolved
	}
	configuration, err := filepath.Abs("../../.golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	module := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":     "module example.com/lintfixture\n\ngo 1.27.0\n",
		"fixture.go": "// Package lintfixture is a clean lint target.\npackage lintfixture\n",
	} {
		if err := os.WriteFile(filepath.Join(module, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// golangci-lint places its runner lock in os.TempDir(). A private temporary
	// directory for the child keeps the held lock from stalling unrelated
	// golangci-lint runs on the same host, including other repositories' pre-add.
	private := t.TempDir()
	release := lockRunnerFile(t, filepath.Join(private, "golangci-lint.lock"))
	released := false
	defer func() {
		if !released {
			release()
		}
	}()
	cmd := exec.Command(linter, "run", "--config", configuration)
	cmd.Dir = module
	cmd.Env = append(os.Environ(), "TMPDIR="+private, "TMP="+private, "TEMP="+private)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("FAIL start golangci-lint: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		t.Fatalf("FAIL golangci-lint did not wait for the held runner lock: %v\n%s", err, output.String())
	case <-time.After(runnerLockHold):
	}
	release()
	released = true
	guard := 10 * time.Minute
	if deadline, ok := t.Deadline(); ok {
		guard = time.Until(deadline) - 10*time.Second
	}
	select {
	case err := <-exited:
		if err != nil || strings.Contains(output.String(), "parallel golangci-lint is running") {
			t.Fatalf("FAIL serialized golangci-lint run: %v\n%s", err, output.String())
		}
	case <-time.After(guard):
		_ = cmd.Process.Kill()
		t.Fatalf("FAIL golangci-lint never finished after the runner lock was released\n%s", output.String())
	}
}
