package qemu

import (
	"fmt"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// DiskIOStats is guest-visible write activity from query-blockstats.
// Available on every QEMU profile (HVF ARM, KVM amd64, KVM arm64).
type DiskIOStats struct {
	Device    string
	WrBytes   int64
	WrOps     int64
	Idle      time.Duration // meaningful when IdleKnown
	IdleKnown bool
}

// QuerySystemDiskStats returns I/O stats for the virtio system disk (id=system).
// Returns an error when the system disk is absent (never falls back to install CD).
func QuerySystemDiskStats(vmDir string) (DiskIOStats, error) {
	res := qmp.Execute(CommandSocketPath(vmDir), "query-blockstats", nil, 5*time.Second)
	if !res.OK {
		return DiskIOStats{}, fmt.Errorf("query-blockstats: %s", res.Error)
	}
	list, ok := res.ReturnValue.([]any)
	if !ok {
		return DiskIOStats{}, fmt.Errorf("query-blockstats: unexpected reply %T", res.ReturnValue)
	}
	// Never fall back to "first device": install CD / virtio-win ISO can sort first and
	// their wr_bytes would false-trigger or mask the system-disk stall detector.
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
		return parseDiskStats(device, stats), nil
	}
	return DiskIOStats{}, fmt.Errorf("query-blockstats: system disk not found")
}

func parseDiskStats(device string, stats map[string]any) DiskIOStats {
	got := DiskIOStats{
		Device:  device,
		WrBytes: anyInt64(stats["wr_bytes"]),
		WrOps:   anyInt64(stats["wr_operations"]),
	}
	if idleNS, ok := stats["idle_time_ns"]; ok {
		got.IdleKnown = true
		got.Idle = time.Duration(anyInt64(idleNS)) * time.Nanosecond
	}
	return got
}

func anyInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	default:
		return 0
	}
}
