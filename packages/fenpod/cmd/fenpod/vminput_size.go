package main

import (
	"image"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
)

// guestScreenSize returns the guest display size from the VM's latest screenshot,
// so pixel coordinates given to vm-input match what vm-screenshot shows.
// Falls back to 1024x768 when no screenshot exists yet.
func guestScreenSize(vmDir string) (int, int) {
	f, err := os.Open(filepath.Join(vmscreenshot.ScreenshotsDir(vmDir), "latest.png"))
	if err == nil {
		defer f.Close()
		if cfg, _, err := image.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			return cfg.Width, cfg.Height
		}
	}
	return 1024, 768
}
