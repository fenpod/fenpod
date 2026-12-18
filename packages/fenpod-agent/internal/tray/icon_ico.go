package tray

import "encoding/binary"

// packFenpodICO builds a classic multi-size .ico (16 and 32) from drawn glyphs.
// Used by the Windows tray via CreateIconFromResourceEx — no asset files.
func packFenpodICO(kind IconKind, sizes ...int) []byte {
	if len(sizes) == 0 {
		sizes = []int{16, 32}
	}
	type img struct {
		size int
		data []byte // BITMAPINFOHEADER + XOR + AND
	}
	images := make([]img, 0, len(sizes))
	for _, size := range sizes {
		if size <= 0 || size > 256 {
			continue
		}
		images = append(images, img{size: size, data: iconBMPImage(size, kind)})
	}
	if len(images) == 0 {
		images = append(images, img{size: 32, data: iconBMPImage(32, kind)})
	}

	const dirSize = 6
	const entrySize = 16
	offset := dirSize + entrySize*len(images)
	out := make([]byte, offset)
	binary.LittleEndian.PutUint16(out[0:], 0) // reserved
	binary.LittleEndian.PutUint16(out[2:], 1) // icon
	binary.LittleEndian.PutUint16(out[4:], uint16(len(images)))
	for i, im := range images {
		e := dirSize + i*entrySize
		w, h := im.size, im.size
		if w >= 256 {
			out[e] = 0
		} else {
			out[e] = byte(w)
		}
		if h >= 256 {
			out[e+1] = 0
		} else {
			out[e+1] = byte(h)
		}
		out[e+2] = 0 // palette
		out[e+3] = 0 // reserved
		binary.LittleEndian.PutUint16(out[e+4:], 1)
		binary.LittleEndian.PutUint16(out[e+6:], 32)
		binary.LittleEndian.PutUint32(out[e+8:], uint32(len(im.data)))
		binary.LittleEndian.PutUint32(out[e+12:], uint32(offset))
		offset += len(im.data)
	}
	for _, im := range images {
		out = append(out, im.data...)
	}
	return out
}

// iconBMPImage is one ICO image payload: BITMAPINFOHEADER + bottom-up XOR + AND mask.
func iconBMPImage(size int, kind IconKind) []byte {
	pixels := drawFenpodIcon(size, kind)
	xorStride := size * 4
	andStride := ((size + 31) / 32) * 4 // 1bpp rows padded to 32 bits
	hdr := make([]byte, 40)
	binary.LittleEndian.PutUint32(hdr[0:], 40)
	binary.LittleEndian.PutUint32(hdr[4:], uint32(size))
	binary.LittleEndian.PutUint32(hdr[8:], uint32(size*2)) // XOR + AND
	binary.LittleEndian.PutUint16(hdr[12:], 1)
	binary.LittleEndian.PutUint16(hdr[14:], 32)
	// BI_RGB = 0; rest zero

	xor := make([]byte, xorStride*size)
	for y := 0; y < size; y++ {
		src := y * xorStride
		dst := (size - 1 - y) * xorStride
		copy(xor[dst:dst+xorStride], pixels[src:src+xorStride])
	}
	and := make([]byte, andStride*size) // zeros = opaque
	out := make([]byte, 0, len(hdr)+len(xor)+len(and))
	out = append(out, hdr...)
	out = append(out, xor...)
	out = append(out, and...)
	return out
}
