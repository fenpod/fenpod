package imagedl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareDownloadSkipsMicrosoftWhenLocalSelected(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	drop := filepath.Join(vm, "iso-drop")
	if err := os.MkdirAll(drop, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(drop, "Win11_25H2_English_Arm64_v2.iso")
	if err := os.WriteFile(iso, []byte("local-iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(vm, "image-manifest.json")
	body := `{
  "version": 1,
  "images": [{
    "id": "win11-client-arm64",
    "url": "https://www.microsoft.com/software-download/windows11arm64",
    "filename": "win11-arm64-multi-edition.iso"
  }]
}`
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	if _, err := SyncLocalISOCatalog(); err != nil {
		t.Fatal(err)
	}
	if _, err := UseLocalISO("win11-client-arm64", "Win11_25H2_English_Arm64_v2.iso"); err != nil {
		t.Fatal(err)
	}

	plan, err := PrepareDownload("win11-client-arm64", manifest)
	if err != nil {
		t.Fatalf("PrepareDownload should not call Microsoft when local ISO selected: %v", err)
	}
	if plan.Strategy != "local_iso" {
		t.Fatalf("strategy=%q want local_iso", plan.Strategy)
	}
	if plan.LocalPath != iso {
		t.Fatalf("LocalPath=%q want %q", plan.LocalPath, iso)
	}
	if !strings.Contains(plan.Message, "local") {
		t.Fatalf("message=%q", plan.Message)
	}

	res, err := EnsureISODownloaded(EnsureISOOptions{
		ImageID: "win11-client-arm64", ManifestPath: manifest, SkipVerify: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped || res.Path != iso {
		t.Fatalf("%+v", res)
	}
}
