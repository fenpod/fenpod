package catalog

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

// A cached copy of a source that requires a signature is used only when it
// verifies against its cached sidecar. A copy cached unsigned (for example by
// an older version) is skipped, not trusted.
func TestCachedSourceMustVerifyWhenSignatureRequired(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := t.TempDir()
	t.Setenv("FENPOD_CONFIG_DIR", cfg)
	t.Setenv("FENPOD_REQUIRE_SIGNED_CATALOG", "")
	kb, _ := json.Marshal(map[string]any{"version": 1, "keys": []any{map[string]any{
		"id": "k1", "algorithm": "ed25519", "public_key": base64.StdEncoding.EncodeToString(pub),
	}}})
	if err := os.WriteFile(filepath.Join(cfg, "trusted-keys.json"), kb, 0o644); err != nil {
		t.Fatal(err)
	}
	cat := []byte(`{"version":1,"packages":{"demo":{"display_name":"Demo","provider":"winget","versions":{"latest":{}}}},"windows_images":{},"host_tools":{}}`)
	sidecar, err := trust.SignCatalogBytesForTest(cat, "k1", base64.StdEncoding.EncodeToString(priv.Seed()))
	if err != nil {
		t.Fatal(err)
	}
	goodSig, _ := json.Marshal(sidecar)
	altered := []byte(`{"version":1,"packages":{"evil":{"display_name":"E","provider":"winget","versions":{"latest":{}}}},"windows_images":{},"host_tools":{}}`)

	cases := []struct {
		name     string
		cached   []byte
		sig      []byte
		require  bool
		wantUsed bool
	}{
		{"signed cache is used", cat, goodSig, true, true},
		{"unsigned cache is skipped", cat, nil, true, false},
		{"altered cache is skipped", altered, goodSig, true, false},
		{"no requirement keeps old behaviour", cat, nil, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			src := Source{Name: "official", URL: "https://example.invalid/fenpod-catalog.json", Enabled: true, RequireSignature: tc.require}
			cache := SourceCachePath(repo, src.Name)
			if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cache, tc.cached, 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.sig != nil {
				if err := os.WriteFile(SourceSignatureCachePath(repo, src.Name), tc.sig, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			merged, err := LoadCatalogFromSources(SourcesRegistry{Sources: []Source{src}}, repo, "", LoadFromSourcesOptions{PreferCache: true})
			used := err == nil && merged != nil
			if used != tc.wantUsed {
				t.Fatalf("used=%v (err %v) want %v", used, err, tc.wantUsed)
			}

			// Same rule with remote fetches switched off.
			t.Setenv("FENPOD_SKIP_REMOTE_CATALOG", "1")
			_, ferr := FetchSourceToCache(src, repo, "")
			t.Setenv("FENPOD_SKIP_REMOTE_CATALOG", "")
			if (ferr == nil) != tc.wantUsed {
				t.Fatalf("skip-remote: err=%v want used=%v", ferr, tc.wantUsed)
			}
		})
	}
}
