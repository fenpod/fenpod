package vmscreenshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPPMToPNG(t *testing.T) {
	dir := t.TempDir()
	ppm := filepath.Join(dir, "t.ppm")
	// 2x1 RGB
	body := []byte("P6\n2 1\n255\n")
	body = append(body, 255, 0, 0, 0, 255, 0)
	if err := os.WriteFile(ppm, body, 0o644); err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(dir, "t.png")
	if err := PPMToPNG(ppm, png); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(png)
	if err != nil || len(raw) < 8 || string(raw[1:4]) != "PNG" {
		t.Fatalf("bad png: %v %q", err, raw[:min(8, len(raw))])
	}
}
