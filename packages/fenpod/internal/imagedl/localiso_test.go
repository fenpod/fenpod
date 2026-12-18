package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInferImageIDForISO(t *testing.T) {
	if InferImageIDForISO("SERVER_EVAL_x64FRE_en-us.iso") != "ws2022-eval-x64" {
		t.Fatal("server")
	}
	if InferImageIDForISO("Win11_25H2_English_Arm64_v2.iso") != "win11-client-arm64" {
		t.Fatal("arm64")
	}
	if InferImageIDForISO("Win11_25H2_English_x64.iso") != "win11-client-x64" {
		t.Fatal("x64")
	}
}

func TestSyncAndUseLocalISO(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	drop := filepath.Join(vm, "iso-drop")
	_ = os.MkdirAll(drop, 0o755)
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	iso := filepath.Join(drop, "Win11_25H2_English_Arm64_v2.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	listing, err := SyncLocalISOCatalog()
	if err != nil || !listing.OK || len(listing.Installs) != 1 {
		t.Fatalf("%+v %v", listing, err)
	}
	if listing.Installs[0].ImageID != "win11-client-arm64" {
		t.Fatalf("%+v", listing.Installs[0])
	}
	path, err := UseLocalISO("win11-client-arm64", "Win11_25H2_English_Arm64_v2.iso")
	if err != nil || path == "" {
		t.Fatalf("%q %v", path, err)
	}
	sel, err := ResolveSelectedLocalISO("win11-client-arm64")
	if err != nil || sel != path {
		t.Fatalf("sel=%q path=%q err=%v", sel, path, err)
	}
}
