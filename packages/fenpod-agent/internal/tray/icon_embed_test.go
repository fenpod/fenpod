package tray

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestEmbeddedIconICO(t *testing.T) {
	kinds := []IconKind{IconIdle, IconBusy, IconWaiting, IconWarn, IconOffline}
	seen := map[string]IconKind{}
	for _, k := range kinds {
		ico := embeddedIconICO(k)
		if len(ico) < 6+16 {
			t.Fatalf("%v: missing or short ICO (%d)", k, len(ico))
		}
		if binary.LittleEndian.Uint16(ico[2:]) != 1 {
			t.Fatalf("%v: type want icon=1", k)
		}
		count := int(binary.LittleEndian.Uint16(ico[4:]))
		if count < 2 {
			t.Fatalf("%v: want ≥2 images, got %d", k, count)
		}
		// Distinct bytes per state (design must not ship one ICO five times).
		sum := fmt.Sprintf("%x", fnv32(ico))
		if prev, ok := seen[sum]; ok {
			t.Fatalf("%v shares checksum with %v", k, prev)
		}
		seen[sum] = k
	}
}

func fnv32(b []byte) uint32 {
	h := uint32(2166136261)
	for _, c := range b {
		h ^= uint32(c)
		h *= 16777619
	}
	return h
}
