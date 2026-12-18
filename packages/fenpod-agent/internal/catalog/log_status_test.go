package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseCatalogLogStatus(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "plan.log")
	content := `catalog plan loaded (2 step(s), version 1)
=== step 1/2 git (winget) ===
git finished (ok)
=== step 2/2 vc-redist-x64 (exe) ===
skip vc-redist-x64 (runtime present)
`
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	st := LogStepStatuses(logPath)
	if st["git"] != "installed" {
		t.Fatalf("git=%q", st["git"])
	}
	if st["vc-redist-x64"] != "skipped" {
		t.Fatalf("vc=%q", st["vc-redist-x64"])
	}
}

func TestParseCatalogLogStatusFailed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "plan.log")
	content := "=== step 1/1 bad (exe) ===\nERROR bad: artifact not found\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	st := LogStepStatuses(logPath)
	if st["bad"] != "failed" {
		t.Fatalf("bad=%q", st["bad"])
	}
}
