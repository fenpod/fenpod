package tasks

import "testing"

func TestGuestURLCatalogNeedsPowerShell_discover(t *testing.T) {
	raw := []byte(`{
		"version": 1,
		"items": [
			{"id": "tardoc", "discover": {"overview_url": "https://example.com/tardoc"}, "install_only": true}
		]
	}`)
	need, err := guestURLCatalogNeedsPowerShell(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !need {
		t.Fatal("expected discover manifest to require PowerShell")
	}
}

func TestGuestURLCatalogNeedsPowerShell_directURL(t *testing.T) {
	raw := []byte(`{
		"version": 1,
		"items": [
			{"id": "vc", "url": "https://example.com/vc.exe", "installer": "exe"}
		]
	}`)
	need, err := guestURLCatalogNeedsPowerShell(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if need {
		t.Fatal("expected direct-url manifest to use native agent path")
	}
}
