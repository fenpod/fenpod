package qemu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallMediaEjectedMarker(t *testing.T) {
	dir := t.TempDir()
	if InstallMediaEjected(dir) {
		t.Fatal("expected no marker")
	}
	path := InstallMediaEjectedMarkerPath(dir)
	if err := os.WriteFile(path, []byte("reason=test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !InstallMediaEjected(dir) {
		t.Fatal("expected marker")
	}
	if filepath.Base(path) != ".fenpod-install-media-ejected" {
		t.Fatalf("%s", path)
	}
}
