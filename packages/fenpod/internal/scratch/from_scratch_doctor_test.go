package scratch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestRunFromScratchDoctorChecks(t *testing.T) {
	vmDir := t.TempDir()
	meta := map[string]any{"version": 1, "source": "test"}
	raw, _ := json.Marshal(meta)
	if err := os.WriteFile(filepath.Join(vmDir, "win11-arm64.iso.meta.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws}
	fs := RunFromScratchDoctorChecks(FromScratchDoctorOptions{Project: proj, VMDir: vmDir})
	if fs["iso_meta"] == nil {
		t.Fatalf("%v", fs)
	}
	if fs["provisioning_iso"] == nil {
		t.Fatal(fs)
	}
	cp, _ := fs["guest_checkpoint"].(map[string]any)
	if cp == nil || cp["exists"] != false {
		t.Fatalf("%v", fs["guest_checkpoint"])
	}
	if _, ok := fs["disk_free_gb_harness_cache"]; !ok {
		t.Fatalf("expected disk_free_gb_harness_cache, got %v", fs)
	}
	if _, ok := fs["disk_free_gb_vm_dir"]; !ok {
		t.Fatalf("expected disk_free_gb_vm_dir, got %v", fs)
	}
	// warnings may include agent-not-built in CI without dist binary — ok
}

func TestExistingAncestorDir(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, ".cache", "fenpod")
	got := existingAncestorDir(missing)
	if got != root {
		t.Fatalf("got %q want %q", got, root)
	}
}
