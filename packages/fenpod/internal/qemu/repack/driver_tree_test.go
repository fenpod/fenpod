package repack

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/virtio"
)

// writeDrivers creates the two driver folders under root.
func writeDrivers(t *testing.T, root string) {
	t.Helper()
	arch := VirtioWinArchDir()
	for dir, inf := range map[string]string{"viostor": "viostor.inf", "NetKVM": "netkvm.inf"} {
		d := filepath.Join(root, dir, "w11", arch)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, inf), []byte("inf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// noNetwork fails the test if the whole ISO would be downloaded, and hides any
// ISO configured on this machine.
func isolateVirtio(t *testing.T, download func(url, dest string) error) {
	t.Helper()
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN", "")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_ISO", "")
	t.Setenv("FENPOD_QEMU_VIRTIO_WIN_URL", "https://example.invalid/virtio-win.iso")
	t.Setenv("FENPOD_QEMU_VIRTIO_PARTIAL_FETCH", "")
	prev := virtio.DownloadFunc
	t.Cleanup(func() {
		virtio.DownloadFunc = prev
		virtio.RegisterDriverTreeFetcher(nil)
	})
	virtio.DownloadFunc = download
}

func TestEnsureDriverTreeReusesExtractedDrivers(t *testing.T) {
	isolateVirtio(t, func(string, string) error {
		t.Fatal("drivers are already extracted: nothing may be downloaded")
		return nil
	})
	virtio.RegisterDriverTreeFetcher(func(string, string, []string) error {
		t.Fatal("drivers are already extracted: nothing may be fetched")
		return nil
	})
	cache := t.TempDir()
	tree := filepath.Join(cache, "virtio-win-driver-tree")
	writeDrivers(t, tree)
	got, err := EnsureDriverTree("", cache)
	if err != nil || got != tree {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestEnsureDriverTreeFetchesOnlyTheFolders(t *testing.T) {
	isolateVirtio(t, func(string, string) error {
		t.Fatal("the partial fetch worked: the whole ISO must not be downloaded")
		return nil
	})
	var asked []string
	var from string
	virtio.RegisterDriverTreeFetcher(func(url, dest string, folders []string) error {
		from, asked = url, folders
		writeDrivers(t, dest)
		return nil
	})
	cache := t.TempDir()
	got, err := EnsureDriverTree("", cache)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(cache, "virtio-win-driver-tree") || !driverTreeReady(got) {
		t.Fatalf("tree %q not ready", got)
	}
	arch := VirtioWinArchDir()
	if from != "https://example.invalid/virtio-win.iso" || len(asked) != 2 ||
		asked[0] != "viostor/w11/"+arch || asked[1] != "NetKVM/w11/"+arch {
		t.Fatalf("fetch asked %v from %q", asked, from)
	}
}

func TestEnsureDriverTreeFallsBackToTheWholeISO(t *testing.T) {
	downloads := 0
	isolateVirtio(t, func(string, string) error {
		downloads++
		return errors.New("offline")
	})
	fetches := 0
	virtio.RegisterDriverTreeFetcher(func(string, string, []string) error {
		fetches++
		return errors.New("server does not support range requests")
	})
	_, err := EnsureDriverTree("", t.TempDir())
	if err == nil {
		t.Fatal("no drivers anywhere: want an error")
	}
	if fetches != 1 || downloads != 1 {
		t.Fatalf("want one partial fetch then one full download, got fetches=%d downloads=%d", fetches, downloads)
	}
}

func TestEnsureDriverTreeSwitchAndCommunity(t *testing.T) {
	t.Run("switched off", func(t *testing.T) {
		downloads := 0
		isolateVirtio(t, func(string, string) error { downloads++; return errors.New("offline") })
		t.Setenv("FENPOD_QEMU_VIRTIO_PARTIAL_FETCH", "0")
		virtio.RegisterDriverTreeFetcher(func(string, string, []string) error {
			t.Fatal("partial fetch is switched off")
			return nil
		})
		if _, err := EnsureDriverTree("", t.TempDir()); err == nil || downloads != 1 {
			t.Fatalf("err=%v downloads=%d", err, downloads)
		}
	})
	t.Run("no fetcher registered", func(t *testing.T) {
		downloads := 0
		isolateVirtio(t, func(string, string) error { downloads++; return errors.New("offline") })
		if _, err := EnsureDriverTree("", t.TempDir()); err == nil || downloads != 1 {
			t.Fatalf("err=%v downloads=%d", err, downloads)
		}
	})
}

func TestEnsureDriverTreePrefersALocalISO(t *testing.T) {
	isolateVirtio(t, func(string, string) error {
		t.Fatal("an ISO is on this machine: nothing may be downloaded")
		return nil
	})
	virtio.RegisterDriverTreeFetcher(func(string, string, []string) error {
		t.Fatal("an ISO is on this machine: nothing may be fetched")
		return nil
	})
	// An explicit ISO that does not exist must be reported, not silently replaced.
	_, err := EnsureDriverTree(filepath.Join(t.TempDir(), "missing.iso"), t.TempDir())
	if err == nil {
		t.Fatal("want an error for a missing explicit ISO")
	}
}
