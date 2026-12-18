package qemu

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnsureISONotHostMountedNoopOffDarwin(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("darwin uses hdiutil")
	}
	if err := EnsureISONotHostMounted("/tmp/win.iso"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureISONotHostMountedRejectsMountedPath(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin mounted-ISO guard")
	}
	iso := filepath.Join(t.TempDir(), "win.iso")
	orig := hdiutilInfo
	hdiutilInfo = func() (string, error) {
		abs, _ := filepath.Abs(iso)
		return "image: " + abs + "\n", nil
	}
	t.Cleanup(func() { hdiutilInfo = orig })
	err := EnsureISONotHostMounted(iso)
	if err == nil || !strings.Contains(err.Error(), "mounted in macOS") {
		t.Fatalf("%v", err)
	}
}

func TestEnsureISONotHostMountedAllowsUnmounted(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin mounted-ISO guard")
	}
	iso := filepath.Join(t.TempDir(), "win.iso")
	orig := hdiutilInfo
	hdiutilInfo = func() (string, error) { return "no images", nil }
	t.Cleanup(func() { hdiutilInfo = orig })
	if err := EnsureISONotHostMounted(iso); err != nil {
		t.Fatal(err)
	}
}
