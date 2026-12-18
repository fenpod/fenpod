package maintenance

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateManifests(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fenpod-catalog.json":
			_, _ = w.Write([]byte(`{"version":1,"packages":[]}`))
		case "/image-manifest.json":
			_, _ = w.Write([]byte(`{"version":1,"images":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	orig := HTTPClient
	HTTPClient = ts.Client()
	t.Cleanup(func() { HTTPClient = orig })

	cache := t.TempDir()
	res := UpdateManifests(UpdateOptions{
		CacheDir:    cache,
		CatalogURL:  ts.URL + "/fenpod-catalog.json",
		ManifestURL: ts.URL + "/image-manifest.json",
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(filepath.Join(cache, "fenpod-catalog.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "image-manifest.json")); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeCLI(t *testing.T) {
	res := UpgradeCLI(true)
	if !res.OK || res.Mode != "source" {
		t.Fatalf("%+v", res)
	}
}
