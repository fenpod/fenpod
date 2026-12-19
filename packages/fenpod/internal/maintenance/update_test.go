package maintenance

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

const (
	testCatalog       = `{"version":1,"packages":{}}`
	testImageManifest = `{"version":1,"images":[]}`
)

// publisher serves manifests and whatever signature files it was given.
type publisher struct {
	files map[string]string
}

func (p *publisher) start(t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := p.files[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	orig := HTTPClient
	HTTPClient = ts.Client()
	t.Cleanup(func() { HTTPClient = orig })
	return ts.URL
}

// trustTestKey makes a signing key, trusts it for this test, and returns a
// function that signs a manifest with it.
func trustTestKey(t *testing.T) (sign func(manifest string) string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg := t.TempDir()
	t.Setenv("FENPOD_CONFIG_DIR", cfg)
	t.Setenv("FENPOD_REQUIRE_SIGNED_CATALOG", "")
	store := trust.NewStore()
	store.Keys["test-key"] = trust.TrustedKey{
		ID: "test-key", Algorithm: "ed25519", PublicKeyB64: base64.StdEncoding.EncodeToString(pub),
	}
	if err := trust.SaveKeys(filepath.Join(cfg, "trusted-keys.json"), store); err != nil {
		t.Fatal(err)
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	return func(manifest string) string {
		sidecar, err := trust.SignCatalogBytesForTest([]byte(manifest), "test-key", seed)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(sidecar)
		return string(raw)
	}
}

func TestUpdateManifestsVerifiesSignatures(t *testing.T) {
	sign := trustTestKey(t)
	pub := &publisher{files: map[string]string{
		"/fenpod-catalog.json":     testCatalog,
		"/fenpod-catalog.json.sig": sign(testCatalog),
		"/image-manifest.json":     testImageManifest,
		"/image-manifest.json.sig": sign(testImageManifest),
	}}
	base := pub.start(t)
	cache := t.TempDir()
	res := UpdateManifests(UpdateOptions{
		CacheDir:    cache,
		CatalogURL:  base + "/fenpod-catalog.json",
		ManifestURL: base + "/image-manifest.json",
	})
	if !res.OK || res.CatalogSignedBy != "test-key" || res.ImageManifestSignedBy != "test-key" {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Message, "signatures verified") {
		t.Fatalf("message: %q", res.Message)
	}
	for _, name := range []string{"fenpod-catalog.json", "image-manifest.json"} {
		if _, err := os.Stat(filepath.Join(cache, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpdateManifestsRefusesAChangedFile(t *testing.T) {
	sign := trustTestKey(t)
	tampered := `{"version":1,"packages":{"evil":{"provider":"exe"}}}`
	pub := &publisher{files: map[string]string{
		"/fenpod-catalog.json":     tampered,
		"/fenpod-catalog.json.sig": sign(testCatalog), // signature of the real one
	}}
	base := pub.start(t)
	cache := t.TempDir()
	previous := filepath.Join(cache, "fenpod-catalog.json")
	if err := os.WriteFile(previous, []byte(testCatalog), 0o644); err != nil {
		t.Fatal(err)
	}
	res := UpdateManifests(UpdateOptions{CacheDir: cache, CatalogOnly: true, CatalogURL: base + "/fenpod-catalog.json"})
	if res.OK || len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "signature check failed") {
		t.Fatalf("a changed catalog must be refused: %+v", res)
	}
	if raw, _ := os.ReadFile(previous); string(raw) != testCatalog {
		t.Fatalf("the catalog already on disk must be untouched, got %s", raw)
	}
	if _, err := os.Stat(previous + ".partial"); err == nil {
		t.Fatal("no partial file may be left behind")
	}
}

func TestUpdateManifestsUnsignedFiles(t *testing.T) {
	trustTestKey(t)
	pub := &publisher{files: map[string]string{
		"/fenpod-catalog.json": testCatalog,
		"/image-manifest.json": testImageManifest,
	}}
	base := pub.start(t)

	// From an address the user chose: accepted, and reported as not signed.
	cache := t.TempDir()
	res := UpdateManifests(UpdateOptions{
		CacheDir:    cache,
		CatalogURL:  base + "/fenpod-catalog.json",
		ManifestURL: base + "/image-manifest.json",
	})
	if !res.OK || res.CatalogSignedBy != "" || !strings.Contains(res.Message, "not signed: catalog, image-manifest") {
		t.Fatalf("%+v", res)
	}

	// With FENPOD_REQUIRE_SIGNED_CATALOG: refused.
	t.Setenv("FENPOD_REQUIRE_SIGNED_CATALOG", "1")
	strict := t.TempDir()
	res = UpdateManifests(UpdateOptions{CacheDir: strict, CatalogOnly: true, CatalogURL: base + "/fenpod-catalog.json"})
	if res.OK {
		t.Fatalf("an unsigned catalog must be refused when signatures are required: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(strict, "fenpod-catalog.json")); err == nil {
		t.Fatal("a refused catalog must not be written")
	}
}

func TestOfficialFilesMustBeSigned(t *testing.T) {
	trustTestKey(t)
	// Fenpod's own addresses, answered by a server that has no signature files.
	orig := HTTPClient
	HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, status := "", http.StatusNotFound
		switch r.URL.String() {
		case DefaultCatalogURL:
			body, status = testCatalog, http.StatusOK
		case DefaultImageManifestURL:
			body, status = testImageManifest, http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	t.Cleanup(func() { HTTPClient = orig })
	t.Setenv("FENPOD_CATALOG_URL", "")
	t.Setenv("FENPOD_IMAGE_MANIFEST_URL", "")
	cache := t.TempDir()
	res := UpdateManifests(UpdateOptions{CacheDir: cache})
	if res.OK || len(res.Errors) != 2 {
		t.Fatalf("unsigned official files must be refused: %+v", res)
	}
	entries, _ := os.ReadDir(cache)
	if len(entries) != 0 {
		t.Fatalf("nothing may be written, found %d files", len(entries))
	}
}

func TestUpdateManifestsRejectsWrongShape(t *testing.T) {
	trustTestKey(t)
	pub := &publisher{files: map[string]string{
		"/fenpod-catalog.json": `{"version":1,"packages":[]}`,
		"/image-manifest.json": `<html>not found</html>`,
	}}
	base := pub.start(t)
	res := UpdateManifests(UpdateOptions{
		CacheDir:    t.TempDir(),
		CatalogURL:  base + "/fenpod-catalog.json",
		ManifestURL: base + "/image-manifest.json",
	})
	if res.OK || len(res.Errors) != 2 {
		t.Fatalf("%+v", res)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpgradeCLI(t *testing.T) {
	res := UpgradeCLI(true)
	if !res.OK || res.Mode != "source" {
		t.Fatalf("%+v", res)
	}
}
