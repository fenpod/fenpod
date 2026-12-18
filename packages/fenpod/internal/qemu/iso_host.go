package qemu

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var hdiutilInfo = func() (string, error) {
	out, err := exec.Command("hdiutil", "info").Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func EnsureISONotHostMounted(isoPath string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	resolved, err := filepath.Abs(isoPath)
	if err != nil {
		resolved = isoPath
	}
	info, err := hdiutilInfo()
	if err != nil {
		return nil
	}
	if strings.Contains(info, resolved) {
		return fmt.Errorf(
			"Windows ISO is mounted in macOS: %s\nEject it in Finder or run: hdiutil detach /Volumes/<volume>\nQEMU needs exclusive access — a mounted ISO often yields an empty UEFI map.",
			isoPath,
		)
	}
	return nil
}
