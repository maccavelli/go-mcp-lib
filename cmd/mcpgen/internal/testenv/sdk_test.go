package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fatalStop struct{}

// capture records the first fatal report and unwinds like testing.T.FailNow.
type capture struct {
	testing.TB
	message string
}

func (c *capture) Helper() {}

func (c *capture) Fatal(args ...any) {
	c.message = fmt.Sprint(args...)
	panic(fatalStop{})
}

func (c *capture) Fatalf(format string, args ...any) {
	c.message = fmt.Sprintf(format, args...)
	panic(fatalStop{})
}

func resolve(t *testing.T) (directory, message string, fatal bool) {
	t.Helper()
	c := &capture{TB: t}
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, ok := recovered.(fatalStop); !ok {
				panic(recovered)
			}
			message, fatal = c.message, true
		}
	}()
	return SDKDir(c), "", false
}

func repository(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func fixtureRoot(t *testing.T, versions string, files map[string][]byte) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "versions.json"), []byte(versions), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
}

func TestSDKDirResolvesThePinnedSource(t *testing.T) {
	t.Chdir(filepath.Join(repository(t), "cmd", "mcpgen"))
	directory, message, fatal := resolve(t)
	if fatal {
		t.Fatalf("FAIL pinned SDK not resolved: %s", message)
	}
	if filepath.Base(directory) != "mcp" || !strings.Contains(directory, "go-sdk@v") {
		t.Fatalf("FAIL SDK directory identity: %s", directory)
	}
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		t.Fatalf("FAIL SDK directory unavailable: %v", err)
	}
}

func TestSDKDirRefusesUnpreparedInputs(t *testing.T) {
	const module = `"github.com/modelcontextprotocol/go-sdk"`
	root := repository(t)
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	pins := func(version string) string {
		return `{"runtime-dependencies":{` + module + `:{"version":"` + version + `"}}}`
	}
	for _, row := range []struct {
		name, want string
		setup      func(t *testing.T)
	}{
		{"no-repository-root", "repository root not found", func(t *testing.T) { t.Chdir(t.TempDir()) }},
		{"unparseable-pins", "invalid character", func(t *testing.T) { fixtureRoot(t, "{not json", nil) }},
		{"no-module-metadata", "FAIL prepared SDK metadata", func(t *testing.T) { fixtureRoot(t, pins("v1.8.0"), nil) }},
		{"wrong-pinned-version", "wrong version or replacement", func(t *testing.T) {
			fixtureRoot(t, pins("v0.0.1"), map[string][]byte{"go.mod": goMod, "go.sum": goSum})
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.setup(t)
			directory, message, fatal := resolve(t)
			if !fatal || directory != "" || !strings.Contains(message, row.want) {
				t.Fatalf("FAIL %s: fatal=%t directory=%q message=%q", row.name, fatal, directory, message)
			}
		})
	}
}
