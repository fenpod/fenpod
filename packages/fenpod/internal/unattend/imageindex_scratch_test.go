package unattend

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWimScratchBaseAvoidsTmp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FENPOD_SCRATCH_DIR", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("HOME", home)
	got := wimScratchBase()
	// Linux: $XDG_CACHE_HOME; macOS: ~/Library/Caches. Both live under HOME here.
	if !strings.HasPrefix(got, home) || !strings.HasSuffix(got, filepath.Join("fenpod", "scratch")) {
		t.Fatalf("wimScratchBase() = %q, want <user cache>/fenpod/scratch under %q", got, home)
	}
	t.Setenv("FENPOD_SCRATCH_DIR", "/data/scratch")
	if got := wimScratchBase(); got != "/data/scratch" {
		t.Fatalf("override ignored: %q", got)
	}
}
