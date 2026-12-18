package apply

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, path string, c color.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestIsNearBlackPNG(t *testing.T) {
	dir := t.TempDir()
	black := filepath.Join(dir, "black.png")
	blue := filepath.Join(dir, "blue.png")
	writePNG(t, black, color.RGBA{0, 0, 0, 255})
	writePNG(t, blue, color.RGBA{30, 80, 200, 255})
	if !isNearBlackPNG(black) {
		t.Fatal("expected black png to be near-black")
	}
	if isNearBlackPNG(blue) {
		t.Fatal("expected blue png not near-black")
	}
}

func TestSanitizeShotLabel(t *testing.T) {
	if got := sanitizeShotLabel("demoapp-dev-login"); got != "demoapp-dev-login" {
		t.Fatalf("%q", got)
	}
	if got := sanitizeShotLabel("a b/c"); got != "a-b-c" {
		t.Fatalf("%q", got)
	}
}
