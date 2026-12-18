package imagedl

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureISODownloadedCacheHit(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	drop := filepath.Join(vm, "iso-drop")
	if err := os.MkdirAll(drop, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("iso-bytes")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	manifest := filepath.Join(vm, "image-manifest.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not download on cache hit at dest")
	}))
	t.Cleanup(srv.Close)
	HTTPClient = srv.Client()
	t.Cleanup(func() { HTTPClient = http.DefaultClient })

	body := `{"version":1,"images":[{"id":"demo-iso","url":"` + srv.URL + `/retail.iso","filename":"retail.iso","sha256":"` + digest + `"}]}`
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	plan, err := PrepareDownload("demo-iso", manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(plan.Dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan.Dest, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := EnsureISODownloaded(EnsureISOOptions{ImageID: "demo-iso", ManifestPath: manifest})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped || res.Path == "" {
		t.Fatalf("%+v", res)
	}
}
