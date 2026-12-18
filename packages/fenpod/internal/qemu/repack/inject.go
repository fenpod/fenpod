package repack

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// CopyDriverTree copies viostor/ and NetKVM/ onto the ISO root.
func CopyDriverTree(driverTree, isoRoot string) error {
	for _, top := range []string{"viostor", "NetKVM"} {
		src := filepath.Join(driverTree, top)
		if st, err := os.Stat(src); err != nil || !st.IsDir() {
			continue
		}
		if err := copyTree(src, filepath.Join(isoRoot, top)); err != nil {
			return err
		}
	}
	marker := filepath.Join(isoRoot, ViostorInfRel())
	if !fileExists(marker) {
		return fmt.Errorf("repack missing viostor driver at %s — WinPE cannot see virtio disk", marker)
	}
	return nil
}

// CopyVirtioGuestTree places drivers under fenpod-qemu-virtio-guest/.
func CopyVirtioGuestTree(driverTree, isoRoot string) error {
	dest := filepath.Join(isoRoot, VirtioGuestDirName)
	return copyTree(driverTree, dest)
}

// CopyProvisioningStagingToISORoot merges provisioning payload onto the install USB root.
func CopyProvisioningStagingToISORoot(isoRoot, stagingDir string) error {
	markerName := env.ProvisioningMarker()
	st, err := os.Stat(stagingDir)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("provisioning staging not found: %s", stagingDir)
	}
	if !fileExists(filepath.Join(stagingDir, markerName)) {
		return fmt.Errorf("provisioning staging missing marker %q at %s", markerName, stagingDir)
	}
	entries, err := os.ReadDir(stagingDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		src := filepath.Join(stagingDir, e.Name())
		dst := filepath.Join(isoRoot, e.Name())
		if e.IsDir() {
			_ = os.RemoveAll(dst)
			if err := copyTree(src, dst); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

// EnsureDriverTreeFromVirtioISO extracts viostor/NetKVM for the host arch into treeRoot.
func EnsureDriverTreeFromVirtioISO(virtioISO, treeRoot string) (string, error) {
	if !fileExists(virtioISO) {
		return "", fmt.Errorf("virtio-win.iso not found: %s", virtioISO)
	}
	arch := VirtioWinArchDir()
	marker := filepath.Join(treeRoot, "viostor", "w11", arch, "viostor.inf")
	if fileExists(marker) {
		return treeRoot, nil
	}
	if err := os.MkdirAll(treeRoot, 0o755); err != nil {
		return "", err
	}
	members := []string{
		filepath.ToSlash(filepath.Join("viostor", "w11", arch)),
		filepath.ToSlash(filepath.Join("NetKVM", "w11", arch)),
	}
	var tool string
	var args []string
	if bsdtar, err := LookPath("bsdtar"); err == nil {
		tool, args = bsdtar, append([]string{"-xf", virtioISO, "-C", treeRoot}, members...)
	} else if z, err := lookPath7z(); err == nil {
		// 7z extracts the named folders recursively; same layout as bsdtar.
		tool, args = z, append([]string{"x", "-y", "-o" + treeRoot, virtioISO}, members...)
	} else {
		return "", fmt.Errorf(
			"neither bsdtar nor 7z found — needed to extract virtio drivers from %s (%s)",
			virtioISO, isoToolInstallHint(),
		)
	}
	if err := RunCommand(tool, args...); err != nil {
		return "", fmt.Errorf("extract virtio drivers: %w", err)
	}
	if !fileExists(marker) {
		return "", fmt.Errorf("virtio ISO missing %s after extract", marker)
	}
	return treeRoot, nil
}
