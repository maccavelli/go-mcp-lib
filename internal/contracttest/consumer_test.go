// Package contracttest executes consumers in an independent module. Fixtures
// import only public library packages and never inherit a workspace.
package contracttest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPublicConsumer(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	module := "github.com/maccavelli/go-mcp-lib"
	text := strings.Replace(string(mod), "module "+module, "module example.invalid/consumer", 1)
	text += "\nrequire " + module + " v0.0.0\nreplace " + module + " => " + strconv.Quote(filepath.ToSlash(root)) + "\n"
	if err := os.WriteFile(filepath.Join(directory, "go.mod"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	for source, destination := range map[string]string{"go.sum": "go.sum", "internal/contracttest/testdata/consumer_test.go.txt": "consumer_test.go", "internal/contracttest/testdata/runtime_test.go.txt": "runtime_test.go"} {
		body, err := os.ReadFile(filepath.Join(root, source))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(destination, ".go") {
			if err := consumerImports(body); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(directory, destination), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	arguments := []string{"test", "-vet=off", "-count=1", "-timeout=90s", "-json"}
	cgo := "0"
	if consumerRace {
		arguments = append(arguments, "-race")
		cgo = "1"
	}
	arguments = append(arguments, ".")
	command := exec.Command("go", arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "CGO_ENABLED="+cgo, "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	vet := exec.Command("go", "vet", ".")
	vet.Dir, vet.Env = command.Dir, command.Env
	vet.Env = append([]string(nil), vet.Env...)
	for index, value := range vet.Env {
		if strings.HasPrefix(value, "CGO_ENABLED=") {
			vet.Env[index] = "CGO_ENABLED=0"
		}
	}
	if output, err := vet.CombinedOutput(); err != nil {
		t.Errorf("FAIL consumer standalone vet: %v\n%s", err, output)
	}
	output, commandErr := command.CombinedOutput()
	required := map[string]bool{"TestRepairA18LiveEnforcement": false, "TestRepairA19CanonicalRuntime": false, "TestRepairA20RuntimeContracts": false,
		"TestG23OwnedFulfillment": false, "TestG24InputDiscriminators": false, "TestG25BridgeRemovalBoundary": false}
	required["TestG23OwnedFulfillmentFailures"] = false
	for _, name := range []string{"TestR5MiddlewareOrder", "TestR5PromptInputGuards", "TestR5RuntimeEdges"} {
		required[name] = false
	}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var event struct{ Action, Test, Output string }
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Errorf("FAIL consumer malformed event: %s", scanner.Text())
			continue
		}
		if event.Action == "output" {
			t.Log(strings.TrimSpace(event.Output))
		}
		if event.Action == "pass" {
			if _, found := required[event.Test]; found {
				required[event.Test] = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Errorf("FAIL consumer log: %v", err)
	}
	for name, passed := range required {
		if !passed {
			t.Errorf("FAIL consumer acceptance group missing: %s", name)
		}
	}
	if commandErr != nil {
		t.Errorf("FAIL public consumer: %v\n%s", commandErr, output)
	}
}

func consumerImports(body []byte) error {
	file, err := parser.ParseFile(token.NewFileSet(), "consumer_test.go", body, parser.ImportsOnly)
	if err != nil {
		return fmt.Errorf("FAIL consumer imports: %w", err)
	}
	for _, item := range file.Imports {
		path, err := strconv.Unquote(item.Path.Value)
		if err != nil {
			return fmt.Errorf("FAIL consumer import path: %w", err)
		}
		if strings.Contains(path, ".") && path != "github.com/maccavelli/go-mcp-lib/mcp" && path != "github.com/maccavelli/go-mcp-lib/codec" && path != "github.com/maccavelli/go-mcp-lib/protocol" && path != "github.com/maccavelli/go-mcp-lib/transport" {
			return fmt.Errorf("FAIL forbidden consumer import: %s", path)
		}
	}
	return nil
}

func TestConsumerImportGuard(t *testing.T) {
	valid := []byte("package consumer\nimport _ \"github.com/maccavelli/go-mcp-lib/mcp\"\n")
	if err := consumerImports(valid); err != nil {
		t.Error(err)
	}
	broken := []byte("package consumer\nimport _ \"github.com/modelcontextprotocol/go-sdk/mcp\"\n")
	if err := consumerImports(broken); err == nil {
		t.Error("FAIL SDK consumer import accepted")
	} else {
		t.Log("CONTROL", err)
	}
}
