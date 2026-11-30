package publish

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/cmd/mcpgen/internal/ownership"
)

// generations lists the owned bytes of each successive publication. The first
// is already on disk in fixture; deletions and additions alternate on purpose.
var generations = []map[string]string{
	{"a.go": "old a", "stale.go": "old stale", "z.go": "old z"},
	{"a.go": "new a", "b.go": "new b", "z.go": "new z"},
	{"a.go": "third a", "b.go": "new b", "c.go": "third c", "z.go": "new z"},
	{"a.go": "fourth a", "c.go": "fourth c"},
}

// chain publishes generations[1:depth] and returns the options that publish
// generations[depth] next, so a fault can strike the (depth)th publication with
// 0..depth-1 prior journals and stage garbage behind it.
func chain(t *testing.T, depth int) (string, Options) {
	t.Helper()
	repo, _ := fixture(t)
	for i := 1; i < depth; i++ {
		options := next(t, i-1, i)
		if _, err := Publish(context.Background(), repo, options); err != nil {
			t.Fatalf("FAIL setup publication %d: %v", i, err)
		}
	}
	return repo, next(t, depth-1, depth)
}

// clone copies a quiescent repository tree without syncing, so a sweep can start
// every case from the same published history at a fraction of the setup cost.
func clone(t *testing.T, source string) string {
	t.Helper()
	target := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(destination, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected non-regular file %s", relative)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, body, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func next(t *testing.T, from, to int) Options {
	t.Helper()
	previous, err := ownership.Candidate(generation(t, generations[from]))
	if err != nil {
		t.Fatal(err)
	}
	return Options{Previous: previous, Files: generation(t, generations[to])}
}

// failAt returns a hook that fails exactly the k-th checkpoint (zero based) and
// a function that reports every checkpoint seen so far.
func failAt(k int) (Hook, func() []string) {
	var mutex sync.Mutex
	var seen []string
	return func(point, name string) error {
			mutex.Lock()
			defer mutex.Unlock()
			seen = append(seen, point+" "+name)
			if len(seen)-1 == k {
				return fmt.Errorf("fault %d at %s: %w", k, point, errInjected)
			}
			return nil
		}, func() []string {
			mutex.Lock()
			defer mutex.Unlock()
			return append([]string(nil), seen...)
		}
}

var digests = regexp.MustCompile(`[0-9a-f]{32,64}`)

// representative keeps the first two occurrences of each checkpoint kind, with
// stage tokens and digests normalized, so the sweep stays bounded in time while
// every distinct failure path is still struck.
func representative(points []string) []int {
	counts := map[string]int{}
	var chosen []int
	for k, point := range points {
		kind := digests.ReplaceAllString(point, "H")
		if counts[kind]++; counts[kind] <= 2 {
			chosen = append(chosen, k)
		}
	}
	return chosen
}

func verify(t *testing.T, repo string, want map[string]string) {
	t.Helper()
	got := publicBytes(t, repo)
	delete(got, "sentinel.txt")
	expected := map[string]string{}
	for name, body := range generation(t, want) {
		expected[name] = string(body)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("FAIL published bytes\n got %v\nwant %v", got, expected)
	}
}

// TestPublishFaultSweep fails every filesystem checkpoint of a publication, one
// at a time, at several journal depths. Each fault must surface, leave bytes
// that recovery restores exactly, and still let the same publication succeed.
func TestPublishFaultSweep(t *testing.T) {
	for _, depth := range []int{1, 3} {
		base, options := chain(t, depth)
		hook, seen := failAt(-1)
		recording := options
		recording.Hook = hook
		if _, err := Publish(context.Background(), clone(t, base), recording); err != nil {
			t.Fatal(err)
		}
		points := seen()
		if len(points) < 30 {
			t.Fatalf("FAIL recorded only %d checkpoints at depth %d", len(points), depth)
		}
		for _, k := range representative(points) {
			t.Run(fmt.Sprintf("depth%d/%03d-%s", depth, k, strings.ReplaceAll(points[k], " ", "-")), func(t *testing.T) {
				t.Parallel()
				repo := clone(t, base)
				before := publicBytes(t, repo)
				prior, err := Inspect(repo)
				if err != nil {
					t.Fatal(err)
				}
				hook, _ := failAt(k)
				faulted := options
				faulted.Hook = hook
				if _, err := Publish(context.Background(), repo, faulted); !errors.Is(err, errInjected) {
					t.Fatalf("FAIL fault %d (%s) not surfaced: %v", k, points[k], err)
				}
				journal, err := Inspect(repo)
				if err != nil {
					t.Fatalf("FAIL journal unverifiable after fault %d: %v", k, err)
				}
				if journal != nil && (prior == nil || journal.Token != prior.Token) {
					if _, err := Recover(context.Background(), repo, "restore", nil); err != nil {
						t.Fatalf("FAIL restore after fault %d: %v", k, err)
					}
				}
				if got := publicBytes(t, repo); !reflect.DeepEqual(got, before) {
					t.Fatalf("FAIL fault %d (%s) lost original bytes\n got %v\nwant %v", k, points[k], got, before)
				}
				if _, err := Publish(context.Background(), repo, options); err != nil {
					t.Fatalf("FAIL retry after fault %d (%s): %v", k, points[k], err)
				}
				verify(t, repo, generations[depth])
			})
		}
	}
}

// TestRecoverFaultSweep interrupts an application, then fails every checkpoint
// of recovery in turn; recovery must stay retryable and reach the exact bytes.
func TestRecoverFaultSweep(t *testing.T) {
	for _, action := range []string{"complete", "restore"} {
		base := func() string {
			repo, options := chain(t, 2)
			options.Hook = stop("after-replace", "a.go")
			if _, err := Publish(context.Background(), repo, options); !errors.Is(err, errInjected) {
				t.Fatal(err)
			}
			return repo
		}()
		want := generations[2]
		if action == "restore" {
			want = generations[1]
		}
		hook, seen := failAt(-1)
		if _, err := Recover(context.Background(), clone(t, base), action, hook); err != nil {
			t.Fatal(err)
		}
		points := seen()
		for _, k := range representative(points) {
			t.Run(fmt.Sprintf("%s/%03d-%s", action, k, strings.ReplaceAll(points[k], " ", "-")), func(t *testing.T) {
				t.Parallel()
				repo := clone(t, base)
				hook, _ := failAt(k)
				if _, err := Recover(context.Background(), repo, action, hook); !errors.Is(err, errInjected) {
					t.Fatalf("FAIL recovery fault %d (%s) not surfaced: %v", k, points[k], err)
				}
				if _, err := Inspect(repo); err != nil {
					t.Fatalf("FAIL journal unverifiable after recovery fault %d: %v", k, err)
				}
				if _, err := Recover(context.Background(), repo, action, nil); err != nil {
					t.Fatalf("FAIL retry recovery after fault %d (%s): %v", k, points[k], err)
				}
				verify(t, repo, want)
			})
		}
	}
}
