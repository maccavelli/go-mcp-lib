package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// captureStdout redirects os.Stdout/os.Stderr to pipes for the duration of f.
func captureOutput(t *testing.T, f func()) (string, string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = wOut, wErr
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()
	f()
	if err := wOut.Close(); err != nil {
		t.Fatal(err)
	}
	if err := wErr.Close(); err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(rOut)
	bErr, _ := io.ReadAll(rErr)
	return string(out), string(bErr)
}

func TestHelpAndUsageErrorsRenderUsage(t *testing.T) {
	out, stderr := captureOutput(t, func() {
		if code := runCLI(context.Background(), nil); code != exitUsage {
			t.Errorf("no args: got %d, want %d", code, exitUsage)
		}
	})
	if !strings.Contains(stderr, "usage: mcpgen") {
		t.Errorf("missing usage on stderr: %q", stderr)
	}
	if out != "" {
		t.Errorf("usage went to stdout: %q", out)
	}
}

func TestHelpVariantsExitZero(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		out, _ := captureOutput(t, func() {
			if code := runCLI(context.Background(), args); code != exitOK {
				t.Errorf("%v: exit %d, want %d", args, code, exitOK)
			}
		})
		if !strings.Contains(out, "commands:") {
			t.Errorf("%v: missing help text on stdout", args)
		}
	}
}

func TestUnknownCommandExitsUsage(t *testing.T) {
	out, stderr := captureOutput(t, func() {
		if code := runCLI(context.Background(), []string{"bogus-command"}); code != exitUsage {
			t.Errorf("exit %d, want %d", code, exitUsage)
		}
	})
	if out != "" {
		t.Errorf("unknown command printed to stdout: %q", out)
	}
	if !strings.Contains(stderr, `unknown command "bogus-command"`) {
		t.Errorf("stderr missing diagnostic: %q", stderr)
	}
}

func TestExitErrorsReportTheirMessages(t *testing.T) {
	if (&helpExit{}).Error() != "help" || (&usageExit{}).Error() != "usage" {
		t.Fatal("exit error strings drifted")
	}
}

func TestCommandResultsMapToExitCodes(t *testing.T) {
	saved := commands["probe-ok"]
	commands["probe-ok"] = func(args []string, p *printer) error { return nil }
	defer func() {
		if saved == nil {
			delete(commands, "probe-ok")
		} else {
			commands["probe-ok"] = saved
		}
	}()
	if code := runCLI(context.Background(), []string{"probe-ok"}); code != exitOK {
		t.Errorf("clean command: exit %d, want %d", code, exitOK)
	}

	commands["probe-ok"] = func(args []string, p *printer) error { return &usageExit{} }
	if code := runCLI(context.Background(), []string{"probe-ok"}); code != exitUsage {
		t.Errorf("usage error: exit %d, want %d", code, exitUsage)
	}

	commands["probe-ok"] = func(args []string, p *printer) error { return errHelp }
	if code := runCLI(context.Background(), []string{"probe-ok"}); code != exitOK {
		t.Errorf("errHelp: exit %d, want %d", code, exitOK)
	}

	commands["probe-ok"] = func(args []string, p *printer) error { return errors.New("boom") }
	if code := runCLI(context.Background(), []string{"probe-ok"}); code != exitFail {
		t.Errorf("failure: exit %d, want %d", code, exitFail)
	}
}

func TestFailedJSONCommandPrintsFailedEnvelope(t *testing.T) {
	saved := commands["probe-fail"]
	commands["probe-fail"] = func(args []string, p *printer) error { return errors.New("kaputt") }
	defer func() {
		if saved == nil {
			delete(commands, "probe-fail")
		} else {
			commands["probe-fail"] = saved
		}
	}()
	out := newPrinter("json")
	out.ctx = context.Background()
	var exitCode int
	captured, _ := captureOutput(t, func() {
		exitCode = runCLIPrinter(context.Background(), []string{"probe-fail"}, out)
	})
	if exitCode != exitFail {
		t.Fatalf("exit %d, want %d", exitCode, exitFail)
	}
	decoder := json.NewDecoder(strings.NewReader(captured))
	var envelope result
	if err := decoder.Decode(&envelope); err != nil {
		t.Fatalf("stdout is not a JSON envelope: %v (%q)", err, captured)
	}
	if envelope.Command != "probe-fail" || envelope.Status != "failed" || envelope.Version != resultVersion {
		t.Errorf("envelope = %+v", envelope)
	}
	data, ok := envelope.Data.(map[string]any)
	if !ok || data["error"] != "kaputt" {
		t.Errorf("envelope error payload = %v", envelope.Data)
	}
}

func TestEmitTextFormats(t *testing.T) {
	tests := []struct {
		name string
		data any
		want string
	}{
		{"map sorted", map[string]any{"b": 2, "a": 1}, "a: 1\nb: 2\n"},
		{"scalar", 42, "status: 42\n"},
		{"nil data", nil, "status\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			printer := newPrinter("text")
			out, _ := captureOutput(t, func() {
				if err := printer.emit("cmd", "status", test.data); err != nil {
					t.Fatal(err)
				}
			})
			if out != test.want {
				t.Errorf("got %q, want %q", out, test.want)
			}
		})
	}
}

func TestEmitJSONAndFormatSelection(t *testing.T) {
	printer := newPrinter("json")
	out, _ := captureOutput(t, func() {
		if err := printer.emit("cmd", "ok", map[string]any{"n": 1}); err != nil {
			t.Fatal(err)
		}
	})
	var envelope result
	if err := json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatalf("invalid JSON: %v (%q)", err, out)
	}
	if envelope.Status != "ok" {
		t.Errorf("envelope status = %q", envelope.Status)
	}
	if err := printer.selectFormat("yaml"); err == nil {
		t.Error("selectFormat accepted yaml")
	} else if _, ok := err.(*usageExit); !ok {
		t.Errorf("selectFormat returned %T, want *usageExit", err)
	}
	if err := printer.selectFormat("json"); err != nil || printer.format != "json" {
		t.Errorf("selectFormat(json) = %v, format %q", err, printer.format)
	}
	if p := newPrinter("bogus"); p.format != "text" {
		t.Errorf("newPrinter(bogus) format = %q, want text", p.format)
	}
}

func TestRequireNoPositional(t *testing.T) {
	fs := flagSet("probe")
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := requireNoPositional(fs); err != nil {
		t.Errorf("no positionals rejected: %v", err)
	}
	fs = flagSet("probe")
	if err := fs.Parse([]string{"stray"}); err != nil {
		t.Fatal(err)
	}
	if err := requireNoPositional(fs); err == nil {
		t.Fatal("stray positional accepted")
	} else if _, ok := err.(*usageExit); !ok {
		t.Errorf("stray positional error = %T, want *usageExit", err)
	}
}

func TestDiffChangesDataIncludesCompatibility(t *testing.T) {
	changed := diffChanges{From: "a.json", To: "b.json", Added: []string{"x"}, Semantic: nil}
	data := changed.data()
	for _, key := range []string{"from", "to", "added", "removed", "changed", "semantic", "compatibility"} {
		if _, ok := data[key]; !ok {
			t.Errorf("missing key %q in %v", key, data)
		}
	}
	if data["from"] != "a.json" || data["to"] != "b.json" {
		t.Errorf("endpoints = %v -> %v", data["from"], data["to"])
	}
}
