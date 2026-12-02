package acquire

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// pinnedServer serves the pinned body and returns options bound to it.
func pinnedServer(t *testing.T, handler http.HandlerFunc) Options {
	t.Helper()
	want, opts := pin()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	opts.SHA256 = want
	opts.Client = server.Client()
	opts.URL = server.URL + "/" + opts.Commit + "/schema.json"
	return opts
}

func servePinned(w http.ResponseWriter, _ *http.Request) {
	_, _ = fmt.Fprint(w, "schema-body-for-pinning")
}

// repoDir creates a live repository directory holding one sentinel file.
func repoDir(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

func setTempDir(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

// A host whose temporary directory is itself a symlink (macOS /var, a linked
// /tmp) must still accept a candidate under it; a host without one never
// reaches that branch, so the test builds the alias on every platform.
func TestCandidateAcceptsAliasedTemporaryDirectory(t *testing.T) {
	opts := pinnedServer(t, servePinned)
	repo := repoDir(t)
	real := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("FAIL precondition: symlink unavailable: %v", err)
	}
	setTempDir(t, alias)
	result, err := Candidate(repo, filepath.Join(alias, "candidate"), opts)
	if err != nil || result == nil || result.SHA256 != opts.SHA256 {
		t.Fatalf("FAIL aliased temporary directory refused: %v", err)
	}
	for _, name := range []string{"schema.json", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(real, "candidate", name)); err != nil {
			t.Errorf("FAIL %s not written through the alias: %v", name, err)
		}
	}
}

func TestCandidateRejectsAliasedAncestor(t *testing.T) {
	for _, name := range []string{"inside-temporary", "outside-temporary"} {
		t.Run(name, func(t *testing.T) {
			opts := pinnedServer(t, servePinned)
			repo := repoDir(t)
			base := t.TempDir()
			real := filepath.Join(base, "real")
			if err := os.Mkdir(real, 0o755); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(base, "link")
			if err := os.Symlink(real, link); err != nil {
				t.Skipf("FAIL precondition: symlink unavailable: %v", err)
			}
			if name == "outside-temporary" {
				setTempDir(t, t.TempDir())
			}
			_, err := Candidate(repo, filepath.Join(link, "candidate"), opts)
			if err == nil || !strings.Contains(err.Error(), "ancestor is aliased") {
				t.Fatalf("FAIL aliased ancestor accepted or misreported: %v", err)
			}
			if _, statErr := os.Lstat(filepath.Join(real, "candidate")); !os.IsNotExist(statErr) {
				t.Errorf("FAIL rejected candidate wrote through the alias: %v", statErr)
			}
		})
	}
}

func TestCandidateRejectsBadArgumentsBeforeFetching(t *testing.T) {
	// The server's handler runs on its own goroutine.
	var fetched atomic.Bool
	opts := pinnedServer(t, func(w http.ResponseWriter, r *http.Request) { fetched.Store(true); servePinned(w, r) })
	repo := repoDir(t)
	parent := filepath.Dir(repo)
	cases := map[string]struct{ repo, directory string }{
		"empty":           {repo, ""},
		"unclean":         {repo, parent + string(filepath.Separator) + "x" + string(filepath.Separator) + ".." + string(filepath.Separator) + "y"},
		"missing-repo":    {filepath.Join(parent, "absent"), filepath.Join(parent, "candidate")},
		"missing-parent":  {repo, filepath.Join(parent, "absent", "candidate")},
		"hidden-name":     {repo, filepath.Join(parent, ".candidate")},
		"reserved-name":   {repo, filepath.Join(parent, "CON")},
		"unsafe-name":     {repo, filepath.Join(parent, "bad name")},
		"contains-repo":   {filepath.Join(parent, "candidate", "repo"), filepath.Join(parent, "candidate")},
		"candidate-exist": {repo, repo},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if name == "contains-repo" {
				if err := os.MkdirAll(c.repo, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Candidate(c.repo, c.directory, opts); err == nil {
				t.Fatalf("FAIL %s accepted", name)
			}
		})
	}
	if fetched.Load() {
		t.Error("FAIL a rejected argument reached the network")
	}
}

func TestFetchFailuresWriteNothing(t *testing.T) {
	status := pinnedServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	unreachable := pinnedServer(t, servePinned)
	unreachable.URL = "https://127.0.0.1:1/" + unreachable.Commit + "/schema.json"
	for name, opts := range map[string]Options{"status": status, "unreachable": unreachable} {
		t.Run(name, func(t *testing.T) {
			opts.InputsDir = t.TempDir()
			if _, err := Run(opts); err == nil {
				t.Fatalf("FAIL %s fetch accepted", name)
			}
			if entries, _ := os.ReadDir(opts.InputsDir); len(entries) != 0 {
				t.Errorf("FAIL failed fetch left %v", entries)
			}
		})
	}
}

func TestRunRefusesUnusableInputsDirectory(t *testing.T) {
	_, opts := pin()
	opts.SHA256 = strings.Repeat("a", 64)
	opts.InputsDir = filepath.Join(t.TempDir(), "absent")
	if _, err := Run(opts); err == nil {
		t.Fatal("FAIL missing inputs directory accepted")
	}
	opts.InputsDir = t.TempDir()
	if err := os.Mkdir(filepath.Join(opts.InputsDir, "schema.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err == nil || strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("FAIL a directory standing for the schema must be refused as unreadable, not fetched over: %v", err)
	}
}
