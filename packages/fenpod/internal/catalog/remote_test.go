package catalog

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

func TestFetchOffline(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vm, 0o755)
	cat := `{"version":1,"packages":{},"windows_images":{},"host_tools":{}}`
	local := filepath.Join(vm, "fenpod-catalog.json")
	if err := os.WriteFile(local, []byte(cat), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	cache := filepath.Join(t.TempDir(), "fenpod-catalog.json")
	res, err := Fetch(FetchOptions{Offline: true, HarnessRoot: harness, CachePath: cache})
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatal(err)
	}
}

func TestFetchRemoteWithSig(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	keyID := "test-remote-1"
	catalog := map[string]any{
		"version": 1, "packages": map[string]any{}, "windows_images": map[string]any{},
	}
	raw, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := trust.SignCatalogBytesForTest(raw, keyID, base64.StdEncoding.EncodeToString(priv.Seed()))
	if err != nil {
		t.Fatal(err)
	}
	sigRaw, err := json.Marshal(sidecar)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fenpod-catalog.json":
			_, _ = w.Write(raw)
		case "/fenpod-catalog.json.sig":
			_, _ = w.Write(sigRaw)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	orig := HTTPClient
	HTTPClient = ts.Client()
	t.Cleanup(func() { HTTPClient = orig })

	// Inject trusted key via user keys path
	cfg := t.TempDir()
	t.Setenv("FENPOD_CONFIG_DIR", cfg)
	keys := map[string]any{
		"version": 1,
		"keys": []any{
			map[string]any{
				"id": keyID, "algorithm": "ed25519",
				"public_key": base64.StdEncoding.EncodeToString(pub),
			},
		},
	}
	kb, _ := json.Marshal(keys)
	if err := os.WriteFile(filepath.Join(cfg, "trusted-keys.json"), kb, 0o644); err != nil {
		t.Fatal(err)
	}

	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vm, 0o755)
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	cache := filepath.Join(t.TempDir(), "fenpod-catalog.json")

	res, err := Fetch(FetchOptions{
		URL: ts.URL + "/fenpod-catalog.json", HarnessRoot: harness, CachePath: cache, RequireSig: true,
	})
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if res.SignatureKey != keyID {
		t.Fatalf("key=%q", res.SignatureKey)
	}
}
