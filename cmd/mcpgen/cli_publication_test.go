package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/ownership"
	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/profile"
	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/publish"
	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/qualify"
)

func cliCapability(repo, nonce string) error {
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return err
	}
	contained := false
	for _, temporary := range []string{os.TempDir(), os.Getenv("GOTMPDIR")} {
		if temporary == "" {
			continue
		}
		base, err := filepath.EvalSymlinks(temporary)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(base, root)
		if err == nil && relative != "." && filepath.IsLocal(relative) {
			contained = true
		}
	}
	if !contained {
		return fmt.Errorf("CLI fixture outside temporary roots")
	}
	body, err := os.ReadFile(filepath.Join(root, ".cli-fixture-capability"))
	decoded, decodeErr := hex.DecodeString(nonce)
	if err != nil || decodeErr != nil || len(decoded) != 16 || string(body) != nonce {
		return fmt.Errorf("CLI fixture capability missing or different")
	}
	_, err = profile.Load(root, profile.Revision)
	return err
}

func cliPublicationChild() int {
	repo, nonce, mode := os.Getenv("GO_MCP_CLI_REPO"), os.Getenv("GO_MCP_CLI_NONCE"), os.Getenv("GO_MCP_CLI_OPERATION")
	if err := cliCapability(repo, nonce); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 99
	}
	args := []string{"generate", "--repo", repo, "--format", "json"}
	switch mode {
	case "bootstrap", "staged", "after-replace", "cleanup":
		args = append(args, "--bootstrap-legacy")
	case "generate":
	case "check", "inspect":
		args = []string{mode, "--repo", repo, "--format", "json"}
	case "complete", "restore", "journal":
		action := mode
		if mode == "journal" {
			action = "inspect"
		}
		args = []string{"recover", "--repo", repo, "--action", action, "--format", "json"}
	default:
		return 99
	}
	out := newPrinter("json")
	out.publicationHook = func(point, name string) error {
		if point == mode && (mode != "after-replace" || name == "aliases.go") {
			if mode == "cleanup" {
				body, err := os.ReadFile(filepath.Join(repo, "protocol", ownership.ManifestName))
				if err != nil {
					return err
				}
				if ownership.Digest(body) == ownership.LegacyManifestSHA256 {
					return nil
				}
			}
			if _, err := fmt.Fprintln(os.Stdout, "CLI_CHECKPOINT "+point); err != nil {
				return err
			}
			select {}
		}
		return nil
	}
	budget, err := time.ParseDuration(os.Getenv("GO_MCP_CLI_BUDGET"))
	if err != nil || budget <= 0 {
		fmt.Fprintln(os.Stderr, "CLI fixture budget missing or invalid:", err)
		return 99
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	code := runCLIPrinter(ctx, args, out)
	// An expired budget exits like a refusal; the marker lets the parent tell
	// the two apart.
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		fmt.Fprintf(os.Stderr, "%s budget=%s\n", budgetExhaustedMarker, budget)
	}
	return code
}

// budgetExhaustedMarker is written to a CLI child's stderr when its operation
// budget expired before the CLI returned.
const budgetExhaustedMarker = "CLI_BUDGET_EXHAUSTED"

func TestCLIPublicationChild(t *testing.T) {
	if os.Getenv("GO_MCP_CLI_OPERATION") != "" {
		os.Exit(cliPublicationChild())
	}
}

func cliScratch(t *testing.T) (string, string) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := profile.Load(repo, profile.Revision)
	if err != nil {
		t.Fatal(err)
	}
	sdk, err := pinnedSDKDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	fresh, err := renderProtocolInputs(repo, sdk, scratch, inputs)
	if err != nil {
		t.Fatal(err)
	}
	fresh[ownership.ManifestName], err = os.ReadFile(filepath.Join(scratch, ownership.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := qualify.Assemble(repo, fresh)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := candidate.Close(); err != nil {
			t.Error(err)
		}
	})
	root := candidate.Directory()
	// Remove only generated files created in this owned scratch snapshot.
	for name := range fresh {
		if err := os.Remove(filepath.Join(root, "protocol", name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"aliases.go", "constants.go", "owned.go", ownership.ManifestName} {
		fixture := name
		if strings.HasSuffix(name, ".go") {
			fixture += ".txt"
		}
		body, err := os.ReadFile(filepath.Join("internal/qualify/testdata/legacy", fixture))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "protocol", name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitdir, err := gitRead(context.Background(), repo, "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	// Give the fixture its own HEAD and index. Only immutable Git objects are
	// borrowed read-only; tests never mutate the source repository's index.
	if _, err := gitRead(context.Background(), root, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git/HEAD"), []byte(ownership.LegacyCommit+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git/objects/info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git/objects/info/alternates"), []byte(filepath.ToSlash(filepath.Join(strings.TrimSpace(string(gitdir)), "objects"))+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitRead(context.Background(), root, "read-tree", ownership.LegacyCommit); err != nil {
		t.Fatal(err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	nonce := hex.EncodeToString(random[:])
	if err := os.WriteFile(filepath.Join(root, ".cli-fixture-capability"), []byte(nonce), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "protocol/sentinel.txt"), []byte("unrelated"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, nonce
}

// childBounds nests a CLI child's hang guards inside the time left before the
// parent test's deadline: the operation budget, then the child's test
// timeout, then the parent's kill, one step apart, with the kill one step
// before the deadline. The step is 10 s, or a quarter of the time left when
// that is shorter, so a short deadline scales the bounds rather than letting
// them pass it. Under 4 s left, no step of at least 1 s fits.
func childBounds(remaining time.Duration) (kill, timeout, budget time.Duration, err error) {
	step := min(10*time.Second, remaining/4)
	if step < time.Second {
		return 0, 0, 0, fmt.Errorf("only %s left before the test deadline; a CLI child needs at least 4s", remaining)
	}
	kill = remaining - step
	return kill, kill - step, kill - 2*step, nil
}

// cliChild starts one CLI child with bounds from childBounds. A fixed clock
// would turn a slow qualification on a loaded host into "complete candidate
// qualification required".
func cliChild(t *testing.T, repo, nonce, mode string) (*exec.Cmd, context.CancelFunc, *bytes.Buffer) {
	t.Helper()
	remaining := 10*time.Minute + 10*time.Second
	if deadline, ok := t.Deadline(); ok {
		remaining = time.Until(deadline)
	}
	kill, timeout, budget, err := childBounds(remaining)
	if err != nil {
		t.Fatalf("FAIL CLI child bounds: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), kill)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCLIPublicationChild$", "-test.timeout="+timeout.String())
	cmd.Env = append(os.Environ(), "GO_MCP_CLI_REPO="+repo, "GO_MCP_CLI_NONCE="+nonce, "GO_MCP_CLI_OPERATION="+mode,
		"GO_MCP_CLI_BUDGET="+budget.String())
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	return cmd, cancel, stderr
}

// budgetExhausted reports a CLI child whose stderr carries the exhaustion
// marker: the child ran out of its operation budget, whatever its exit code.
// It returns "" when the child's budget did not expire. detail, called only
// then, explains what the child was doing (its failing qualification targets).
func budgetExhausted(mode string, stderr []byte, elapsed time.Duration, detail func() string) string {
	_, rest, found := strings.Cut(string(stderr), budgetExhaustedMarker+" budget=")
	if !found {
		return ""
	}
	budget, _, _ := strings.Cut(rest, "\n")
	return fmt.Sprintf("FAIL CLI child budget exhausted: %s budget %s elapsed %s\n%s",
		mode, budget, elapsed.Round(time.Millisecond), detail())
}

// cliBudget is the operation budget a CLI child was given.
func cliBudget(cmd *exec.Cmd) string {
	budget := ""
	for _, entry := range cmd.Env {
		if value, ok := strings.CutPrefix(entry, "GO_MCP_CLI_BUDGET="); ok {
			budget = value
		}
	}
	return budget
}

// fixtureOutcome is what one CLI child did: its decoded envelope, exit code
// and run time, the text of a failure that must stop the test, and the text of
// a failure that does not.
type fixtureOutcome struct {
	envelope result
	code     int
	elapsed  time.Duration
	failure  string
	stray    string
}

// fixtureCLIOutcome runs cmd and judges it against the exit code want. An
// expired budget is a failure before the exit code is compared, so a child
// expected to fail cannot pass on exhaustion.
func fixtureCLIOutcome(cmd *exec.Cmd, stderr *bytes.Buffer, mode string, want int) fixtureOutcome {
	started := time.Now()
	stdout, err := cmd.Output()
	run := fixtureOutcome{elapsed: time.Since(started)}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			run.failure = err.Error()
			return run
		}
		run.code = exit.ExitCode()
	}
	detail := func() string { return checkpointFailure(string(stdout), strings.NewReader("")) }
	if message := budgetExhausted(mode, stderr.Bytes(), run.elapsed, detail); message != "" {
		run.failure = message
		return run
	}
	if run.code != want {
		run.failure = fmt.Sprintf("FAIL actual CLI %s: got=%d want=%d stdout=%s stderr=%s", mode, run.code, want, stdout, stderr.Bytes())
		return run
	}
	decoder := json.NewDecoder(bytes.NewReader(stdout))
	if err := decoder.Decode(&run.envelope); err != nil || run.envelope.Version != 1 {
		run.failure = fmt.Sprintf("FAIL actual CLI result %s: %v %s", mode, err, stdout)
		return run
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		run.stray = fmt.Sprintf("FAIL actual CLI multiple documents: %v", err)
	}
	return run
}

func runFixtureCLI(t *testing.T, repo, nonce, mode string, want int) result {
	t.Helper()
	cmd, cancel, stderr := cliChild(t, repo, nonce, mode)
	defer cancel()
	budget := cliBudget(cmd)
	run := fixtureCLIOutcome(cmd, stderr, mode, want)
	t.Logf("CLI child %s: exit=%d elapsed=%s budget=%s", mode, run.code, run.elapsed.Round(time.Millisecond), budget)
	if run.failure != "" {
		t.Fatal(run.failure)
	}
	if run.stray != "" {
		t.Error(run.stray)
	}
	return run.envelope
}

// checkpointOutcome waits for a started CLI child's checkpoint line. It
// returns "" when the child reached point, still running. Otherwise it reaps
// the child and returns why it did not: its budget ran out, or the failing
// qualification targets of its envelope.
func checkpointOutcome(cmd *exec.Cmd, reader *bufio.Reader, stderr *bytes.Buffer, point string, started time.Time) string {
	line, readErr := reader.ReadString('\n')
	if readErr == nil && strings.TrimSpace(line) == "CLI_CHECKPOINT "+point {
		return ""
	}
	message := failedCheckpoint(cmd, line, reader, 10*time.Second)
	if exhausted := budgetExhausted(point, stderr.Bytes(), time.Since(started), func() string { return message }); exhausted != "" {
		return exhausted
	}
	return fmt.Sprintf("FAIL killed CLI checkpoint: %v %s\nstderr: %s", readErr, message, stderr.Bytes())
}

// checkpointFailure explains a CLI child that wrote something other than its
// checkpoint: the failing qualification targets of its JSON envelope with
// their detail, or the raw output when it is not an envelope.
func checkpointFailure(first string, rest io.Reader) string {
	tail, _ := io.ReadAll(io.LimitReader(rest, 4<<20))
	output := append([]byte(first), tail...)
	var envelope struct {
		Status string `json:"status"`
		Data   struct {
			Error         string            `json:"error"`
			Qualification []*qualify.Report `json:"qualification"`
		} `json:"data"`
	}
	if json.Unmarshal(output, &envelope) != nil || len(envelope.Data.Qualification) == 0 {
		return "output: " + string(output)
	}
	lines := []string{fmt.Sprintf("status=%s error=%q", envelope.Status, envelope.Data.Error)}
	for _, report := range envelope.Data.Qualification {
		for _, target := range report.Targets {
			if !target.Package || !target.Tests {
				lines = append(lines, fmt.Sprintf("qualification %s %s package=%v tests=%v: %s",
					report.Candidate, target.Target, target.Package, target.Tests, target.Detail))
			}
		}
	}
	return strings.Join(lines, "\n")
}

// failedCheckpoint explains a CLI child that wrote line instead of its
// checkpoint, and reaps it. The child's envelope says why it never reached
// the checkpoint, so it is read to EOF before the kill: killing first would
// truncate an envelope larger than the pipe buffer. The read is bounded in
// time (a child or descendant that keeps stdout open) and in size
// (checkpointFailure reads at most 4 MiB).
func failedCheckpoint(cmd *exec.Cmd, line string, reader io.Reader, limit time.Duration) string {
	detail := make(chan string, 1)
	go func() { detail <- checkpointFailure(line, reader) }()
	var message string
	select {
	case message = <-detail:
	case <-time.After(limit):
		message = "output unavailable: " + line
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return message
}

func protocolSnapshot(t *testing.T, repo string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, "protocol"))
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]string{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(repo, "protocol", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		result[entry.Name()] = string(body)
	}
	return result
}

func TestRepairA13Recovery(t *testing.T) {
	repo, nonce := cliScratch(t)
	before := protocolSnapshot(t, repo)
	if err := verifyLegacyGit(context.Background(), repo); err != nil {
		t.Fatalf("FAIL verified Git fixture: %v", err)
	}
	if err := verifyLegacyGitReader(context.Background(), repo, func(context.Context, string, ...string) ([]byte, error) { return []byte("forged Git object"), nil }); err == nil {
		t.Error("FAIL bootstrap accepted wrong frozen Git bytes")
	}
	bad := filepath.Join(repo, ".fixture-bad-blob")
	if err := os.WriteFile(bad, []byte("staged different bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	object, err := gitRead(context.Background(), repo, "hash-object", "-w", bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gitRead(context.Background(), repo, "update-index", "--cacheinfo", "100644", strings.TrimSpace(string(object)), "protocol/owned.go"); err != nil {
		t.Fatal(err)
	}
	if err := verifyLegacyGit(context.Background(), repo); err == nil {
		t.Error("FAIL bootstrap accepted staged owned change")
	}
	if _, err := gitRead(context.Background(), repo, "read-tree", ownership.LegacyCommit); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	t.Run("failed-compilation-diagnostics", func(t *testing.T) {
		broken := filepath.Join(repo, "mcp", "compile_failure_fixture.go")
		if err := os.WriteFile(broken, []byte("package mcp\nvar _ = missingFixtureSymbol\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(broken); err != nil {
				t.Error(err)
			}
		})
		result := runFixtureCLI(t, repo, nonce, "generate", 1)
		data, ok := result.Data.(map[string]any)
		if !ok {
			t.Fatalf("FAIL missing failed compilation envelope: %+v", result)
		}
		encoded, err := json.Marshal(data["qualification"])
		if err != nil {
			t.Fatal(err)
		}
		var reports []*qualify.Report
		if err := json.Unmarshal(encoded, &reports); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, report := range reports {
			for _, target := range report.Targets {
				if report.Candidate == "." && !target.Package && strings.Contains(target.Detail, "missingFixtureSymbol") {
					found = true
				}
			}
		}
		if !found || result.Status != "failed" || !reflect.DeepEqual(before, protocolSnapshot(t, repo)) {
			t.Errorf("FAIL actual CLI lost failed compilation detail or changed output: %+v", result)
		}
	})
	runFixtureCLI(t, repo, nonce, "generate", 1)
	if !reflect.DeepEqual(before, protocolSnapshot(t, repo)) {
		t.Fatal("FAIL implicit bootstrap changed output")
	}
	runFixtureCLI(t, repo, nonce, "bootstrap", 0)
	after := protocolSnapshot(t, repo)
	if reflect.DeepEqual(before, after) || after["sentinel.txt"] != "unrelated" || after["api.json"] == "" {
		t.Fatal("FAIL actual CLI bootstrap did not install full contract")
	}
	info, err := os.Stat(filepath.Join(repo, "protocol/owned.go"))
	if err != nil {
		t.Fatal(err)
	}
	if result := runFixtureCLI(t, repo, nonce, "generate", 0); result.Status != "unchanged" {
		t.Error("FAIL repeated CLI generation changed inventory")
	}
	repeated, err := os.Stat(filepath.Join(repo, "protocol/owned.go"))
	if err != nil || !info.ModTime().Equal(repeated.ModTime()) {
		t.Error("FAIL repeated CLI generation changed mtime")
	}
	runFixtureCLI(t, repo, nonce, "check", 0)
	inspection := runFixtureCLI(t, repo, nonce, "inspect", 0)
	body, err := json.Marshal(inspection.Data)
	if err != nil || !bytes.Contains(body, []byte(`"coverage.json"`)) || !bytes.Contains(body, []byte(`"api.json"`)) {
		t.Error("FAIL actual CLI inspect lacks complete contract")
	}
	runFixtureCLI(t, repo, nonce, "restore", 0)
	if !reflect.DeepEqual(before, protocolSnapshot(t, repo)) {
		t.Fatal("FAIL actual CLI restore lost original bytes")
	}
	for _, test := range []struct{ point, action string }{{"staged", "restore"}, {"after-replace", "complete"}, {"cleanup", "restore"}} {
		t.Run(test.point+"-"+test.action, func(t *testing.T) {
			cmd, cancel, stderr := cliChild(t, repo, nonce, test.point)
			defer cancel()
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if message := checkpointOutcome(cmd, bufio.NewReader(stdout), stderr, test.point, started); message != "" {
				t.Fatal(message)
			}
			if err := cmd.Process.Kill(); err != nil {
				_ = cmd.Wait()
				t.Fatal(err)
			}
			_ = cmd.Wait()
			checkExit := 1
			if test.point == "cleanup" {
				checkExit = 0
			}
			runFixtureCLI(t, repo, nonce, "check", checkExit)
			runFixtureCLI(t, repo, nonce, test.action, 1)
			lockPath := filepath.Join(repo, "protocol", publish.LockName)
			lock, err := os.ReadFile(lockPath)
			if err != nil {
				t.Fatal(err)
			}
			var owner struct {
				PID int `json:"pid"`
			}
			if json.Unmarshal(lock, &owner) != nil || owner.PID != cmd.Process.Pid {
				t.Fatal("FAIL killed CLI lock owner mismatch")
			}
			// The parent reaped this exact owner: explicit fixture operator
			// resolution, never an age-based production lock steal.
			if err := os.Remove(lockPath); err != nil {
				t.Fatal(err)
			}
			runFixtureCLI(t, repo, nonce, test.action, 0)
			want := before
			if test.action == "complete" {
				want = after
			}
			if !maps.Equal(want, protocolSnapshot(t, repo)) {
				t.Error("FAIL killed CLI recovery changed expected inventory")
			}
			runFixtureCLI(t, repo, nonce, "restore", 0)
			if !maps.Equal(before, protocolSnapshot(t, repo)) {
				t.Fatal("FAIL killed CLI reset lost originals")
			}
		})
	}
}

// A CLI child's bounds are hang guards derived from the parent test's
// deadline, never a fixed clock: on a loaded host candidate qualification
// may need longer than any fixed budget. A child that runs out of its budget,
// including because the test binary's own deadline ran out, is reported as
// budget exhaustion (TestCLIChildBudgetExhaustionIsReported), never as a
// qualification failure or an expected refusal.
func TestCLIChildBudgetFollowsDeadline(t *testing.T) {
	cmd, cancel, _ := cliChild(t, t.TempDir(), "nonce", "check")
	defer cancel()
	budget := ""
	for _, entry := range cmd.Env {
		if value, ok := strings.CutPrefix(entry, "GO_MCP_CLI_BUDGET="); ok {
			budget = value
		}
	}
	operation, err := time.ParseDuration(budget)
	limit := 10 * time.Minute
	if deadline, ok := t.Deadline(); ok {
		limit = time.Until(deadline)
	}
	if err != nil || operation <= 0 || operation >= limit {
		t.Fatalf("FAIL CLI child budget %q (%v) is not inside the test deadline %s", budget, err, limit)
	}
	if limit > 5*time.Minute && operation <= 150*time.Second {
		t.Errorf("FAIL CLI child budget %s is a fixed clock, not derived from the deadline %s", operation, limit)
	}
	childTimeout := time.Duration(0)
	for _, arg := range cmd.Args {
		if value, ok := strings.CutPrefix(arg, "-test.timeout="); ok {
			childTimeout, _ = time.ParseDuration(value)
		}
	}
	if childTimeout <= operation || childTimeout >= limit {
		t.Errorf("FAIL CLI child test timeout %s must lie between its operation budget %s and the test deadline %s", childTimeout, operation, limit)
	}
	// Short deadlines scale the bounds; none passes the time left.
	for _, remaining := range []time.Duration{4 * time.Second, 15 * time.Second, 39 * time.Second, 40 * time.Second, 10 * time.Minute} {
		kill, timeout, budget, err := childBounds(remaining)
		if err != nil || budget <= 0 || budget >= timeout || timeout >= kill || kill >= remaining {
			t.Errorf("FAIL CLI child bounds for %s left: budget %s, timeout %s, kill %s, err %v", remaining, budget, timeout, kill, err)
		}
	}
	if _, _, _, err := childBounds(3 * time.Second); err == nil || !strings.Contains(err.Error(), "at least 4s") {
		t.Errorf("FAIL CLI child bounds accepted 3s left: %v", err)
	}
}

// A CLI child whose operation budget expires is reported as exhausted. The
// 1 ns budget expires before any qualification command starts, so these
// children publish nothing; the fixture is checked unchanged at the end.
func TestCLIChildBudgetExhaustionIsReported(t *testing.T) {
	repo, nonce := cliScratch(t)
	before := protocolSnapshot(t, repo)
	exhausted := func(t *testing.T, mode string) (*exec.Cmd, *bytes.Buffer) {
		t.Helper()
		cmd, cancel, stderr := cliChild(t, repo, nonce, mode)
		t.Cleanup(cancel)
		cmd.Env = append(cmd.Env, "GO_MCP_CLI_BUDGET=1ns")
		return cmd, stderr
	}
	t.Run("marker", func(t *testing.T) {
		cmd, stderr := exhausted(t, "check")
		stdout, _ := cmd.Output()
		if !strings.Contains(stderr.String(), budgetExhaustedMarker+" budget=1ns") {
			t.Fatalf("FAIL budget exhaustion not marked: stdout=%s stderr=%s", stdout, stderr.Bytes())
		}
	})
	t.Run("checkpoint", func(t *testing.T) {
		cmd, stderr := exhausted(t, "staged")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		message := checkpointOutcome(cmd, bufio.NewReader(stdout), stderr, "staged", started)
		if !strings.Contains(message, "FAIL CLI child budget exhausted: staged budget 1ns") {
			t.Fatalf("FAIL checkpoint path did not report exhaustion: %q", message)
		}
	})
	t.Run("expected-failure", func(t *testing.T) {
		cmd, stderr := exhausted(t, "generate")
		run := fixtureCLIOutcome(cmd, stderr, "generate", 1)
		if run.code != 1 || !strings.Contains(run.failure, "FAIL CLI child budget exhausted: generate budget 1ns") {
			t.Fatalf("FAIL expected failure accepted on exhaustion: exit=%d failure=%q stderr=%s", run.code, run.failure, stderr.Bytes())
		}
	})
	t.Run("no-marker", func(t *testing.T) {
		cmd, cancel, stderr := cliChild(t, repo, nonce, "inspect")
		defer cancel()
		run := fixtureCLIOutcome(cmd, stderr, "inspect", 0)
		if run.failure != "" || strings.Contains(stderr.String(), budgetExhaustedMarker) {
			t.Fatalf("FAIL child with a normal budget reported exhaustion: failure=%q stderr=%s", run.failure, stderr.Bytes())
		}
	})
	if !maps.Equal(before, protocolSnapshot(t, repo)) {
		t.Error("FAIL exhausted children changed the fixture")
	}
}

// A killed-CLI child that stops before its checkpoint reports why: the failing
// qualification targets of its envelope keep their detail.
func TestCheckpointFailureKeepsQualificationDetail(t *testing.T) {
	if os.Getenv("GO_MCP_CLI_ENVELOPE_CHILD") == "1" {
		// A child that fails before its checkpoint with an envelope far larger
		// than a pipe buffer, its detail ending in a marker.
		_, _ = io.WriteString(os.Stdout, largeEnvelope())
		os.Exit(1)
	}
	t.Run("large-envelope-read-before-kill", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCheckpointFailureKeepsQualificationDetail$")
		cmd.Env = append(os.Environ(), "GO_MCP_CLI_ENVELOPE_CHILD=1")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(stdout)
		line, err := reader.ReadString('\n')
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("FAIL envelope child wrote no first line: %v", err)
		}
		if message := failedCheckpoint(cmd, line, reader, 10*time.Second); !strings.Contains(message, "END-OF-DETAIL") || !strings.Contains(message, "tests=false") {
			t.Errorf("FAIL killed CLI envelope truncated: %d bytes, ends %q", len(message), message[max(0, len(message)-80):])
		}
	})
	envelope := "{\n  \"version\": 1,\n  \"command\": \"generate\",\n  \"status\": \"failed\",\n  \"data\": {\n" +
		"    \"error\": \"generate: complete candidate qualification required\",\n    \"qualification\": [\n" +
		"      {\"candidate\": \".\", \"targets\": [{\"target\": \"linux/amd64\", \"package\": true, \"tests\": true}], \"passed\": true},\n" +
		"      {\"candidate\": \"cmd/mcpgen\", \"targets\": [{\"target\": \"windows/amd64\", \"package\": true, \"tests\": false,\n" +
		"        \"detail\": \"compile fixture detail\\nqualification command timed out\"}], \"passed\": false}\n    ]\n  }\n}\n"
	first, rest, _ := strings.Cut(envelope, "\n")
	message := checkpointFailure(first+"\n", strings.NewReader(rest))
	for _, want := range []string{"cmd/mcpgen windows/amd64", "tests=false", "qualification command timed out", "complete candidate qualification required"} {
		if !strings.Contains(message, want) {
			t.Errorf("FAIL checkpoint failure lost %q: %s", want, message)
		}
	}
	if strings.Contains(message, "linux/amd64") {
		t.Errorf("FAIL checkpoint failure lists a passing target: %s", message)
	}
	if raw := checkpointFailure("not an envelope\n", strings.NewReader("tail bytes")); !strings.Contains(raw, "not an envelope") || !strings.Contains(raw, "tail bytes") {
		t.Errorf("FAIL checkpoint failure dropped raw output: %s", raw)
	}
}

// largeEnvelope is a failed CLI envelope whose qualification detail is 2 MiB,
// ending in END-OF-DETAIL.
func largeEnvelope() string {
	detail := strings.Repeat("compile fixture detail line\\n", (2<<20)/29) + "END-OF-DETAIL"
	return "{\n  \"version\": 1,\n  \"command\": \"generate\",\n  \"status\": \"failed\",\n  \"data\": {\n" +
		"    \"error\": \"generate: complete candidate qualification required\",\n    \"qualification\": [\n" +
		"      {\"candidate\": \"cmd/mcpgen\", \"targets\": [{\"target\": \"windows/amd64\", \"package\": true, \"tests\": false,\n" +
		"        \"detail\": \"" + detail + "\"}], \"passed\": false}\n    ]\n  }\n}\n"
}

func TestRepairA13GitBounds(t *testing.T) {
	var output gitOutput
	// io.Copy must not discover an embedded Buffer.ReadFrom that bypasses Write.
	_, err := io.Copy(&output, strings.NewReader(strings.Repeat("x", (8<<20)+1)))
	if err == nil || output.body.Len() > 8<<20 {
		t.Error("FAIL bootstrap Git output bound bypassed")
	}
}
