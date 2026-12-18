package repack

import (
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/virtio"
)

// DefaultCacheDir is packages/windows-vm/cache under the harness root.
func DefaultCacheDir() (string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, paths.WindowsVMRelpath(), "cache"), nil
}

// ResolveVirtioISO picks --virtio-iso, FENPOD_QEMU_VIRTIO_WIN_ISO, cache, or iso-drop.
// Does not download; use EnsureVirtioISO for auto-fetch.
func ResolveVirtioISO(explicit, cacheDir string) string {
	if explicit != "" {
		return explicit
	}
	return virtio.Resolve(cacheDir)
}

// EnsureVirtioISO resolves or downloads virtio-win.iso into cacheDir.
func EnsureVirtioISO(explicit, cacheDir string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if path := virtio.Resolve(cacheDir); path != "" {
		return path, nil
	}
	return virtio.Ensure(cacheDir, false)
}
