package prefetch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestRunNoSpecs(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vm, 0o755)
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	_ = os.WriteFile(filepath.Join(vm, "fenpod-catalog.json"), []byte(`{"version":1,"packages":{},"windows_images":{},"host_tools":{}}`), 0o644)
	t.Setenv("FENPOD_HARNESS_ROOT", harness)
	t.Setenv("FENPOD_CONFIG_DIR", t.TempDir())
	t.Setenv("FENPOD_SKIP_REMOTE_CATALOG", "1")
	t.Setenv("FENPOD_PREFETCH_HOST_MIRROR", "0")

	statePath := filepath.Join(harness, "target.yaml")
	if err := os.WriteFile(statePath, []byte("dependencies: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Run(Options{HarnessRoot: harness, StatePath: statePath})
	if !res.OK || res.Message != "no install specs" {
		t.Fatalf("%+v", res)
	}
}

func TestStartBackgroundIdempotent(t *testing.T) {
	t.Setenv("FENPOD_PREFETCH_HOST_CATALOG", "0")
	t.Setenv("FENPOD_PREFETCH_HOST_MIRROR", "0")
	StartBackground(Options{})
	StartBackground(Options{})
	Join(0.1)
}

func TestResolveStatePathPrefersProjectStateFile(t *testing.T) {
	ws := t.TempDir()
	stateDir := filepath.Join(ws, "state")
	_ = os.MkdirAll(stateDir, 0o755)
	billing := filepath.Join(stateDir, "billing-dev.yaml")
	target := filepath.Join(stateDir, "target.yaml")
	_ = os.WriteFile(billing, []byte("schema_version: \"1.0\"\n"), 0o644)
	_ = os.WriteFile(target, []byte("schema_version: \"1.0\"\n"), 0o644)
	proj := &project.Project{WorkspaceRoot: ws, StateFile: "state/billing-dev.yaml"}
	got := ResolveStatePath(proj, "")
	if got != billing {
		// ResolveStatePath may return abs path
		if filepath.Base(got) != "billing-dev.yaml" {
			t.Fatalf("got %q want billing-dev.yaml", got)
		}
	}
}
