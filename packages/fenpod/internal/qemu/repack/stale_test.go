package repack

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveStaleRepackDirs(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "fenpod-iso-repack-123")
	fresh := filepath.Join(dir, "fenpod-iso-repack-456")
	other := filepath.Join(dir, "virtio-old")
	for _, d := range []string{old, fresh, other} {
		if err := os.MkdirAll(filepath.Join(d, "iso"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-48 * time.Hour)
	for _, d := range []string{old, other} {
		if err := os.Chtimes(d, past, past); err != nil {
			t.Fatal(err)
		}
	}
	removeStaleRepackDirs(dir, staleRepackAge)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale repack dir should be removed")
	}
	for _, d := range []string{fresh, other} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("%s should stay: %v", d, err)
		}
	}
}
