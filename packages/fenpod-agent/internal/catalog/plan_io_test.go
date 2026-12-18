package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPlanFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plan.json")
	raw := `{"version":1,"role":"initial","steps":[{"package_id":"pkg-a","provider":"exe"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := LoadPlanFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Version != 1 || len(plan.Steps) != 1 || plan.Steps[0].PackageID != "pkg-a" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestLoadPlanFileMissing(t *testing.T) {
	_, err := LoadPlanFile(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadPlanFileInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadPlanFile(path)
	if err == nil || !strings.Contains(err.Error(), "parse plan") {
		t.Fatalf("unexpected err: %v", err)
	}
}
