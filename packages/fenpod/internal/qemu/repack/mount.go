package repack

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// EnsureNotMounted fails on Darwin when the retail ISO is already mounted (Finder).
var EnsureNotMounted = func(isoPath string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	resolved, err := filepath.Abs(isoPath)
	if err != nil {
		resolved = isoPath
	}
	out, err := exec.Command("hdiutil", "info").Output()
	if err != nil {
		return nil
	}
	if strings.Contains(string(out), resolved) {
		return fmt.Errorf(
			"Windows ISO is mounted in macOS: %s\nEject it in Finder or run: hdiutil detach /Volumes/<volume>\nQEMU needs exclusive access — a mounted ISO often yields an empty UEFI map.",
			isoPath,
		)
	}
	return nil
}
