package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// TestGeneratedCodecsMatchManifest is 0028 K18's unit leg: every file generated-manifest.json lists, codecs.go
// included, hashes to the manifest's SHA-256, so a hand edit of a generated file fails here as well as in
// `mcpgen check`.
func TestGeneratedCodecsMatchManifest(t *testing.T) {
	raw, err := os.ReadFile("generated-manifest.json")
	if err != nil {
		t.Fatalf("FAIL read manifest: %v", err)
	}
	var manifest struct {
		Files  []string          `json:"files"`
		SHA256 map[string]string `json:"sha256"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("FAIL parse manifest: %v", err)
	}
	if len(manifest.Files) == 0 {
		t.Fatal("FAIL manifest lists no files")
	}
	listed := false
	for _, name := range manifest.Files {
		listed = listed || name == "codecs.go"
	}
	if !listed {
		t.Error("FAIL codecs.go is not listed in the manifest")
	}
	hashed := make([]string, 0, len(manifest.SHA256))
	for name := range manifest.SHA256 {
		hashed = append(hashed, name)
	}
	sort.Strings(hashed)
	sort.Strings(manifest.Files)
	if len(hashed) != len(manifest.Files) {
		t.Errorf("FAIL manifest lists %d files and hashes %d", len(manifest.Files), len(hashed))
	}
	for _, name := range manifest.Files {
		want, ok := manifest.SHA256[name]
		if !ok {
			t.Errorf("FAIL %s: listed without a SHA-256", name)
			continue
		}
		body, err := os.ReadFile(name)
		if err != nil {
			t.Errorf("FAIL %s: %v", name, err)
			continue
		}
		sum := sha256.Sum256(body)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("FAIL %s: SHA-256 %s differs from the manifest's %s", name, got, want)
		}
	}
}
