package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 0035 LI5: the root LICENSE and NOTICE stay in place. licenseSHA256 pins the Apache License 2.0 text (LI2);
// noticeEntries are the third-party sources LI3 lists, each with the paths NOTICE names for it.
const (
	licenseSHA256   = "c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4"
	noticeCopyright = "Copyright 2026 The go-mcp-lib authors."
)

var noticeEntries = []struct {
	name  string
	paths []string
}{
	{"MCP specification schema", []string{
		"schema/inputs/2026-07-28/schema.json",
		"protocol/schema.json",
		"schema/inputs/2026-07-28/LICENSE.notice",
	}},
	{"JSON-Schema-Test-Suite", []string{
		"internal/validation/testdata/draft2020-12/",
		"internal/validation/testdata/formats/",
	}},
	{"MCP conformance requirements", []string{
		"tools/fixtures/conformance-requirements-2026-07-28.yaml",
		"tools/fixtures/conformance-LICENSE",
	}},
}

// suiteLicenses are the licence texts NOTICE points at with "each directory's LICENSE".
var suiteLicenses = []string{
	"internal/validation/testdata/draft2020-12/LICENSE",
	"internal/validation/testdata/formats/LICENSE",
}

func TestLicenseAndNotice(t *testing.T) {
	root := ".."
	exists := func(name, path string) {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			t.Errorf("%s: path %s: %v", name, path, err)
		}
	}

	if license, err := os.ReadFile(filepath.Join(root, "LICENSE")); err != nil {
		t.Errorf("LICENSE: %v", err)
	} else if sum := sha256.Sum256(license); hex.EncodeToString(sum[:]) != licenseSHA256 {
		t.Errorf("LICENSE: SHA-256 %x, want %s", sum, licenseSHA256)
	}

	notice, err := os.ReadFile(filepath.Join(root, "NOTICE"))
	if err != nil {
		t.Errorf("NOTICE: %v", err)
	} else if !strings.Contains(string(notice), noticeCopyright) {
		t.Errorf("NOTICE: copyright line %q missing", noticeCopyright)
	}
	for _, entry := range noticeEntries {
		for _, path := range entry.paths {
			if err == nil && !strings.Contains(string(notice), path) {
				t.Errorf("NOTICE: entry %s: path %s not named", entry.name, path)
			}
			exists(entry.name, path)
		}
	}
	for _, path := range suiteLicenses {
		exists("JSON-Schema-Test-Suite licence", path)
	}
}
