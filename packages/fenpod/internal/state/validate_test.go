package state

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func proWorkloadProject(t *testing.T, name string) string {
	t.Helper()
	root := repoRoot(t)
	for _, p := range []string{
		filepath.Join(root, "projects", name),
		filepath.Join(root, "packages", "fenpod", "pro", "workloads", "projects", name),
	} {
		if _, err := os.Stat(filepath.Join(p, "fenpod.toml")); err == nil {
			return p
		}
	}
	t.Skipf("Pro workload %s not present (Community stub only)", name)
	return ""
}

func TestDefaultSchemaExists(t *testing.T) {
	p, err := DefaultSchemaPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDemoMinimalOK(t *testing.T) {
	demo := filepath.Join(repoRoot(t), "examples", "state", "demo-minimal-windows.json")
	ok, msg := ValidateDocument(demo)
	if !ok {
		t.Fatal(msg)
	}
}

func TestValidateInvalidSchemaVersion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(p, []byte(`{"schema_version": "0.9", "metadata": {"name": "x", "id": "y"}, "runtime": {"hypervisor": "qemu"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ok, msg := ValidateDocument(p)
	if ok {
		t.Fatal("expected failure")
	}
	if !strings.Contains(msg, "Schema validation failed") {
		t.Fatalf("msg=%s", msg)
	}
}

func TestValidateSumexTardocYAML(t *testing.T) {
	y := filepath.Join(proWorkloadProject(t, "sumex-tardoc-reference"), "state", "target.yaml")
	ok, msg := ValidateDocument(y)
	if !ok {
		t.Fatal(msg)
	}
}

func TestPlanStubIncludesPhaseIDs(t *testing.T) {
	demo := filepath.Join(repoRoot(t), "examples", "state", "demo-minimal-windows.json")
	ok, msg, plan := PlanStub(demo, true)
	if !ok || msg != "OK" {
		t.Fatalf("ok=%v msg=%s", ok, msg)
	}
	phases, _ := plan["phases"].([]any)
	if len(phases) != 1 || phases[0] != "verify" {
		t.Fatalf("phases=%v", plan["phases"])
	}
	if _, ok := plan["runtime_probe"]; ok {
		t.Fatal("runtime_probe should be absent")
	}
	cp, _ := plan["convergence_preview"].(map[string]any)
	if cp["version"] != 1 && cp["version"] != int(1) && cp["version"] != float64(1) {
		t.Fatalf("preview %+v", cp)
	}
	plist, _ := cp["phases"].([]any)
	first, _ := plist[0].(map[string]any)
	if first["id"] != "verify" || first["status"] != "noop" {
		t.Fatalf("%+v", first)
	}
}

func TestPlanStubResolvesSumexBundleWithProjectCatalogMerge(t *testing.T) {
	ws := proWorkloadProject(t, "sumex-validators-full")
	proj, err := project.LoadForCLI(ws)
	if err != nil {
		t.Fatal(err)
	}
	ok, msg, plan := PlanStubWithMerge(proj.StateFile, true, proj.CatalogMergePaths)
	if !ok {
		t.Fatal(msg)
	}
	resolution, _ := plan["catalog_resolution"].(map[string]any)
	packages, _ := resolution["packages"].([]any)
	ids := map[string]struct{}{}
	for _, row := range packages {
		m, _ := row.(map[string]any)
		if m["role"] == "workload" && m["error"] != nil {
			t.Fatalf("workload error %v", m["error"])
		}
		if id, ok := m["package_id"].(string); ok {
			ids[id] = struct{}{}
		}
	}
	if _, ok := ids["sumex-rest-run-services"]; !ok {
		t.Fatalf("ids=%v", ids)
	}
	if _, ok := ids["sumex-rest-install-services"]; ok {
		t.Fatal("deprecated install package should not be in plan")
	}
}

func TestPlanStubProbeRuntime(t *testing.T) {
	demo := filepath.Join(repoRoot(t), "examples", "state", "demo-minimal-windows.json")
	ok, msg, plan := Plan(demo, PlanOptions{ResolveCatalog: true, ProbeRuntime: true})
	if !ok {
		t.Fatal(msg)
	}
	rp, _ := plan["runtime_probe"].(map[string]any)
	if rp["hypervisor"] != "qemu" {
		t.Fatalf("%+v", rp)
	}
	if _, ok := rp["qemu_on_path"]; !ok {
		t.Fatalf("missing qemu_on_path %+v", rp)
	}
}
