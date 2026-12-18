package qemu

import (
	"testing"
	"time"
)

func TestParseDiskStats(t *testing.T) {
	got := parseDiskStats("system", map[string]any{
		"wr_bytes":      float64(1 << 30),
		"wr_operations": float64(42),
		"idle_time_ns":  float64(5e9),
	})
	if got.WrBytes != 1<<30 || got.WrOps != 42 || !got.IdleKnown || got.Idle != 5*time.Second {
		t.Fatalf("%+v", got)
	}
	empty := parseDiskStats("system", map[string]any{"wr_bytes": float64(0)})
	if empty.IdleKnown {
		t.Fatal("idle absent must leave IdleKnown false")
	}
}

func TestSystemDiskStatsPreferSystemOverInstall(t *testing.T) {
	// Document the filter QuerySystemDiskStats applies: install CD must not win.
	pick := func(list []any) (DiskIOStats, bool) {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			device, _ := m["device"].(string)
			if device != "system" && device != "virtio0" {
				continue
			}
			stats, _ := m["stats"].(map[string]any)
			if stats == nil {
				continue
			}
			return parseDiskStats(device, stats), true
		}
		return DiskIOStats{}, false
	}
	got, ok := pick([]any{
		map[string]any{"device": "install", "stats": map[string]any{"wr_bytes": float64(99)}},
		map[string]any{"device": "system", "stats": map[string]any{"wr_bytes": float64(1 << 20)}},
	})
	if !ok || got.WrBytes != 1<<20 {
		t.Fatalf("want system wr_bytes, got ok=%v %+v", ok, got)
	}
	_, ok = pick([]any{
		map[string]any{"device": "install", "stats": map[string]any{"wr_bytes": float64(99)}},
	})
	if ok {
		t.Fatal("install-only list must not match system disk")
	}
}
