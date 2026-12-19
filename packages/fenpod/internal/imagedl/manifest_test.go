package imagedl

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

func TestListManifestImages(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "image-manifest.json")
	raw := `{
  "version": 1,
  "images": [
    {
      "id": "win11-client-arm64",
      "description": "Win11 ARM",
      "kind": "iso",
      "url": "https://example.test/win11.iso",
      "filename": "Win11_ARM64.iso",
      "qemu": {"guest_arch": "arm64", "supported_host_arch": ["arm64"]}
    },
    {
      "id": "ws2022-eval-x64",
      "filename": "SERVER_EVAL.iso",
      "url": "https://example.test/server.iso",
      "qemu": {"guest_arch": "amd64", "supported_host_arch": ["amd64"]}
    }
  ]
}`
	if err := os.WriteFile(manifest, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	isoDrop := filepath.Join(dir, "iso-drop")
	if err := os.MkdirAll(isoDrop, 0o755); err != nil {
		t.Fatal(err)
	}
	localISO := filepath.Join(isoDrop, "Win11_ARM64.iso")
	if err := os.WriteFile(localISO, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Point ListLocalISOs via HOME cache so we don't need harness root.
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache := filepath.Join(home, ".fenpod", "cache")
	_ = os.MkdirAll(cache, 0o755)
	_ = os.WriteFile(filepath.Join(cache, "Win11_ARM64.iso"), []byte("iso"), 0o644)

	listing, err := ListManifestImages(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !listing.OK || len(listing.Images) != 2 {
		t.Fatalf("%+v", listing)
	}
	var win11 *ManifestImage
	for i := range listing.Images {
		if listing.Images[i].ID == "win11-client-arm64" {
			win11 = &listing.Images[i]
		}
	}
	if win11 == nil || win11.URL == "" {
		t.Fatal("missing win11")
	}
	if len(win11.LocalMatches) == 0 {
		t.Fatalf("expected local match: %+v", win11)
	}
}

func TestResolveImage(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "image-manifest.json")
	raw := `{"version":1,"images":[{"id":"demo","url":"https://example.test/a.iso","filename":"a.iso","qemu":{"supported_host_arch":["arm64","amd64"]}}]}`
	if err := os.WriteFile(manifest, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ResolveImage("demo", manifest)
	if err != nil || !res.OK || res.URL == "" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := ResolveImage("missing", manifest); err == nil {
		t.Fatal("expected missing id error")
	}
}

// isolateLocalISORoots points HOME and the harness root at empty temp dirs.
// ListLocalISOs scans both; without this, tests see (and prune) the developer's real
// ISOs under ~/.fenpod and packages/windows-vm/{cache,iso-drop}.
func isolateLocalISORoots(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	harness := t.TempDir()
	windowsVM := filepath.Join(harness, paths.WindowsVMRelpath())
	if err := os.MkdirAll(windowsVM, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(windowsVM, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)
	return home
}

func TestPruneSupersededRepacked(t *testing.T) {
	home := isolateLocalISORoots(t)
	isolateLocalISORoots(t)
	cache := filepath.Join(home, ".fenpod", "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(cache, "fenpod-arm64-install-old.iso")
	neu := filepath.Join(cache, "fenpod-arm64-install-new.iso")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(neu, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, kept, err := PruneSupersededRepacked(false, cache)
	if err != nil {
		t.Fatal(err)
	}
	// Listing follows linked folders (on macOS the temp folder is under a link,
	// /var -> /private/var), so compare real paths.
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			return filepath.Join(r, filepath.Base(p))
		}
		return p
	}
	if real(kept) != real(neu) || len(removed) != 1 || real(removed[0]) != real(old) {
		t.Fatalf("kept=%s removed=%v", kept, removed)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old still present")
	}
}
