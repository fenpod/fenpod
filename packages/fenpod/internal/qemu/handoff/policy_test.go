package handoff

import (
	"os"
	"testing"
)

func giBytes(n float64) int64 {
	return int64(n * float64(giB))
}

func TestEffectivePlateauUsesPeakDisk(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_GIB", "")
	peak := giBytes(13.91)
	minDisk := 4 * giB
	effective := ResolveEffectiveWarmPlateauMinBytes(peak, minDisk, nil)
	if effective >= 15*giB || effective > peak || effective < 12*giB {
		t.Fatalf("effective=%d", effective)
	}
}

func TestEffectivePlateauFollowsARMCopyPeakBelow12GiB(t *testing.T) {
	peak := giBytes(10.67)
	minDisk := 4 * giB
	effective := ResolveEffectiveWarmPlateauMinBytes(peak, minDisk, nil)
	if effective >= 12*giB || effective > peak {
		t.Fatalf("effective=%d peak=%d", effective, peak)
	}
	maxDisk := WarmPlateauMinBytes()
	d := EvaluateWarmDeferHandoff(WarmDeferInput{
		DiskBytes:            peak,
		PeakDiskBytes:        peak,
		MinDiskBytes:         minDisk,
		WarmRebootDeferredAt: 0,
		Now:                  700,
		UEFIStallReady:       true,
		ResetGraceSec:        90,
		MinDeferSec:          600,
		MinHandoffDisk:       maxDisk,
		ForceCapSec:          9999,
	})
	if d == nil || d.Reason != "warm_reboot_uefi_stall" {
		t.Fatalf("%+v", d)
	}
}

func TestUEFIStallWaitsForWarmPlateauDefer(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_MIN_DEFER_SEC", "")
	disk := giBytes(16.82)
	d := EvaluateWarmDeferHandoff(WarmDeferInput{
		DiskBytes:      disk,
		PeakDiskBytes:  disk,
		MinDiskBytes:   4 * giB,
		Now:            250,
		UEFIStallReady: true,
		ResetGraceSec:  90,
		MinDeferSec:    600,
		MinHandoffDisk: WarmPlateauMinBytes(),
		ForceCapSec:    9999,
	})
	if d != nil {
		t.Fatalf("expected none, got %+v", d)
	}
}

func TestUEFIStallTriggersBeforeFullPlateauDefer(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_MIN_DEFER_SEC", "600")
	disk := giBytes(13.91)
	d := EvaluateWarmDeferHandoff(WarmDeferInput{
		DiskBytes:      disk,
		PeakDiskBytes:  disk,
		MinDiskBytes:   4 * giB,
		Now:            700,
		UEFIStallReady: true,
		ResetGraceSec:  90,
		MinDeferSec:    600,
		MinHandoffDisk: WarmPlateauMinBytes(),
		ForceCapSec:    9999,
	})
	if d == nil || d.Reason != "warm_reboot_uefi_stall" {
		t.Fatalf("%+v", d)
	}
}

func TestForceCapTriggersWhenPlateauNeverFires(t *testing.T) {
	disk := 5 * giB
	d := EvaluateWarmDeferHandoff(WarmDeferInput{
		DiskBytes:      disk,
		PeakDiskBytes:  disk,
		MinDiskBytes:   4 * giB,
		Now:            1100,
		ResetGraceSec:  90,
		MinDeferSec:    600,
		MinHandoffDisk: WarmPlateauMinBytes(),
		ForceCapSec:    1020,
	})
	if d == nil || d.Reason != "warm_reboot_force_cap" {
		t.Fatalf("%+v", d)
	}
}

func TestGuestPushDoesNotTriggerHandoff(t *testing.T) {
	disk := giBytes(16)
	ready := GuestReady{OK: true, Detail: "guest-push"}
	d := EvaluateWarmDeferHandoff(WarmDeferInput{
		DiskBytes:      disk,
		PeakDiskBytes:  disk,
		MinDiskBytes:   4 * giB,
		Now:            200,
		GuestReady:     &ready,
		ResetGraceSec:  90,
		MinDeferSec:    600,
		MinHandoffDisk: WarmPlateauMinBytes(),
		ForceCapSec:    9999,
	})
	if d != nil {
		t.Fatalf("expected none, got %+v", d)
	}
}

func warmDefer(over WarmDeferInput) *TriggerDecision {
	disk := giBytes(19.33)
	in := WarmDeferInput{
		DiskBytes:          disk,
		PeakDiskBytes:      disk,
		MinDiskBytes:       4 * giB,
		Now:                200,
		GuestLikelyRunning: true,
		ResetGraceSec:      90,
		MinDeferSec:        600,
		MinHandoffDisk:     WarmPlateauMinBytes(),
		ForceCapSec:        1020,
	}
	if over.Now != 0 {
		in.Now = over.Now
	}
	if over.GuestQuiescent != nil {
		in.GuestQuiescent = over.GuestQuiescent
	}
	return EvaluateWarmDeferHandoff(in)
}

func TestGuestQuiescentTriggersHandoffBeforeForceCap(t *testing.T) {
	q := Quiescent{OK: true, Detail: "setup complete, quiet for 75s"}
	d := warmDefer(WarmDeferInput{GuestQuiescent: &q})
	if d == nil || d.Reason != "guest_quiescent" {
		t.Fatalf("%+v", d)
	}
}

func TestGuestBusyKeepsWaitingForForceCap(t *testing.T) {
	q := Quiescent{OK: false, Detail: "windows servicing (TiWorker) (tiworker.exe)"}
	d := warmDefer(WarmDeferInput{GuestQuiescent: &q})
	if d != nil {
		t.Fatalf("%+v", d)
	}
}

func TestGuestQuiescentIgnoredDuringResetGrace(t *testing.T) {
	q := Quiescent{OK: true, Detail: "setup complete, quiet for 75s"}
	d := warmDefer(WarmDeferInput{Now: 30, GuestQuiescent: &q})
	if d != nil {
		t.Fatalf("%+v", d)
	}
}

func TestQuietMinSecFloor(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_QUIET_SEC", "")
	if QuietMinSec() != 60 {
		t.Fatalf("%v", QuietMinSec())
	}
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_QUIET_SEC", "5")
	if QuietMinSec() != 15 {
		t.Fatalf("%v", QuietMinSec())
	}
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_QUIET_SEC", "90")
	if QuietMinSec() != 90 {
		t.Fatalf("%v", QuietMinSec())
	}
}

func TestGuestQuiescenceVerdict(t *testing.T) {
	ok := map[string]any{"windowsSetupComplete": true, "quiet": true, "quietForSeconds": 90}
	ready, _ := GuestQuiescenceVerdict(ok, 60)
	if !ready {
		t.Fatal("expected ready")
	}
	ready, _ = GuestQuiescenceVerdict(nil, 60)
	if ready {
		t.Fatal("nil should wait")
	}
	short := map[string]any{"windowsSetupComplete": true, "quiet": true, "quietForSeconds": 20}
	ready, _ = GuestQuiescenceVerdict(short, 60)
	if ready {
		t.Fatal("short quiet")
	}
	incomplete := map[string]any{"windowsSetupComplete": false, "quiet": true, "quietForSeconds": 90}
	ready, _ = GuestQuiescenceVerdict(incomplete, 60)
	if ready {
		t.Fatal("setup incomplete")
	}
	busy := map[string]any{
		"windowsSetupComplete": true,
		"quiet":                true,
		"quietForSeconds":      90,
	}
	busy["quiet"] = false
	busy["busy"] = []any{"defender scan/update (mpcmdrun.exe)"}
	ready, detail := GuestQuiescenceVerdict(busy, 60)
	if ready || detail != "defender scan/update (mpcmdrun.exe)" {
		t.Fatalf("ready=%v detail=%s", ready, detail)
	}
}

func TestMain(m *testing.M) {
	os.Unsetenv("FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_GIB")
	os.Unsetenv("FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_MIN_DEFER_SEC")
	os.Exit(m.Run())
}
