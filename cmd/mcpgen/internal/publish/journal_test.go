package publish

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/ownership"
)

// interrupted leaves a verified journal in the applying state: a.go is already
// replaced, the other outputs and the manifest are not.
func interrupted(t *testing.T) (string, Options, *Journal) {
	t.Helper()
	repo, options := fixture(t)
	hooked := options
	hooked.Hook = stop("after-replace", "a.go")
	if _, err := Publish(context.Background(), repo, hooked); !errors.Is(err, errInjected) {
		t.Fatalf("FAIL interruption not reached: %v", err)
	}
	journal, err := Inspect(repo)
	if err != nil || journal == nil || journal.State != "applying" {
		t.Fatalf("FAIL interrupted journal: %+v %v", journal, err)
	}
	return repo, options, journal
}

func writeJournalFile(t *testing.T, repo string, j *Journal, restage bool) {
	t.Helper()
	if restage {
		body, err := stageBody(j)
		if err != nil {
			t.Fatal(err)
		}
		j.StageSHA256 = ownership.Digest(body)
		index := filepath.Join(repo, "protocol", stageDir(j.Token), "index.json")
		if err := os.WriteFile(index, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	body, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "protocol", JournalName), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestJournalValidationRejectsEveryMalformation(t *testing.T) {
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, row := range []struct {
		name    string
		want    string
		restage bool
		mutate  func(*Journal)
	}{
		{"version", "invalid journal identity", false, func(j *Journal) { j.Version = 3 }},
		{"token", "invalid journal identity", false, func(j *Journal) { j.Token = "ZZ" }},
		{"empty", "invalid journal identity", false, func(j *Journal) { j.Files = nil }},
		{"state", "invalid journal identity", false, func(j *Journal) { j.State = "bogus" }},
		{"garbage-bound", "invalid journal identity", false, func(j *Journal) { j.Garbage = make([]stageRef, 9) }},
		{"unsafe-name", "unsafe output name", false, func(j *Journal) { j.Files[0].Name = "../a.go" }},
		{"duplicate-entry", "invalid journal entry", false, func(j *Journal) { j.Files[1] = j.Files[0] }},
		{"case-folded-entry", "invalid journal entry", false, func(j *Journal) { j.Files[1].Name = "A.go" }},
		{"no-hashes", "invalid journal entry", false, func(j *Journal) { j.Files[0].Before, j.Files[0].After = "", "" }},
		{"bad-hash", "invalid journal entry", false, func(j *Journal) { j.Files[0].Before = "zz" }},
		{"bad-mode", "invalid journal entry", false, func(j *Journal) { j.Files[0].Mode = 0o1000 }},
		{"unbound-intent", "unbound journal intent", false, func(j *Journal) { j.Intent = "nothere.go" }},
		{"complete-with-intent", "inconsistent journal intent state", false, func(j *Journal) { j.State = "complete" }},
		{"applying-without-intent", "inconsistent journal intent state", false, func(j *Journal) { j.Intent = "" }},
		{"noncanonical-order", "noncanonical journal order", false, func(j *Journal) { j.Files[0], j.Files[1] = j.Files[1], j.Files[0] }},
		{"manifest-not-candidate", "missing candidate manifest", false, func(j *Journal) { j.Files[len(j.Files)-1].After = "" }},
		{"stage-identity", "journal stage identity differs", false, func(j *Journal) { j.StageSHA256 = digest }},
		{"prior-lacks-manifest", "prior inventory lacks manifest", true, func(j *Journal) { j.Files[len(j.Files)-1].Before = "" }},
		{"inventory-differs", "staged ownership inventory differs", true, func(j *Journal) { j.Files[0].Before = digest }},
		{"garbage-token", "invalid prior stage reference", false, func(j *Journal) { j.Garbage = []stageRef{{"nope", digest}} }},
		{"garbage-digest", "invalid prior stage reference", false, func(j *Journal) { j.Garbage = []stageRef{{strings.Repeat("a", 32), "short"}} }},
		{"garbage-is-current", "invalid prior stage reference", false, func(j *Journal) { j.Garbage = []stageRef{{j.Token, digest}} }},
		{"garbage-duplicate", "invalid prior stage reference", false, func(j *Journal) {
			ref := stageRef{strings.Repeat("b", 32), digest}
			j.Garbage = []stageRef{ref, ref}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, _, journal := interrupted(t)
			row.mutate(journal)
			writeJournalFile(t, repo, journal, row.restage)
			before := publicBytes(t, repo)
			if _, err := Inspect(repo); err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("FAIL Inspect accepted or misreported %s: %v", row.name, err)
			}
			for _, action := range []string{"complete", "restore"} {
				if _, err := Recover(context.Background(), repo, action, nil); err == nil || !strings.Contains(err.Error(), row.want) {
					t.Errorf("FAIL Recover %s accepted or misreported %s: %v", action, row.name, err)
				}
			}
			if !reflect.DeepEqual(before, publicBytes(t, repo)) {
				t.Error("FAIL rejected journal changed published bytes")
			}
		})
	}
}

func TestJournalStageBytesAreVerified(t *testing.T) {
	for _, row := range []struct{ name, want string }{
		{"missing-blob", "corrupt staged bytes"},
		{"corrupt-blob", "corrupt staged bytes"},
		{"missing-index", "stage inventory corrupt or absent"},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, _, journal := interrupted(t)
			target := filepath.Join(repo, "protocol", stagePath(journal.Token, journal.Files[0].After))
			switch row.name {
			case "missing-blob":
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
			case "corrupt-blob":
				if err := os.WriteFile(target, []byte("not the staged bytes"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "missing-index":
				target = filepath.Join(repo, "protocol", stageDir(journal.Token), "index.json")
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Inspect(repo); err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("FAIL %s: %v", row.name, err)
			}
		})
	}
}

func TestInspectAndRecoverEdges(t *testing.T) {
	t.Run("no-protocol-directory", func(t *testing.T) {
		journal, err := Inspect(t.TempDir())
		if journal != nil || err != nil {
			t.Fatalf("FAIL absent output directory is not an empty inspection: %+v %v", journal, err)
		}
	})
	t.Run("repository-is-a-file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Inspect(file); err == nil {
			t.Fatal("FAIL file accepted as repository")
		}
	})
	t.Run("recover-without-journal", func(t *testing.T) {
		repo, _ := fixture(t)
		receipt, err := Recover(context.Background(), repo, "restore", nil)
		if err != nil || receipt.State != "no-journal" || len(receipt.Changed) != 0 {
			t.Fatalf("FAIL no-journal recovery: %+v %v", receipt, err)
		}
	})
	t.Run("invalid-action", func(t *testing.T) {
		repo, _ := fixture(t)
		if _, err := Recover(context.Background(), repo, "delete", nil); err == nil || !strings.Contains(err.Error(), "invalid recovery action") {
			t.Fatalf("FAIL action accepted: %v", err)
		}
	})
	t.Run("terminal-output-edited", func(t *testing.T) {
		repo, options := fixture(t)
		if _, err := Publish(context.Background(), repo, options); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "protocol", "b.go"), []byte("edited"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Inspect(repo); err == nil || !strings.Contains(err.Error(), "terminal output changed: b.go") {
			t.Fatalf("FAIL edited terminal output accepted: %v", err)
		}
	})
}

func TestPublishRefusals(t *testing.T) {
	for _, row := range []struct {
		name, want string
		setup      func(t *testing.T, repo string, options *Options)
	}{
		{"candidate-without-manifest", "", func(_ *testing.T, _ string, o *Options) { delete(o.Files, ownership.ManifestName) }},
		{"prior-inventory-changed", "prior inventory changed after qualification", func(_ *testing.T, _ string, o *Options) {
			o.Previous = map[string]string{}
		}},
		{"output-directory-is-symlink", "aliased or not a directory", func(t *testing.T, repo string, _ *Options) {
			if err := os.RemoveAll(filepath.Join(repo, "protocol")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(repo, "protocol")); err != nil {
				t.Fatal(err)
			}
		}},
		{"output-directory-is-file", "aliased or not a directory", func(t *testing.T, repo string, _ *Options) {
			if err := os.RemoveAll(filepath.Join(repo, "protocol")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, "protocol"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"unowned-file-pending", "unowned pending metadata: " + filePending, func(t *testing.T, repo string, _ *Options) {
			if err := os.WriteFile(filepath.Join(repo, "protocol", filePending), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"unowned-journal-pending", "unowned pending metadata: " + journalPending, func(t *testing.T, repo string, _ *Options) {
			if err := os.WriteFile(filepath.Join(repo, "protocol", journalPending), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"corrupt-journal", "corrupt journal", func(t *testing.T, repo string, _ *Options) {
			if err := os.WriteFile(filepath.Join(repo, "protocol", JournalName), []byte("{broken"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"second-revalidation", "second revalidation", func(_ *testing.T, _ string, o *Options) {
			calls := 0
			o.Revalidate = func() error {
				if calls++; calls == 2 {
					return errors.New("second revalidation")
				}
				return nil
			}
		}},
		{"original-changed-during-qualification", "original changed: a.go", func(t *testing.T, repo string, o *Options) {
			o.Revalidate = func() error {
				return os.WriteFile(filepath.Join(repo, "protocol", "a.go"), []byte("raced"), 0o644)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, options := fixture(t)
			row.setup(t, repo, &options)
			_, err := Publish(context.Background(), repo, options)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("FAIL %s: %v", row.name, err)
			}
			if info, statErr := os.Lstat(filepath.Join(repo, "protocol")); statErr == nil && info.IsDir() {
				if _, lockErr := os.Lstat(filepath.Join(repo, "protocol", LockName)); !errors.Is(lockErr, os.ErrNotExist) {
					t.Errorf("FAIL refused publication left its lock: %v", lockErr)
				}
			}
		})
	}
}

func TestPublishRequiresRecoveryOfUnfinishedJournal(t *testing.T) {
	repo, options := fixture(t)
	hooked := options
	hooked.Hook = stop("staged", "")
	if _, err := Publish(context.Background(), repo, hooked); !errors.Is(err, errInjected) {
		t.Fatalf("FAIL staged checkpoint not reached: %v", err)
	}
	before := publicBytes(t, repo)
	if _, err := Publish(context.Background(), repo, options); err == nil || !strings.Contains(err.Error(), "unfinished journal requires recovery") {
		t.Fatalf("FAIL unfinished journal accepted: %v", err)
	}
	if !reflect.DeepEqual(before, publicBytes(t, repo)) {
		t.Error("FAIL refused publication changed bytes")
	}
}

func TestLockOwnershipIsVerifiedOnRelease(t *testing.T) {
	for _, row := range []struct {
		name, want string
		tamper     func(t *testing.T, lock string)
	}{
		{"replaced", "lock identity changed", func(t *testing.T, lock string) {
			if err := os.Remove(lock); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(lock, []byte("another owner"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"rewritten", "lock owner changed", func(t *testing.T, lock string) {
			if err := os.WriteFile(lock, []byte("another owner"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, options := fixture(t)
			lock := filepath.Join(repo, "protocol", LockName)
			tampered := false
			options.Hook = func(point, _ string) error {
				if point == "cleanup" && !tampered {
					tampered = true
					row.tamper(t, lock)
				}
				return nil
			}
			if _, err := Publish(context.Background(), repo, options); err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("FAIL %s lock accepted on release: %v", row.name, err)
			}
			if !tampered {
				t.Fatal("FAIL tamper point not reached")
			}
		})
	}
}

// garbageFixture leaves a complete journal that still lists the previous stage
// for cleanup: the second publication stops at its final cleanup checkpoint.
func garbageFixture(t *testing.T) (string, Options, string) {
	t.Helper()
	repo, options := chain(t, 2)
	cleanups := 0
	hooked := options
	hooked.Hook = func(point, _ string) error {
		if point == "cleanup" {
			if cleanups++; cleanups == 2 {
				return errInjected
			}
		}
		return nil
	}
	if _, err := Publish(context.Background(), repo, hooked); !errors.Is(err, errInjected) {
		t.Fatalf("FAIL final cleanup checkpoint not reached: %v", err)
	}
	journal, err := Inspect(repo)
	if err != nil || journal == nil || journal.State != "complete" || len(journal.Garbage) != 1 {
		t.Fatalf("FAIL garbage fixture: %+v %v", journal, err)
	}
	return repo, next(t, 2, 3), filepath.Join(repo, "protocol", stageDir(journal.Garbage[0].Token))
}

func TestPriorStageCleanupIsVerifiedBeforeDeletion(t *testing.T) {
	for _, row := range []struct {
		name, want string
		tamper     func(t *testing.T, stage string)
	}{
		{"unowned-entry", "unowned or aliased stage cleanup entry", func(t *testing.T, stage string) {
			if err := os.WriteFile(filepath.Join(stage, "unowned.txt"), []byte("keep me"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed-blob", "changed previous staged bytes", func(t *testing.T, stage string) {
			entries, err := os.ReadDir(stage)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if entry.Name() != "index.json" {
					if err := os.WriteFile(filepath.Join(stage, entry.Name()), []byte("changed"), 0o600); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatal("FAIL no staged blob to change")
		}},
		{"changed-index", "previous stage index changed", func(t *testing.T, stage string) {
			if err := os.WriteFile(filepath.Join(stage, "index.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"index-without-listing", "previous stage index changed", func(t *testing.T, stage string) {
			if err := os.Remove(filepath.Join(stage, "index.json")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, options, stage := garbageFixture(t)
			row.tamper(t, stage)
			before := publicBytes(t, repo)
			if _, err := Publish(context.Background(), repo, options); err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("FAIL %s: %v", row.name, err)
			}
			if !reflect.DeepEqual(before, publicBytes(t, repo)) {
				t.Error("FAIL refused cleanup changed published bytes")
			}
			if _, err := os.Stat(stage); err != nil {
				t.Errorf("FAIL refused cleanup deleted the previous stage: %v", err)
			}
		})
	}
	t.Run("emptied-stage-is-removed", func(t *testing.T) {
		repo, options, stage := garbageFixture(t)
		if err := os.RemoveAll(stage); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(stage, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := Publish(context.Background(), repo, options); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("FAIL emptied stage directory not collected: %v", err)
		}
		verify(t, repo, generations[3])
	})
}

// TestFailedWriteCleanupSparesAReplacedFile pins the cleanup contract of a
// failed pending write on every platform: the writer removes only the file it
// created, never one swapped in under its name. The swap is injected at two
// points. After the writer closed its handle, any platform allows a rename
// over the name, so the identity check must refuse the removal everywhere.
// While the handle is still open, the platform decides: unix renames over an
// open file, while windows refuses with a sharing violation because Go opens
// files without FILE_SHARE_DELETE. A refused swap leaves the writer's own file,
// which the failed write must then remove.
func TestFailedWriteCleanupSparesAReplacedFile(t *testing.T) {
	for _, point := range []string{"close", "sync"} {
		t.Run("after-"+point, func(t *testing.T) {
			repo, options := fixture(t)
			pending := filepath.Join(repo, "protocol", journalPending)
			replacement := filepath.Join(repo, "replacement")
			hooked, swapped := false, false
			var swapErr error
			options.Hook = func(at, name string) error {
				if at != point || name != journalPending || hooked {
					return nil
				}
				hooked = true
				if err := os.WriteFile(replacement, []byte("not ours"), 0o600); err != nil {
					return err
				}
				if swapErr = os.Rename(replacement, pending); swapErr != nil {
					return swapErr
				}
				swapped = true
				return errInjected
			}
			_, err := Publish(context.Background(), repo, options)
			if !hooked {
				t.Fatalf("FAIL %s checkpoint never reached for %s: %v", point, journalPending, err)
			}
			if point == "close" && !swapped {
				t.Fatalf("FAIL rename over a closed pending file refused: %v", swapErr)
			}
			if !swapped {
				// The platform refused to replace the open file: the failure is
				// the refusal itself, and the writer's own file is gone.
				if !errors.Is(err, swapErr) {
					t.Fatalf("FAIL refused swap not reported: %v", err)
				}
				if _, statErr := os.Lstat(pending); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("FAIL failed write left its own pending file: %v", statErr)
				}
				if body, readErr := os.ReadFile(replacement); readErr != nil || string(body) != "not ours" {
					t.Fatalf("FAIL refused swap changed the other file: %q %v", body, readErr)
				}
				return
			}
			if !errors.Is(err, errInjected) || !strings.Contains(err.Error(), "identity changed") {
				t.Fatalf("FAIL swap not reported: %v", err)
			}
			if body, readErr := os.ReadFile(pending); readErr != nil || string(body) != "not ours" {
				t.Fatalf("FAIL cleanup deleted the replacement file: %q %v", body, readErr)
			}
		})
	}
}

func TestStagingDirectorySwapIsDetected(t *testing.T) {
	repo, options := fixture(t)
	options.Hook = func(point, name string) error {
		if point == "rename" && name == "a.go" {
			stages, err := os.ReadDir(filepath.Join(repo, "protocol", stateName))
			if err != nil || len(stages) != 1 {
				return errors.New("stage directory not found")
			}
			stage := filepath.Join(repo, "protocol", stateName, stages[0].Name())
			if err := os.Rename(stage, stage+"-moved"); err != nil {
				return err
			}
			return os.Mkdir(stage, 0o700)
		}
		return nil
	}
	if _, err := Publish(context.Background(), repo, options); err == nil || !strings.Contains(err.Error(), "staging directory identity changed") {
		t.Fatalf("FAIL swapped stage directory accepted: %v", err)
	}
}
