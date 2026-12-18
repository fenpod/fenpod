package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInterpretPlanInstallLogOK(t *testing.T) {
	cases := []struct {
		text   string
		status string
	}{
		{"Catalog plan complete (3 steps)", "ok"},
		{"empty plan - nothing to install", "ok"},
		{"catalog plan loaded (0 step(s), version 1)\nEmpty plan - nothing to install", "ok"},
	}
	for _, c := range cases {
		out := InterpretPlanInstallLog(c.text)
		if out.Status != c.status {
			t.Fatalf("text=%q status=%q want %q", c.text, out.Status, c.status)
		}
	}
}

func TestInterpretPlanInstallLogDeferred(t *testing.T) {
	out := InterpretPlanInstallLog("Catalog plan done; reboot required before further installs\nexit 301")
	if out.Status != "deferred" {
		t.Fatalf("status=%q", out.Status)
	}
}

func TestInterpretPlanInstallLogFailed(t *testing.T) {
	out := InterpretPlanInstallLog("ERROR pkg-a: boom\ncatalog step(s) failed")
	if out.Status != "failed" {
		t.Fatalf("status=%q", out.Status)
	}
}

func TestPlanLogOutcomeFromFileMissing(t *testing.T) {
	out := PlanLogOutcomeFromFile(filepath.Join(t.TempDir(), "nope.log"))
	if out.Status != "missing" {
		t.Fatalf("status=%q", out.Status)
	}
}

func TestPlanLogOutcomeFromFileReadsDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.log")
	if err := os.WriteFile(path, []byte("Catalog plan complete (1 steps)"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := PlanLogOutcomeFromFile(path)
	if out.Status != "ok" {
		t.Fatalf("status=%q detail=%q", out.Status, out.Detail)
	}
}
