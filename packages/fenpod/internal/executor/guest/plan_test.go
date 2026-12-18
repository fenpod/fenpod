package guest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func pkg(pid, provider string) catalog.ResolvedPackage {
	install := map[string]any{}
	if provider == "winget" {
		install["winget_id"] = "X"
	}
	return catalog.ResolvedPackage{
		Spec:      catalog.InstallSpec{Raw: pid + ":latest", Name: pid, Version: "latest"},
		PackageID: pid, DisplayName: pid, Provider: provider, Version: "latest",
		Install: install, Target: "guest", HostProfileKey: "linux:amd64",
	}
}

func TestBuildGuestCatalogPlanDependencyOrder(t *testing.T) {
	packages := []catalog.ResolvedPackage{
		pkg("dotnet-sdk-8", "winget"),
		pkg("chocolatey", "choco_bootstrap"),
		pkg("vc-redist-x64", "exe"),
		pkg("git-choco", "choco"),
	}
	plan := BuildGuestCatalogPlan(packages, nil)
	steps, ok := plan["steps"].([]map[string]any)
	if !ok {
		t.Fatalf("%T", plan["steps"])
	}
	var providers []string
	for _, s := range steps {
		providers = append(providers, s["provider"].(string))
	}
	want := []string{"choco_bootstrap", "choco", "exe", "winget"}
	if len(providers) != len(want) {
		t.Fatalf("%v", providers)
	}
	for i := range want {
		if providers[i] != want[i] {
			t.Fatalf("%v", providers)
		}
	}
	sorted := SortGuestPackages(append(packages, pkg("scoop", "scoop_bootstrap"), pkg("git-scoop", "scoop")))
	got := make([]string, len(sorted))
	for i, p := range sorted {
		got[i] = p.Provider
	}
	wantAll := []string{"choco_bootstrap", "choco", "scoop_bootstrap", "scoop", "exe", "winget"}
	if len(got) != len(wantAll) {
		t.Fatalf("%v", got)
	}
	for i := range wantAll {
		if got[i] != wantAll[i] {
			t.Fatalf("%v", got)
		}
	}
}

func TestValidateGuestCatalogPlanRejectsManifestShape(t *testing.T) {
	err := ValidateGuestCatalogPlan(map[string]any{"version": 1, "artifacts": []any{}})
	if err == nil || err.Error() == "" {
		t.Fatal("expected error")
	}
	if got := err.Error(); got != "catalog plan looks like a staging manifest (artifacts), not install steps" {
		t.Fatalf("%q", got)
	}
}

func TestValidateGuestCatalogPlanAcceptsSteps(t *testing.T) {
	plan := BuildGuestCatalogPlan([]catalog.ResolvedPackage{pkg("git", "winget")}, nil)
	if err := ValidateGuestCatalogPlan(plan); err != nil {
		t.Fatal(err)
	}
}

func TestHostCatalogPlanPathUsesProjectFenpodDir(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "workspace")
	if err := os.Mkdir(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: filepath.Join(dir, "harness")}
	path := HostCatalogPlanPath(proj, proj.HarnessRoot)
	if path != filepath.Join(ws, ".fenpod", "guest-catalog-plan.json") {
		t.Fatalf("%s", path)
	}
}

func TestOmitSatisfiedVCRedistPackages(t *testing.T) {
	packages := []catalog.ResolvedPackage{
		pkg("vc-redist-x86", "exe"),
		pkg("vc-redist-x64", "exe"),
		pkg("dotnet-sdk-8", "winget"),
	}
	kept, omitted := OmitSatisfiedVCRedist(packages, map[string]bool{"vc-redist-x86": true})
	if len(omitted) != 1 || omitted[0] != "vc-redist-x86" {
		t.Fatalf("%v", omitted)
	}
	if len(kept) != 2 || kept[0].PackageID != "vc-redist-x64" || kept[1].Provider != "winget" {
		t.Fatalf("%+v", kept)
	}
}

func TestBuildGuestCatalogPlanArtifactPath(t *testing.T) {
	plan := BuildGuestCatalogPlan(
		[]catalog.ResolvedPackage{pkg("vc-redist-x64", "exe")},
		map[ArtifactKey]string{{"vc-redist-x64", "latest"}: `C:\ProgramData\fenpod\staging\vc.exe`},
	)
	steps := plan["steps"].([]map[string]any)
	if steps[0]["artifact_path"] != `C:\ProgramData\fenpod\staging\vc.exe` {
		t.Fatalf("%v", steps[0])
	}
}

func TestValidateGuestCatalogPlanEmptySteps(t *testing.T) {
	err := ValidateGuestCatalogPlan(map[string]any{"version": 1, "steps": []any{}})
	if err == nil {
		t.Fatal("expected error")
	}
}
