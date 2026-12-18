package guest

import (
	"testing"
)

func TestCountGuestURLCatalogItemsInline(t *testing.T) {
	install := map[string]any{
		"items": []any{
			map[string]any{"id": "a", "url": "https://example.com/a.exe", "filename": "a.exe"},
			map[string]any{"id": "b", "url": "https://example.com/b.exe", "filename": "b.exe"},
		},
	}
	n, err := CountGuestURLCatalogItems(nil, install, t.TempDir(), "pkg")
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	d, err := GuestURLCatalogScriptTimeout(nil, install, t.TempDir(), "pkg")
	if err != nil {
		t.Fatal(err)
	}
	// 2*600 + 300 = 1500s default
	if d.Seconds() != 1500 {
		t.Fatalf("%v", d)
	}
	floored, err := GuestURLCatalogScriptTimeout(nil, map[string]any{
		"items":            install["items"],
		"timeout_seconds":  7200,
		"item_timeout_sec": 1200,
	}, t.TempDir(), "pkg")
	if err != nil {
		t.Fatal(err)
	}
	// max(2*1200+300, 7200) = 7200
	if floored.Seconds() != 7200 {
		t.Fatalf("%v", floored)
	}
}

func TestFilterGuestScriptPackages(t *testing.T) {
	// compile-time sanity via Filter on empty
	if got := FilterGuestScriptPackages(nil); len(got) != 0 {
		t.Fatal(got)
	}
}
