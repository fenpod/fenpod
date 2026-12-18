package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

// Unclassifiable ISOs in iso-drop used to make SyncLocalISOCatalog ↔ ListLocalISOCatalog
// recurse until stack overflow (CI wrote retail.iso via EnsureISODownloaded cache-hit test).
func TestUnclassifiedISODoesNotRecurse(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	drop := filepath.Join(vm, "iso-drop")
	if err := os.MkdirAll(drop, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(drop, "retail.iso"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	listing, err := SyncLocalISOCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if !listing.OK {
		t.Fatalf("%+v", listing)
	}
	if len(listing.Installs) != 0 {
		t.Fatalf("expected no classified installs, got %+v", listing.Installs)
	}

	listing2, err := ListLocalISOCatalog("demo-iso")
	if err != nil {
		t.Fatal(err)
	}
	if len(listing2.Installs) != 0 {
		t.Fatalf("%+v", listing2)
	}

	if _, err := ResolveSelectedLocalISO("demo-iso"); err == nil {
		t.Fatal("expected no local ISO for demo-iso")
	}
}
