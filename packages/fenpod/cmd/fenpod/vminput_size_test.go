package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
)

func TestGuestScreenSize(t *testing.T) {
	vmDir := t.TempDir()
	if w, h := guestScreenSize(vmDir); w != 1024 || h != 768 {
		t.Fatalf("no screenshot: got %dx%d, want 1024x768", w, h)
	}
	dir := vmscreenshot.ScreenshotsDir(vmDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "latest.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1280, 800))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if w, h := guestScreenSize(vmDir); w != 1280 || h != 800 {
		t.Fatalf("got %dx%d, want 1280x800", w, h)
	}
}
