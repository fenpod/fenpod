package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
)

func TestStagingManifestRoundtrip(t *testing.T) {
	repo := t.TempDir()
	artifact := filepath.Join(repo, "vc_redist.x64.exe")
	if err := os.WriteFile(artifact, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := ResolvedPackage{
		Spec:      InstallSpec{Raw: "vc-redist-x64:latest", Name: "vc-redist-x64", Version: "latest"},
		PackageID: "vc-redist-x64", Provider: "exe", Version: "latest",
		Install: map[string]any{"filename": "vc_redist.x64.exe"},
	}
	path, err := WriteStagingManifest([]StagedPair{{Package: pkg, Path: artifact}}, repo)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "manifest.json" {
		t.Fatalf("%s", path)
	}
	rows := ReadStagingManifest(repo)
	if len(rows) != 1 || rows[0]["package_id"] != "vc-redist-x64" {
		t.Fatalf("%+v", rows)
	}
}

func TestDownloadArtifactsHTTP(t *testing.T) {
	payload := []byte("staged-exe-bytes")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)
	imagedl.HTTPClient = srv.Client()
	t.Cleanup(func() { imagedl.HTTPClient = http.DefaultClient })

	repo := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", filepath.Join(repo, "cache"))
	cat := map[string]any{
		"version":        1,
		"windows_images": map[string]any{},
		"packages": map[string]any{
			"demo-exe": map[string]any{
				"display_name": "Demo",
				"provider":     "exe",
				"versions": map[string]any{
					"latest": map[string]any{
						"url": srv.URL + "/demo.exe", "filename": "demo.exe",
						"sha256": digest, "content_length_bytes": len(payload),
					},
				},
				"default_version": "latest",
			},
		},
		"bundles": map[string]any{},
	}
	out, err := DownloadArtifacts(DownloadOptions{
		Repo: repo, Specs: []string{"demo-exe:latest"}, Catalog: cat,
		Platform: HostPlatformFromRaw("darwin", "arm64"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("%+v", out)
	}
	dest := StagedArtifactPath(ResolvedPackage{
		PackageID: "demo-exe", Version: "latest",
		Install: map[string]any{"filename": "demo.exe"},
	}, repo)
	raw, err := os.ReadFile(dest)
	if err != nil || string(raw) != string(payload) {
		t.Fatalf("staged %v %q", err, raw)
	}
	// cache hit
	out2, err := DownloadArtifacts(DownloadOptions{
		Repo: repo, Specs: []string{"demo-exe:latest"}, Catalog: cat,
		Platform: HostPlatformFromRaw("darwin", "arm64"),
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := out2["results"].([]ArtifactDownloadRow)
	if len(rows) != 1 || !rows[0].CacheHit {
		t.Fatalf("%+v", out2["results"])
	}
}

func TestDownloadArtifactsDryRunSkipsWinget(t *testing.T) {
	cat := loadSample(t)
	out, err := DownloadArtifacts(DownloadOptions{
		Repo: t.TempDir(), Specs: []string{"git:latest"}, Catalog: cat, DryRun: true,
		Platform: currentPlatform(),
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := out["results"].([]ArtifactDownloadRow)
	if len(rows) == 0 || !rows[0].Skipped {
		t.Fatalf("%+v", out["results"])
	}
}
