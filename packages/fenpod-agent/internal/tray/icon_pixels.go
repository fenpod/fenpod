package tray

// BGRA pixel for Win32 32bpp icons (little-endian).
type bgra struct{ B, G, R, A byte }

func (c bgra) pack() uint32 {
	return uint32(c.B) | uint32(c.G)<<8 | uint32(c.R)<<16 | uint32(c.A)<<24
}

// Status plate colors (RGB), aligned with popup accents.
func iconPlate(kind IconKind) bgra {
	return stateAccent(kind).bgra()
}

// drawFenpodIcon fills a size×size top-down BGRA buffer: rounded plate + three
// horizontal bars (a simple “window” mark readable at 16×16).
func drawFenpodIcon(size int, kind IconKind) []byte {
	if size < 8 {
		size = 8
	}
	buf := make([]byte, size*size*4)
	plate := iconPlate(kind)
	bar := bgra{B: 0xFF, G: 0xFF, R: 0xFF, A: 0xFF}
	if kind == IconWaiting || kind == IconIdle {
		bar = rgb(0x0F172A).bgra()
	}
	margin := size / 8
	if margin < 1 {
		margin = 1
	}
	radius := size / 5
	if radius < 2 {
		radius = 2
	}
	set := func(x, y int, c bgra) {
		if x < 0 || y < 0 || x >= size || y >= size {
			return
		}
		i := (y*size + x) * 4
		buf[i] = c.B
		buf[i+1] = c.G
		buf[i+2] = c.R
		buf[i+3] = c.A
	}
	insideRoundRect := func(x, y, left, top, right, bottom, r int) bool {
		if x < left || x > right || y < top || y > bottom {
			return false
		}
		// Corner circles: outside the inner rectangle but inside radius.
		cx, cy := x, y
		if x < left+r && y < top+r {
			dx, dy := x-(left+r), y-(top+r)
			return dx*dx+dy*dy <= r*r
		}
		if x > right-r && y < top+r {
			dx, dy := x-(right-r), y-(top+r)
			return dx*dx+dy*dy <= r*r
		}
		if x < left+r && y > bottom-r {
			dx, dy := x-(left+r), y-(bottom-r)
			return dx*dx+dy*dy <= r*r
		}
		if x > right-r && y > bottom-r {
			dx, dy := x-(right-r), y-(bottom-r)
			return dx*dx+dy*dy <= r*r
		}
		_ = cx
		_ = cy
		return true
	}
	left, top := margin, margin
	right, bottom := size-1-margin, size-1-margin
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if insideRoundRect(x, y, left, top, right, bottom, radius) {
				set(x, y, plate)
			}
		}
	}
	// Three horizontal window bars.
	innerL := left + margin + 1
	innerR := right - margin - 1
	if innerR <= innerL {
		innerL, innerR = left+1, right-1
	}
	barH := size / 10
	if barH < 1 {
		barH = 1
	}
	gap := (bottom - top - 3*barH) / 4
	if gap < 1 {
		gap = 1
	}
	y0 := top + gap
	for i := 0; i < 3; i++ {
		y1 := y0 + barH - 1
		for y := y0; y <= y1; y++ {
			for x := innerL; x <= innerR; x++ {
				set(x, y, bar)
			}
		}
		y0 = y1 + 1 + gap
	}
	return buf
}
