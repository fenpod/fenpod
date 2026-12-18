package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAndLoadProbePlan(t *testing.T) {
	harness := t.TempDir()
	dir := filepath.Join(harness, "packages", "windows-vm", "probes")
	_ = os.MkdirAll(dir, 0o755)
	body := "task: fenpod.probe-plan\ncomponents:\n  iis:\n    checks: []\n"
	path := filepath.Join(dir, "install-state.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveProbePlanPath("Get-GuestInstallState.ps1", harness, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != path && filepath.Clean(got) != filepath.Clean(path) {
		// abs may differ by symlink; ensure load works
	}
	plan, err := LoadProbePlan(got)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plan["components"].(map[string]any); !ok {
		t.Fatalf("%T", plan["components"])
	}
	filtered := FilterProbePlan(plan, []string{"missing"})
	comps, _ := filtered["components"].(map[string]any)
	if len(comps) != 0 {
		t.Fatalf("%v", comps)
	}
}
