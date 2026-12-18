package handoff

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	giB                           = int64(1024 * 1024 * 1024)
	defaultWarmPlateauMinGiB      = 12.0
	defaultUEFIStallMinDeferSec   = 600.0
	defaultUEFIStallStableSec     = 90.0
	defaultWarmForceCapExtraSec   = 120.0
	peakDiskFraction              = 0.88
	defaultMinDiskGiB             = 4.0
	defaultPlateauGiB             = 12.0
	defaultResetGraceSec          = 90.0
	defaultWarmPlateauMinDeferSec = 600.0
	defaultWarmPlateauStableSec   = 300.0
)

type TriggerDecision struct {
	Reason     string
	EventName  string
	DiskBytes  int64
	LogMessage string
}

type VisualPolicy struct {
	SuppressUEFIStall   bool
	SuppressWarmPlateau bool
	SuppressForceCap    bool
	PreferSoftEject     bool
	AbortSetup          bool
	ExtendWait          bool
	// Confidence / Phase come from the latest framebuffer classification (may be 0/"").
	Confidence float64
	Phase      string
	// ObservedAt is when this sample was taken. Stale samples must not veto force_cap
	// forever after the guest has moved on (wait-guest may cache between progress ticks).
	ObservedAt time.Time
}

type Quiescent struct {
	OK     bool
	Detail string
}

type GuestReady struct {
	OK     bool
	Detail string
}

func WarmPlateauMinBytes() int64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_GIB"))
	if raw == "" {
		raw = fmt.Sprintf("%g", defaultWarmPlateauMinGiB)
	}
	gib, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		gib = defaultWarmPlateauMinGiB
	}
	twelve := 12 * giB
	return maxInt64(twelve, int64(gib*float64(giB)))
}

func UEFIStallHandoffEnabled() bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL")))
	if raw == "0" || raw == "false" || raw == "no" || raw == "off" {
		return false
	}
	return true
}

func ResetGraceSec() float64 {
	return envFloatMax("FENPOD_QEMU_INSTALL_HANDOFF_RESET_GRACE_SEC", defaultResetGraceSec, 15)
}

func WarmPlateauMinDeferSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_DEFER_SEC"))
	value := defaultWarmPlateauMinDeferSec
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			value = v
		}
	}
	return math.Max(ResetGraceSec(), value)
}

func WarmPlateauStableSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_STABLE_SEC"))
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			return math.Max(120, v)
		}
	}
	return defaultWarmPlateauStableSec
}

func UEFIStallMinDeferSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_MIN_DEFER_SEC"))
	configured := defaultUEFIStallMinDeferSec
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			configured = v
		}
	}
	return math.Max(WarmPlateauMinDeferSec(), math.Max(60, configured))
}

func UEFIStallStableSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_STABLE_SEC"))
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			return math.Max(45, v)
		}
	}
	return defaultUEFIStallStableSec
}

func WarmForceCapSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_FORCE_CAP_SEC"))
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			return math.Max(300, v)
		}
	}
	return WarmPlateauMinDeferSec() + WarmPlateauStableSec() + defaultWarmForceCapExtraSec
}

func EjectMinDiskBytes() int64 {
	return gibEnv("FENPOD_QEMU_INSTALL_EJECT_GIB", defaultMinDiskGiB, 2)
}

func EjectPlateauBytes() int64 {
	return gibEnv("FENPOD_QEMU_INSTALL_EJECT_PLATEAU_GIB", defaultPlateauGiB, 8)
}

func ResolveEffectiveWarmPlateauMinBytes(peakDisk, minDisk int64, configuredMax *int64) int64 {
	maxBytes := WarmPlateauMinBytes()
	if configuredMax != nil {
		maxBytes = *configuredMax
	}
	if peakDisk > 0 {
		peakBased := int64(float64(peakDisk) * peakDiskFraction)
		return maxInt64(minDisk, minInt64(maxBytes, peakBased))
	}
	floor := EjectPlateauBytes()
	return minInt64(maxBytes, maxInt64(minDisk, floor))
}

type WarmDeferInput struct {
	DiskBytes            int64
	PeakDiskBytes        int64
	MinDiskBytes         int64
	WarmRebootDeferredAt float64
	Now                  float64
	WarmPlateauReady     bool
	UEFIStallReady       bool
	GuestReady           *GuestReady
	GuestLikelyRunning   bool
	GuestQuiescent       *Quiescent
	Visual               *VisualPolicy
	ResetGraceSec        float64
	MinDeferSec          float64
	MinHandoffDisk       int64
	ForceCapSec          float64
}

func EvaluateWarmDeferHandoff(in WarmDeferInput) *TriggerDecision {
	deferAge := in.Now - in.WarmRebootDeferredAt
	if deferAge < in.ResetGraceSec {
		return nil
	}
	_ = in.GuestReady
	if in.GuestQuiescent != nil && in.GuestQuiescent.OK && in.GuestLikelyRunning && in.DiskBytes >= in.MinDiskBytes {
		return &TriggerDecision{
			Reason:    "guest_quiescent",
			EventName: "guest_quiescent",
			DiskBytes: in.DiskBytes,
			LogMessage: fmt.Sprintf(
				"warm reboot defer — guest reports %s (disk=%s) — soft handoff",
				in.GuestQuiescent.Detail, FmtDiskBytes(in.DiskBytes),
			),
		}
	}
	uefiReady := in.UEFIStallReady
	warmReady := in.WarmPlateauReady
	if in.Visual != nil {
		// Mid-Setup / healthy desktop: suppress plateau/UEFI triggers while Windows is
		// still installing (agent often unreachable). Force-cap is vetoed separately in
		// the install-stall recovery strategy (visual veto) so mid-Setup is not SIGTERM'd.
		if in.Visual.SuppressUEFIStall && uefiReady {
			uefiReady = false
		}
		if in.Visual.SuppressWarmPlateau && warmReady {
			warmReady = false
		}
	}
	if in.GuestLikelyRunning && deferAge < in.ForceCapSec {
		return nil
	}
	maxDisk := in.MinHandoffDisk
	effectiveMin := ResolveEffectiveWarmPlateauMinBytes(in.PeakDiskBytes, in.MinDiskBytes, &maxDisk)
	if UEFIStallHandoffEnabled() &&
		deferAge >= UEFIStallMinDeferSec() &&
		uefiReady &&
		in.DiskBytes >= in.MinDiskBytes &&
		in.DiskBytes >= effectiveMin {
		return &TriggerDecision{
			Reason:    "warm_reboot_uefi_stall",
			EventName: "uefi_stall",
			DiskBytes: in.DiskBytes,
			LogMessage: fmt.Sprintf(
				"warm reboot defer — UEFI boot-manager stall detected (disk=%s stable ≥%.0fs, peak=%s) — disk-only handoff (install USB likely confusing UEFI)",
				FmtDiskBytes(in.DiskBytes), UEFIStallStableSec(), FmtDiskBytes(in.PeakDiskBytes),
			),
		}
	}
	if deferAge >= in.MinDeferSec && warmReady && in.DiskBytes >= effectiveMin {
		return &TriggerDecision{
			Reason:    "warm_reboot_disk_plateau",
			EventName: "plateau",
			DiskBytes: in.DiskBytes,
			LogMessage: fmt.Sprintf(
				"warm reboot defer — disk plateau after %.0fs defer (disk=%s, effective_min=%s) — disk-only handoff (install USB likely confusing UEFI boot manager)",
				in.MinDeferSec, FmtDiskBytes(in.DiskBytes), FmtDiskBytes(effectiveMin),
			),
		}
	}
	if deferAge >= in.ForceCapSec && in.DiskBytes >= in.MinDiskBytes {
		return &TriggerDecision{
			Reason:    "warm_reboot_force_cap",
			EventName: "force_cap",
			DiskBytes: in.DiskBytes,
			LogMessage: fmt.Sprintf(
				"warm reboot defer — force handoff after %.0fs cap (disk=%s) — preventing UEFI install stall",
				in.ForceCapSec, FmtDiskBytes(in.DiskBytes),
			),
		}
	}
	return nil
}

func FmtDiskBytes(n int64) string {
	if n >= giB {
		return fmt.Sprintf("%.2f GiB", float64(n)/float64(giB))
	}
	if n >= 1024*1024 {
		return fmt.Sprintf("%.0f MiB", float64(n)/float64(1024*1024))
	}
	return fmt.Sprintf("%d B", n)
}

func gibEnv(key string, defaultGiB, floorGiB float64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	gib := defaultGiB
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			gib = v
		}
	}
	floor := int64(floorGiB * float64(giB))
	return maxInt64(floor, int64(gib*float64(giB)))
}

func envFloatMax(key string, fallback, min float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return math.Max(min, v)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
