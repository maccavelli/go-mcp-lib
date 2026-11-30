package fleet_test

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	core  = "github.com/maccavelli/go-mcp-lib"
	fleet = core + "/fleet"
)

// goList runs go list in dir without the network, as every gate does.
func goList(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	command := exec.Command("go", append([]string{"list"}, args...)...)
	command.Dir = dir
	command.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("FAIL go list %v in %s: %v: %s", args, dir, err, stderr.String())
	}
	return output
}

// coreRoot is the root module's directory: this module's parent.
func coreRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(root, "go.mod")); err != nil || !bytes.HasPrefix(body, []byte("module "+core+"\n")) {
		t.Fatalf("FAIL root module not found above fleet: %v", err)
	}
	return root
}

// FA16 option A: the root module's import graph, tests included, never
// contains a fleet package, and its go.mod never requires the fleet module.
func TestCoreClosureExcludesFleet(t *testing.T) {
	root := coreRoot(t)
	output := goList(t, root, "-deps", "-test", "-json=ImportPath,Module", "./...")
	decoder := jsontext.NewDecoder(bytes.NewReader(output))
	packages := 0
	for {
		var entry struct {
			ImportPath string
			Module     *struct{ Path string }
		}
		if err := json.UnmarshalDecode(decoder, &entry); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatal(err)
		}
		packages++
		path := strings.TrimSuffix(strings.Fields(entry.ImportPath + " ")[0], ".test")
		if path == fleet || strings.HasPrefix(path, fleet+"/") || (entry.Module != nil && entry.Module.Path == fleet) {
			t.Errorf("FAIL core closure contains fleet package %s", entry.ImportPath)
		}
	}
	if packages < 50 {
		t.Fatalf("FAIL implausible core closure of %d packages", packages)
	}
	modules := goList(t, root, "-m", "all")
	scanner := bufio.NewScanner(bytes.NewReader(modules))
	for scanner.Scan() {
		if fields := strings.Fields(scanner.Text()); len(fields) > 0 && fields[0] == fleet {
			t.Errorf("FAIL root module graph requires %s", scanner.Text())
		}
	}
}

// The fleet module builds against the root module in place and names the
// root requirement a consumer of a fleet tag resolves.
func TestFleetModuleRequiresRoot(t *testing.T) {
	output := goList(t, ".", "-m", "-json=Path,Version,Replace", core)
	var entry struct {
		Path, Version string
		Replace       *struct{ Path string }
	}
	if err := json.Unmarshal(output, &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Path != core || !strings.HasPrefix(entry.Version, "v0.") || entry.Replace == nil || entry.Replace.Path != "../" {
		t.Errorf("FAIL root requirement %+v", entry)
	}
}
