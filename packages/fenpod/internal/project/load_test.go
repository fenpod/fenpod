package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	abs, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestLoadDevMinimal(t *testing.T) {
	root := repoRoot(t)
	proj, err := LoadForCLI(filepath.Join(root, "projects", "dev-minimal"))
	if err != nil {
		t.Fatal(err)
	}
	if !proj.DualRoot() {
		t.Fatal("expected dual_root")
	}
	wantHarness, _ := filepath.Abs(root)
	if proj.HarnessRoot != wantHarness {
		t.Fatalf("harness %s want %s", proj.HarnessRoot, wantHarness)
	}
}

func TestLoadE2EMonoFixture(t *testing.T) {
	root := repoRoot(t)
	ws, _ := filepath.Abs(filepath.Join("testdata", "e2e-mono"))
	_ = root
	proj, err := LoadForCLI(ws)
	if err != nil {
		t.Fatal(err)
	}
	if proj.DualRoot() {
		t.Fatal("expected single-share")
	}
	if proj.VMName != "FenpodE2eMono" {
		t.Fatalf("vm %s", proj.VMName)
	}
}

func TestLoadSumexValidatorsCatalogMerge(t *testing.T) {
	proj, err := LoadForCLI(proWorkloadProject(t, "sumex-validators-full"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(proj.WorkspaceRoot, "catalog.merge.json")
	if len(proj.CatalogMergePaths) != 1 || proj.CatalogMergePaths[0] != want {
		t.Fatalf("merge=%v want %s", proj.CatalogMergePaths, want)
	}
}

func TestCatalogMergeStringPath(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(harness, "catalog", "local.json")
	if err := os.MkdirAll(filepath.Dir(overlay), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, []byte(`{"version":1,"windows_images":{},"packages":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := "fenpod_schema = 1\n[harness]\nroot = \".\"\n[workspace]\nroot = \".\"\n" +
		"[shares]\nharness = \"x\"\nworkspace = \"x\"\n" +
		"[catalog]\nmerge = \"catalog/local.json\"\n"
	if err := os.WriteFile(filepath.Join(harness, "fenpod.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(harness, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.CatalogMergePaths) != 1 {
		t.Fatalf("%v", p.CatalogMergePaths)
	}
	got, _ := filepath.Abs(p.CatalogMergePaths[0])
	want, _ := filepath.Abs(overlay)
	if got != want {
		t.Fatalf("%s != %s", got, want)
	}
}

func TestProjectDependencyCycle(t *testing.T) {
	tmp := t.TempDir()
	harness := filepath.Join(tmp, "harness")
	vm := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(tmp, "a")
	b := filepath.Join(tmp, "b")
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		if err := os.MkdirAll(pair[0], 0o755); err != nil {
			t.Fatal(err)
		}
		body := "fenpod_schema = 1\n[harness]\nroot = \"" + harness + "\"\n" +
			"[workspace]\nroot = \".\"\n[shares]\nharness = \"fenpod\"\nworkspace = \"project\"\n" +
			"[[deploy.steps]]\nkind = \"dev-minimal\"\n" +
			"[dependencies]\nprojects = [\"" + pair[1] + "\"]\n"
		if err := os.WriteFile(filepath.Join(pair[0], "fenpod.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Load(a, "")
	if err == nil || !strings.Contains(err.Error(), "circular") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadProjectNetworkForwards(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := strings.Join([]string{
		"fenpod_schema = 1",
		"[harness]",
		`root = "."`,
		"[workspace]",
		`root = "."`,
		"[shares]",
		`harness = "fenpod"`,
		`workspace = "fenpod"`,
		"[[deploy.steps]]",
		`kind = "dev-minimal"`,
		"[network]",
		"include_standard = false",
		"[[network.forward]]",
		`name = "app-rest"`,
		"host_port = 34229",
		"guest_port = 34229",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(harness, "fenpod.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_ROOT", harness)
	p, err := Load(harness, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.NATForwards) != 1 || p.NATForwards[0].HostPort != 34229 {
		t.Fatalf("%+v", p.NATForwards)
	}
	if p.NetworkIncludeStandardNAT {
		t.Fatal("expected include_standard false")
	}
	if n := ResolveNATRules(p); len(n) != 1 {
		t.Fatalf("effective %v", n)
	}
}

func TestGuestRecipeMissingRecipe(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(vm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := "fenpod_schema = 1\n[harness]\nroot = \".\"\n[workspace]\nroot = \".\"\n[shares]\nharness = \"x\"\nworkspace = \"x\"\n[[deploy.steps]]\nkind = \"guest-recipe\"\n"
	if err := os.WriteFile(filepath.Join(harness, "fenpod.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(harness, "")
	if err == nil || !strings.Contains(err.Error(), "recipe") {
		t.Fatalf("got %v", err)
	}
}
