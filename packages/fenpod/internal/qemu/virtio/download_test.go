package virtio

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFakeISO(t *testing.T, path string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, make([]byte, minSlimBytes), 0o644); err != nil {
		t.Fatal(err)
	}
}

func withSlimFloor(t *testing.T) {
	t.Helper()
	old := MinBytesFn
	MinBytesFn = func() int64 { return minSlimBytes }
	t.Cleanup(func() { MinBytesFn = old })
}

func TestAutoEnabled(t *testing.T) {
	withSlimFloor(t)
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "")
	if !AutoEnabled() {
		t.Fatal("default enabled")
	}
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "0")
	if AutoEnabled() {
		t.Fatal("should disable")
	}
}

func TestResolveEnvOverride(t *testing.T) {
	withSlimFloor(t)
	dir := t.TempDir()
	override := filepath.Join(dir, "custom.iso")
	writeFakeISO(t, override)
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "1")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_ISO", override)
	got := Resolve(filepath.Join(dir, "cache"))
	abs, _ := filepath.Abs(override)
	if got != abs && got != override {
		t.Fatalf("got %q want %q", got, abs)
	}
}

func TestResolveCacheHit(t *testing.T) {
	withSlimFloor(t)
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	writeFakeISO(t, filepath.Join(cache, CacheName))
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "1")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_ISO", "")
	got := Resolve(cache)
	if got == "" {
		t.Fatal("expected cache hit")
	}
}

func TestResolveIsoDrop(t *testing.T) {
	withSlimFloor(t)
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	_ = os.MkdirAll(cache, 0o755)
	drop := filepath.Join(dir, "iso-drop", CacheName)
	writeFakeISO(t, drop)
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "1")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_ISO", "")
	got := Resolve(cache)
	if got == "" {
		t.Fatal("expected iso-drop")
	}
}

func TestResolveDisabled(t *testing.T) {
	withSlimFloor(t)
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	writeFakeISO(t, filepath.Join(cache, CacheName))
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "0")
	if Resolve(cache) != "" {
		t.Fatal("disabled should return empty")
	}
}

func TestEnsureDownloadsWhenMissing(t *testing.T) {
	withSlimFloor(t)
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "1")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_ISO", "")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_URL", "https://example.com/virtio.iso")

	old := DownloadFunc
	DownloadFunc = func(url, dest string) error {
		if url != "https://example.com/virtio.iso" {
			t.Fatalf("url=%s", url)
		}
		writeFakeISO(t, dest)
		return nil
	}
	defer func() { DownloadFunc = old }()

	path, err := Ensure(cache, false)
	if err != nil {
		t.Fatal(err)
	}
	if !looksLikeISO(path) {
		t.Fatalf("path=%s", path)
	}
}

func TestDownloadURLsARM64Order(t *testing.T) {
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_URL", "")
	urls := DownloadURLs()
	if hostIsARM64() {
		if urls[0] != ARM64GitHubURL {
			t.Fatalf("urls=%v", urls)
		}
	} else {
		if urls[0] != FedoraURL {
			t.Fatalf("urls=%v", urls)
		}
	}
}
