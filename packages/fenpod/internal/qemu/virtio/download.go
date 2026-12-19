package virtio

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const (
	CacheName = "virtio-win.iso"

	FedoraURL = "https://fedorapeople.org/groups/virt/virtio-win/direct-downloads/" +
		"latest-virtio/virtio-win.iso"
	ARM64GitHubURL = "https://github.com/qemus/virtiso-arm/releases/download/" +
		"v0.1.285-1/virtio-win-0.1.285.iso"

	minFullBytes = 400 * 1024 * 1024
	minSlimBytes = 4 * 1024 * 1024
)

// DownloadFunc is injectable for tests (defaults to imagedl.DownloadResumable).
var DownloadFunc = func(url, dest string) error {
	_, err := imagedl.DownloadResumable(url, dest, nil)
	return err
}

// MinBytesFn is the minimum valid virtio-win.iso size (injectable for tests).
var MinBytesFn = func() int64 {
	if hostIsARM64() {
		return minSlimBytes
	}
	return minFullBytes
}

// AutoEnabled is false when FENPOD_QEMU_VIRTIO_WIN is 0/false/no.
func AutoEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_QEMU_VIRTIO_WIN")))
	return v != "0" && v != "false" && v != "no"
}

func hostIsARM64() bool {
	return runtime.GOARCH == "arm64"
}

func MinBytes() int64 {
	return MinBytesFn()
}

// DownloadURLs returns ordered virtio-win fetch URLs for this host.
func DownloadURLs() []string {
	if override := strings.TrimSpace(os.Getenv("FENPOD_QEMU_VIRTIO_WIN_URL")); override != "" {
		return []string{override}
	}
	if hostIsARM64() {
		return []string{ARM64GitHubURL, FedoraURL}
	}
	return []string{FedoraURL}
}

func looksLikeISO(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	return st.Size() >= MinBytes()
}

// Resolve returns a usable virtio-win ISO without downloading (empty if none).
func Resolve(cacheDir string) string {
	if !AutoEnabled() {
		return ""
	}
	if override := strings.TrimSpace(os.Getenv("FENPOD_QEMU_VIRTIO_WIN_ISO")); override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			abs = override
		}
		if looksLikeISO(abs) {
			return abs
		}
		return ""
	}
	if cacheDir != "" {
		cached := filepath.Join(cacheDir, CacheName)
		if looksLikeISO(cached) {
			abs, _ := filepath.Abs(cached)
			return abs
		}
		drop := filepath.Join(filepath.Dir(cacheDir), "iso-drop", CacheName)
		if looksLikeISO(drop) {
			abs, _ := filepath.Abs(drop)
			return abs
		}
	}
	return ""
}

// Ensure ensures virtio-win.iso is in cacheDir, downloading when missing.
// Returns "" when disabled. Errors when download fails and no usable ISO exists.
func Ensure(cacheDir string, force bool) (string, error) {
	if !AutoEnabled() {
		return "", nil
	}
	if existing := Resolve(cacheDir); existing != "" && !force {
		return existing, nil
	}
	if cacheDir == "" {
		return "", fmt.Errorf("virtio-win cache dir required")
	}
	if err := paths.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(cacheDir, CacheName)
	urls := DownloadURLs()
	var lastErr error
	for i, url := range urls {
		if i > 0 {
			_ = os.Remove(dest + ".part")
		}
		if err := DownloadFunc(url, dest); err != nil {
			lastErr = err
			_ = os.Remove(dest)
			continue
		}
		if !looksLikeISO(dest) {
			lastErr = fmt.Errorf("downloaded virtio-win ISO looks too small: %s", dest)
			_ = os.Remove(dest)
			continue
		}
		abs, _ := filepath.Abs(dest)
		return abs, nil
	}
	if existing := Resolve(cacheDir); existing != "" {
		return existing, nil
	}
	if lastErr != nil {
		return "", fmt.Errorf(
			"virtio-win download failed: %w — set FENPOD_QEMU_VIRTIO_WIN_ISO or pass --virtio-iso",
			lastErr,
		)
	}
	return "", fmt.Errorf("virtio-win.iso not available")
}
