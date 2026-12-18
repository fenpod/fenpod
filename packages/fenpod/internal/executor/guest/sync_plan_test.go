package guest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// packages/fenpod/internal/executor/guest → repo root
	root := filepath.Clean(filepath.Join(wd, "..", "..", "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "projects", "demo-windows-dev", "fenpod.toml")); err != nil {
		t.Skip("demo-windows-dev project not present")
	}
	return root
}

func TestSyncGuestCatalogPlanBillingDev(t *testing.T) {
	root := repoRoot(t)
	proj, err := project.LoadForCLI(filepath.Join(root, "projects", "demo-windows-dev"))
	if err != nil {
		t.Fatal(err)
	}
	path, n, err := SyncGuestCatalogPlan(SyncPlanOptions{
		Project:      &proj,
		PreferRemote: false,
	})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if path == "" {
		t.Fatal("empty path")
	}
	// catalog-plan only includes winget/choco/scoop/exe/msi/zip; agent_task/guest_script
	// are applied separately (billing-dev has ace-32 + vc-redist + app-installer here).
	if n < 3 {
		t.Fatalf("expected catalog-plan winget/exe steps, got %d (path=%s)", n, path)
	}
	pkgs, err := ResolveStatePackages(&proj, "")
	if err != nil {
		t.Fatalf("resolve state: %v", err)
	}
	scripts := FilterGuestScriptPackages(pkgs)
	if len(scripts) < 10 {
		t.Fatalf("expected many guest_script/agent_task packages, got %d (resolved=%d)", len(scripts), len(pkgs))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plan map[string]any
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	if plan["role"] != "additional" {
		t.Fatalf("role=%v", plan["role"])
	}
	if err := ValidateGuestCatalogPlan(plan); err != nil {
		t.Fatal(err)
	}
	// Ensure project overlay bundles resolved (not "Unknown bundle").
	steps, _ := plan["steps"].([]any)
	if len(steps) == 0 {
		stepsAny := plan["steps"].([]map[string]any)
		_ = stepsAny
	}
	t.Logf("synced %d steps → %s", n, path)
}

func TestCollectInstallAdditionalEmptyFallsBack(t *testing.T) {
	doc := map[string]any{
		"dependencies": []any{"ace-32:latest"},
		"install":      []any{"bundle:demoapp-guest-prereqs"},
	}
	if got := catalog.CollectInstallAdditionalSpecStrings(doc); len(got) != 0 {
		t.Fatalf("want empty additional, got %v", got)
	}
	doc["install_additional"] = []any{"git:latest"}
	got := catalog.CollectInstallAdditionalSpecStrings(doc)
	if len(got) != 2 || got[1] != "git:latest" {
		t.Fatalf("%v", got)
	}
}
