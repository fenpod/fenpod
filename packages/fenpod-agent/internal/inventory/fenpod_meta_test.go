package inventory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadJSONFileMissing(t *testing.T) {
	if readJSONFile(filepath.Join(t.TempDir(), "missing.json")) != nil {
		t.Fatal("expected nil")
	}
}

func TestIsoPackageIDsFromFile(t *testing.T) {
	// isoPackageIDs uses fixed paths; smoke-test parser via readJSONFile only.
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.json")
	if err := os.WriteFile(p, []byte(`{"package_ids":["a","b"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := readJSONFile(p)
	ids, _ := doc["package_ids"].([]any)
	if len(ids) != 2 {
		t.Fatalf("ids=%v", ids)
	}
	_ = strings.TrimSpace
}
