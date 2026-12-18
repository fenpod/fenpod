package apply

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

func TestHostConvergeDryRun(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
	cat, err := catalog.ReadFile(filepath.Join(root, "packages", "windows-vm", "fenpod-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		"schema_version": "1.0",
		"windows": map[string]any{
			"install": map[string]any{"image": "win11pro", "source": "iso"},
		},
		"install": []any{"git:latest", "vc-redist-x64:latest"},
	}
	res := HostConverge(HostConvergeOptions{Doc: doc, Catalog: cat, Repo: t.TempDir(), DryRun: true})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if res.Status != "host_ok_guest_pending" {
		t.Fatalf("status=%s", res.Status)
	}
	kinds := map[string]bool{}
	for _, s := range res.HostSteps {
		if k, ok := s["kind"].(string); ok {
			kinds[k] = true
		}
		if s["package_id"] == "vc-redist-x64" && s["status"] != "planned" {
			t.Fatalf("%+v", s)
		}
	}
	if !kinds["download_windows_iso"] {
		t.Fatalf("missing iso step: %+v", res.HostSteps)
	}
	if len(res.PendingGuest) == 0 {
		t.Fatal("expected git pending_guest")
	}
}
