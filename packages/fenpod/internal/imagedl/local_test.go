package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListLocalISOsFindsFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache := filepath.Join(home, ".fenpod", "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(cache, "fenpod-arm64-install-demo.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ListLocalISOs()
	if !res.OK || len(res.ISOs) == 0 {
		t.Fatalf("%+v", res)
	}
	found := false
	for _, row := range res.ISOs {
		if row.Repacked && filepath.Base(row.Path) == "fenpod-arm64-install-demo.iso" {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", res.ISOs)
	}
}
