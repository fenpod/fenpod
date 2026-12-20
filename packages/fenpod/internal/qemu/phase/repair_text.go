package phase

import (
	_ "embed"
	"sync"
)

// repairTextPNG shows the words "Diagnosing your PC" as Windows draws them while
// Automatic Repair starts. It is part of the program because stopping a build
// depends on it.
//
//go:embed repair_text.png
var repairTextPNG []byte

const (
	repairTextBright   = 100.0 // luminance of text on the black boot screen
	repairTextMinScore = 0.85
)

var repairText = sync.OnceValue(func() RGBImage {
	img, err := decodePNG(repairTextPNG, "repair_text.png")
	if err != nil {
		return RGBImage{}
	}
	lines := brightLines(img, 0, 0, img.Width, img.Height)
	if len(lines) == 0 {
		return RGBImage{}
	}
	return lines[0]
})

// showsRepairText reports whether a line of text below the boot logo reads
// "Diagnosing your PC", at any size. Every Windows start shows the same logo and
// spinner, some with another message, so nothing else on the screen counts.
// Windows in another language is not recognised.
func showsRepairText(image RGBImage) bool {
	want := repairText()
	if want.Width == 0 {
		return false
	}
	w, h := image.Width, image.Height
	for _, line := range brightLines(image, w/10, h*6/10, w*9/10, h) {
		// Same proportions, or it is another text.
		ratio := float64(line.Width*want.Height) / float64(line.Height*want.Width)
		if ratio < 0.85 || ratio > 1.18 {
			continue
		}
		if TemplateMatchScore(line, want, want.Width, nil) >= repairTextMinScore {
			return true
		}
	}
	return false
}

// brightLines cuts out each run of rows with bright pixels, trimmed to its content.
func brightLines(image RGBImage, x0, y0, x1, y1 int) []RGBImage {
	var out []RGBImage
	top, left, right := -1, x1, -1
	for y := y0; y <= y1; y++ {
		lit := false
		for x := x0; y < y1 && x < x1; x++ {
			if luminanceAt(image, x, y) > repairTextBright {
				lit = true
				left, right = min(left, x), max(right, x)
			}
		}
		if lit {
			if top < 0 {
				top = y
			}
			continue
		}
		if top >= 0 {
			out = append(out, cropPixels(image, left, top, right+1, y))
			top, left, right = -1, x1, -1
		}
	}
	return out
}

func cropPixels(image RGBImage, x0, y0, x1, y1 int) RGBImage {
	out := RGBImage{Width: x1 - x0, Height: y1 - y0}
	for y := y0; y < y1; y++ {
		out.Pixels = append(out.Pixels, image.Pixels[(y*image.Width+x0)*3:(y*image.Width+x1)*3]...)
	}
	return out
}
