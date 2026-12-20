package phase

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
)

const alphaOpaqueThreshold = 128

type RGBImage struct {
	Width  int
	Height int
	Pixels []byte
	Alpha  []byte
}

func pngChunk(tag, data []byte) []byte {
	crc := crc32.ChecksumIEEE(append(append([]byte{}, tag...), data...))
	buf := make([]byte, 8+len(data)+4)
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(data)))
	copy(buf[4:8], tag)
	copy(buf[8:8+len(data)], data)
	binary.BigEndian.PutUint32(buf[8+len(data):], crc)
	return buf
}

func pngChunkIter(data []byte, fn func(tag, chunk []byte) error) error {
	pos := 8
	for pos+8 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		tag := data[pos : pos+4]
		pos += 4
		if pos+length+4 > len(data) {
			return fmt.Errorf("truncated PNG chunk")
		}
		chunk := data[pos : pos+length]
		pos += length + 4
		if err := fn(tag, chunk); err != nil {
			return err
		}
		if bytes.Equal(tag, []byte("IEND")) {
			return nil
		}
	}
	return nil
}

func paeth(a, b, c int) int {
	p := a + b - c
	pa := absInt(p - a)
	pb := absInt(p - b)
	pc := absInt(p - c)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func unfilterScanlines(raw []byte, width, height, bpp int) ([]byte, error) {
	stride := width * bpp
	out := make([]byte, height*stride)
	src := 0
	prior := make([]byte, stride)
	for y := 0; y < height; y++ {
		if src >= len(raw) {
			return nil, fmt.Errorf("truncated PNG scanline")
		}
		filterType := raw[src]
		src++
		if src+stride > len(raw) {
			return nil, fmt.Errorf("truncated PNG scanline")
		}
		row := append([]byte{}, raw[src:src+stride]...)
		src += stride
		switch filterType {
		case 0:
		case 1:
			for i := 0; i < stride; i++ {
				left := 0
				if i >= bpp {
					left = int(row[i-bpp])
				}
				row[i] = byte((int(row[i]) + left) & 0xFF)
			}
		case 2:
			for i := 0; i < stride; i++ {
				row[i] = byte((int(row[i]) + int(prior[i])) & 0xFF)
			}
		case 3:
			for i := 0; i < stride; i++ {
				left := 0
				if i >= bpp {
					left = int(row[i-bpp])
				}
				row[i] = byte((int(row[i]) + ((left + int(prior[i])) / 2)) & 0xFF)
			}
		case 4:
			for i := 0; i < stride; i++ {
				left := 0
				upLeft := 0
				if i >= bpp {
					left = int(row[i-bpp])
					upLeft = int(prior[i-bpp])
				}
				row[i] = byte((int(row[i]) + paeth(left, int(prior[i]), upLeft)) & 0xFF)
			}
		default:
			return nil, fmt.Errorf("unsupported PNG filter type %d", filterType)
		}
		copy(out[y*stride:(y+1)*stride], row)
		copy(prior, row)
	}
	return out, nil
}

func LoadPNG(path string) (RGBImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return RGBImage{}, err
	}
	return decodePNG(data, path)
}

// decodePNG decodes a PNG; path only names it in errors.
func decodePNG(data []byte, path string) (RGBImage, error) {
	if !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return RGBImage{}, fmt.Errorf("not a PNG: %s", path)
	}
	var width, height, bitDepth, colorType int
	var idat []byte
	if err := pngChunkIter(data, func(tag, chunk []byte) error {
		switch string(tag) {
		case "IHDR":
			if len(chunk) < 13 {
				return fmt.Errorf("short IHDR")
			}
			width = int(binary.BigEndian.Uint32(chunk[0:4]))
			height = int(binary.BigEndian.Uint32(chunk[4:8]))
			bitDepth = int(chunk[8])
			colorType = int(chunk[9])
		case "IDAT":
			idat = append(idat, chunk...)
		}
		return nil
	}); err != nil {
		return RGBImage{}, err
	}
	if bitDepth != 8 || (colorType != 2 && colorType != 6) {
		return RGBImage{}, fmt.Errorf("PNG must be 8-bit RGB or RGBA (got depth=%d type=%d): %s", bitDepth, colorType, path)
	}
	if width <= 0 || height <= 0 {
		return RGBImage{}, fmt.Errorf("invalid PNG dimensions: %s", path)
	}
	bpp := 3
	if colorType == 6 {
		bpp = 4
	}
	raw, err := zlib.NewReader(bytes.NewReader(idat))
	if err != nil {
		return RGBImage{}, err
	}
	defer raw.Close()
	var decodedBuf bytes.Buffer
	if _, err := decodedBuf.ReadFrom(raw); err != nil {
		return RGBImage{}, err
	}
	decoded, err := unfilterScanlines(decodedBuf.Bytes(), width, height, bpp)
	if err != nil {
		return RGBImage{}, err
	}
	expected := width * height * bpp
	if len(decoded) < expected {
		return RGBImage{}, fmt.Errorf("PNG pixel data truncated: %s", path)
	}
	decoded = decoded[:expected]
	if colorType == 2 {
		return RGBImage{Width: width, Height: height, Pixels: decoded}, nil
	}
	rgb := make([]byte, width*height*3)
	alpha := make([]byte, width*height)
	for i := 0; i < width*height; i++ {
		si := i * 4
		di := i * 3
		copy(rgb[di:di+3], decoded[si:si+3])
		alpha[i] = decoded[si+3]
	}
	return RGBImage{Width: width, Height: height, Pixels: rgb, Alpha: alpha}, nil
}

func WritePNGRGBA(path string, image RGBImage) error {
	width, height := image.Width, image.Height
	alpha := image.Alpha
	if alpha == nil {
		alpha = bytes.Repeat([]byte{255}, width*height)
	}
	if len(image.Pixels) < width*height*3 || len(alpha) < width*height {
		return fmt.Errorf("image pixel/alpha buffer too short")
	}
	rows := make([]byte, 0, height*(1+width*4))
	for y := 0; y < height; y++ {
		rows = append(rows, 0)
		for x := 0; x < width; x++ {
			pi := (y*width + x) * 3
			rows = append(rows, image.Pixels[pi:pi+3]...)
			rows = append(rows, alpha[y*width+x])
		}
	}
	var compressed bytes.Buffer
	w := zlib.NewWriter(&compressed)
	if _, err := w.Write(rows); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8
	ihdr[9] = 6
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, pngChunk([]byte("IHDR"), ihdr)...)
	out = append(out, pngChunk([]byte("IDAT"), compressed.Bytes())...)
	out = append(out, pngChunk([]byte("IEND"), nil)...)
	return os.WriteFile(path, out, 0o644)
}

func ApplyOpaqueRegionMask(image RGBImage, region [4]float64) RGBImage {
	x0, y0, x1, y1 := region[0], region[1], region[2], region[3]
	left := clampInt(int(x0*float64(image.Width)), 0, image.Width-1)
	top := clampInt(int(y0*float64(image.Height)), 0, image.Height-1)
	right := clampInt(int(x1*float64(image.Width)), left+1, image.Width)
	bottom := clampInt(int(y1*float64(image.Height)), top+1, image.Height)
	alpha := make([]byte, image.Width*image.Height)
	base := image.Alpha
	for y := 0; y < image.Height; y++ {
		for x := 0; x < image.Width; x++ {
			i := y*image.Width + x
			if x >= left && x < right && y >= top && y < bottom {
				if base != nil {
					alpha[i] = base[i]
				} else {
					alpha[i] = 255
				}
			}
		}
	}
	return RGBImage{Width: image.Width, Height: image.Height, Pixels: image.Pixels, Alpha: alpha}
}

func cropNormalized(image RGBImage, region [4]float64) RGBImage {
	x0, y0, x1, y1 := region[0], region[1], region[2], region[3]
	left := clampInt(int(x0*float64(image.Width)), 0, image.Width-1)
	top := clampInt(int(y0*float64(image.Height)), 0, image.Height-1)
	right := clampInt(int(x1*float64(image.Width)), left+1, image.Width)
	bottom := clampInt(int(y1*float64(image.Height)), top+1, image.Height)
	w := right - left
	h := bottom - top
	out := make([]byte, w*h*3)
	var alphaOut []byte
	if image.Alpha != nil {
		alphaOut = make([]byte, w*h)
	}
	stride := image.Width * 3
	for y := 0; y < h; y++ {
		srcStart := (top+y)*stride + left*3
		dstStart := y * w * 3
		copy(out[dstStart:dstStart+w*3], image.Pixels[srcStart:srcStart+w*3])
		if alphaOut != nil {
			aSrc := (top+y)*image.Width + left
			aDst := y * w
			copy(alphaOut[aDst:aDst+w], image.Alpha[aSrc:aSrc+w])
		}
	}
	return RGBImage{Width: w, Height: h, Pixels: out, Alpha: alphaOut}
}

func resizeRGB(image RGBImage, width, height int) RGBImage {
	out := make([]byte, width*height*3)
	var alphaOut []byte
	if image.Alpha != nil {
		alphaOut = make([]byte, width*height)
	}
	for y := 0; y < height; y++ {
		sy := y * image.Height / height
		rowSrc := sy * image.Width * 3
		rowDst := y * width * 3
		for x := 0; x < width; x++ {
			sx := x * image.Width / width
			si := rowSrc + sx*3
			di := rowDst + x*3
			copy(out[di:di+3], image.Pixels[si:si+3])
			if alphaOut != nil {
				alphaOut[y*width+x] = image.Alpha[sy*image.Width+sx]
			}
		}
	}
	return RGBImage{Width: width, Height: height, Pixels: out, Alpha: alphaOut}
}

func luminanceAt(image RGBImage, x, y int) float64 {
	i := (y*image.Width + x) * 3
	r := float64(image.Pixels[i])
	g := float64(image.Pixels[i+1])
	b := float64(image.Pixels[i+2])
	return 0.299*r + 0.587*g + 0.114*b
}

func downscaleGrayscale(image RGBImage, targetWidth int, mask []byte) []*float64 {
	tw := max(8, targetWidth)
	th := max(8, int(float64(image.Height)*float64(tw)/float64(image.Width)))
	out := make([]*float64, 0, tw*th)
	for y := 0; y < th; y++ {
		sy0 := y * image.Height / th
		sy1 := max(sy0+1, (y+1)*image.Height/th)
		for x := 0; x < tw; x++ {
			sx0 := x * image.Width / tw
			sx1 := max(sx0+1, (x+1)*image.Width/tw)
			total := 0.0
			count := 0
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					if mask != nil && mask[sy*image.Width+sx] < alphaOpaqueThreshold {
						continue
					}
					total += luminanceAt(image, sx, sy)
					count++
				}
			}
			if count == 0 {
				out = append(out, nil)
			} else {
				v := total / float64(count)
				out = append(out, &v)
			}
		}
	}
	return out
}

func normalizedCorrelation(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	meanA := 0.0
	meanB := 0.0
	for i := range a {
		meanA += a[i]
		meanB += b[i]
	}
	meanA /= float64(len(a))
	meanB /= float64(len(b))
	num := 0.0
	denA := 0.0
	denB := 0.0
	for i := range a {
		da := a[i] - meanA
		db := b[i] - meanB
		num += da * db
		denA += da * da
		denB += db * db
	}
	if denA <= 1e-9 || denB <= 1e-9 {
		return 0
	}
	return num / (math.Sqrt(denA) * math.Sqrt(denB))
}

func pairedOpaqueValues(shot, tmpl []*float64) (a, b []float64) {
	for i := range shot {
		if shot[i] == nil || tmpl[i] == nil {
			continue
		}
		a = append(a, *shot[i])
		b = append(b, *tmpl[i])
	}
	return a, b
}

func TemplateMatchScore(screenshot, template RGBImage, compareWidth int, region *[4]float64) float64 {
	shot := screenshot
	tmpl := template
	if region != nil {
		shot = cropNormalized(screenshot, *region)
		tmpl = cropNormalized(template, *region)
	}
	if shot.Width != tmpl.Width || shot.Height != tmpl.Height {
		shot = resizeRGB(shot, tmpl.Width, tmpl.Height)
	}
	mask := tmpl.Alpha
	aRaw := downscaleGrayscale(shot, compareWidth, mask)
	bRaw := downscaleGrayscale(tmpl, compareWidth, mask)
	a, b := pairedOpaqueValues(aRaw, bRaw)
	if len(a) < 8 {
		return 0
	}
	corr := normalizedCorrelation(a, b)
	v := (corr + 1.0) / 2.0
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ImageLuminanceStats(image RGBImage) (mean, std float64) {
	if len(image.Pixels) == 0 {
		return 0, 0
	}
	values := downscaleGrayscale(image, min(64, image.Width), nil)
	var finite []float64
	for _, v := range values {
		if v != nil {
			finite = append(finite, *v)
		}
	}
	if len(finite) == 0 {
		return 0, 0
	}
	for _, v := range finite {
		mean += v
	}
	mean /= float64(len(finite))
	varSum := 0.0
	for _, v := range finite {
		d := v - mean
		varSum += d * d
	}
	return mean, math.Sqrt(varSum / float64(len(finite)))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
