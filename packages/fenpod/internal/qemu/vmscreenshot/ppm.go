package vmscreenshot

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"strconv"
	"strings"
)

// PPMToPNG converts a QEMU binary PPM (P6) to PNG using stdlib only.
func PPMToPNG(ppmPath, pngPath string) error {
	raw, err := os.ReadFile(ppmPath)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(raw, []byte("P6")) {
		return fmt.Errorf("not a binary PPM (P6): %s", ppmPath)
	}
	headerEnd := bytes.Index(raw, []byte("\n255\n"))
	if headerEnd < 0 {
		return fmt.Errorf("PPM header missing maxval line: %s", ppmPath)
	}
	header := string(raw[:headerEnd+5])
	parts := strings.Fields(header)
	if len(parts) < 4 || parts[0] != "P6" {
		return fmt.Errorf("invalid PPM header: %s", ppmPath)
	}
	width, err := strconv.Atoi(parts[1])
	if err != nil {
		return err
	}
	height, err := strconv.Atoi(parts[2])
	if err != nil {
		return err
	}
	pixelData := raw[headerEnd+5:]
	expected := width * height * 3
	if len(pixelData) < expected {
		return fmt.Errorf("PPM truncated: expected %d bytes, got %d", expected, len(pixelData))
	}
	pixelData = pixelData[:expected]

	rows := make([]byte, 0, height*(1+width*3))
	stride := width * 3
	for y := 0; y < height; y++ {
		rows = append(rows, 0)
		start := y * stride
		rows = append(rows, pixelData[start:start+stride]...)
	}
	var compressed bytes.Buffer
	w := zlib.NewWriter(&compressed)
	if _, err := w.Write(rows); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8
	ihdr[9] = 2
	out.Write(pngChunk([]byte("IHDR"), ihdr))
	out.Write(pngChunk([]byte("IDAT"), compressed.Bytes()))
	out.Write(pngChunk([]byte("IEND"), nil))
	if err := os.MkdirAll(filepathDir(pngPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(pngPath, out.Bytes(), 0o644)
}

func pngChunk(tag, data []byte) []byte {
	buf := make([]byte, 8+len(data)+4)
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(data)))
	copy(buf[4:8], tag)
	copy(buf[8:], data)
	crc := crc32.ChecksumIEEE(append(append([]byte{}, tag...), data...))
	binary.BigEndian.PutUint32(buf[8+len(data):], crc)
	return buf
}

func filepathDir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}
