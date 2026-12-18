package catalog

import "testing"

func TestValidateGuestURLCatalogOK(t *testing.T) {
	doc := map[string]any{
		"version": float64(1),
		"items": []any{
			map[string]any{"url": "https://example.com/a.exe", "installer": "exe"},
		},
	}
	if errs := ValidateGuestURLCatalog(doc); len(errs) != 0 {
		t.Fatalf("%v", errs)
	}
}

func TestMaterializeGuestURLCatalogInline(t *testing.T) {
	harness := t.TempDir()
	install := map[string]any{
		"items": []any{
			map[string]any{"id": "a", "url": "https://example.com/a.exe", "installer": "exe"},
		},
	}
	host, guest, err := MaterializeGuestURLCatalogManifest(harness, "", install, "pkg/x")
	if err != nil {
		t.Fatal(err)
	}
	if guest == "" || host == "" {
		t.Fatal("empty paths")
	}
	if _, err := LoadGuestURLCatalogManifest(host); err != nil {
		t.Fatal(err)
	}
}

func TestValidateGuestURLCatalogRejectsBothURLAndDiscover(t *testing.T) {
	doc := map[string]any{
		"version": float64(1),
		"items": []any{
			map[string]any{
				"url":      "https://example.com/a.exe",
				"discover": map[string]any{"overview_url": "https://example.com/"},
			},
		},
	}
	errs := ValidateGuestURLCatalog(doc)
	if len(errs) == 0 {
		t.Fatal("expected error")
	}
}
