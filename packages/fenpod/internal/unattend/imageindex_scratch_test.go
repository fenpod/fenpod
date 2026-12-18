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
	if !strings.HasPrefix(got, filepath.Join(home, "cache")) {
		t.Fatalf("wimScratchBase() = %q, want under XDG_CACHE_HOME", got)
	}
	t.Setenv("FENPOD_SCRATCH_DIR", "/data/scratch")
	if got := wimScratchBase(); got != "/data/scratch" {
		t.Fatalf("override ignored: %q", got)
	}
}
