package automate

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func fakeClock() (nowFn func() time.Time, sleepFn func(time.Duration), advance func(time.Duration)) {
	var ms atomic.Int64
	nowFn = func() time.Time {
		return time.UnixMilli(ms.Load())
	}
	sleepFn = func(d time.Duration) {
		if d > 0 {
			ms.Add(d.Milliseconds())
		}
	}
	advance = func(d time.Duration) {
		ms.Add(d.Milliseconds())
	}
	return nowFn, sleepFn, advance
}

func TestWaitGuestLoopNoResetBeforeSighting(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       100 * time.Millisecond,
		Stall:         20 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if resets.Load() != 0 {
		t.Fatalf("resets=%d want 0 before sighting", resets.Load())
	}
}

func TestWaitGuestLoopResetAfterSightingLoss(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       300 * time.Millisecond,
		Stall:         40 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			// Healthy for first few polls, then down.
			return polls.Add(1) <= 3
		},
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if resets.Load() < 1 {
		t.Fatalf("resets=%d want >=1 after sighting loss", resets.Load())
	}
	if resets.Load() > 2 {
		t.Fatalf("resets=%d want <=2", resets.Load())
	}
}

func TestWaitGuestLoopReadySucceeds(t *testing.T) {
	now, sleep, _ := fakeClock()
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		Stall:         45 * time.Second,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return true },
		Health:        func(string) bool { return true },
		Now:           now,
		Sleep:         sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg == "" {
		t.Fatal("empty message")
	}
}

func TestWaitGuestLoopRespectsResetMax(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       500 * time.Millisecond,
		Stall:         20 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			return polls.Add(1) <= 2
		},
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if resets.Load() != 2 {
		t.Fatalf("resets=%d want 2", resets.Load())
	}
}

func TestWaitGuestLoopExtendsForSetupComplete(t *testing.T) {
	now, sleep, _ := fakeClock()
	var polls atomic.Int32
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:            "/vm",
		Timeout:          100 * time.Millisecond,
		SetupCompleteMax: 400 * time.Millisecond,
		Stall:            time.Hour,
		PollInterval:     20 * time.Millisecond,
		ProgressEvery:    -1,
		Ready: func(string, time.Duration) bool {
			return polls.Load() > 12
		},
		Health: func(string) bool { return true },
		ReadyDetail: func(string) string {
			polls.Add(1)
			return "SetupComplete in progress"
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil {
		t.Fatalf("expected soft-extend success: %v", err)
	}
	if msg == "" {
		t.Fatal("empty message")
	}
}

func TestWaitGuestLoopExtendsForVisualInstall(t *testing.T) {
	now, sleep, _ := fakeClock()
	var polls atomic.Int32
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:            "/vm",
		Timeout:          100 * time.Millisecond,
		SetupCompleteMax: 400 * time.Millisecond,
		Stall:            time.Hour,
		PollInterval:     20 * time.Millisecond,
		ProgressEvery:    40 * time.Millisecond,
		Ready: func(string, time.Duration) bool {
			return polls.Load() > 12
		},
		Health: func(string) bool { return false },
		ReadyDetail: func(string) string {
			polls.Add(1)
			return "waiting"
		},
		VisualInspect: func(string, string) visualVerdict {
			return visualVerdict{Phase: "win_setup_installing", Confidence: 0.8, ExtendWait: true}
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil {
		t.Fatalf("expected visual soft-extend success: %v", err)
	}
	if msg == "" {
		t.Fatal("empty message")
	}
}

func TestWaitGuestLoopEmitsProgress(t *testing.T) {
	now, sleep, _ := fakeClock()
	var ticks atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       250 * time.Millisecond,
		Stall:         time.Hour,
		ResetMax:      0,
		PollInterval:  50 * time.Millisecond,
		ProgressEvery: 100 * time.Millisecond,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		Now:           now,
		Sleep:         sleep,
		OnProgress: func(elapsed time.Duration, health, ready bool, detail string) {
			ticks.Add(1)
		},
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if ticks.Load() < 2 {
		t.Fatalf("progress ticks=%d want >=2", ticks.Load())
	}
}

func TestWaitGuestLoopVisualCheckAbortsOnProgress(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		Stall:         time.Hour,
		PollInterval:  20 * time.Millisecond,
		ProgressEvery: 40 * time.Millisecond,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		Now:           now,
		Sleep:         sleep,
		VisualInspect: func(vmDir, reason string) visualVerdict {
			if reason == "progress" {
				return visualVerdict{Abort: errVisualAbort}
			}
			return visualVerdict{}
		},
	})
	if err == nil || err.Error() != errVisualAbort.Error() {
		t.Fatalf("err=%v want visual abort", err)
	}
}

func TestWaitGuestLoopVisualCheckBlocksReset(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       400 * time.Millisecond,
		Stall:         30 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			return polls.Add(1) <= 2
		},
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
		VisualInspect: func(vmDir, reason string) visualVerdict {
			if reason == "pre-reset" {
				return visualVerdict{Abort: errVisualAbort}
			}
			return visualVerdict{}
		},
	})
	if err == nil || err.Error() != errVisualAbort.Error() {
		t.Fatalf("err=%v want visual abort", err)
	}
	if resets.Load() != 0 {
		t.Fatalf("resets=%d want 0 when visual abort blocks reset", resets.Load())
	}
}

func TestEnsureInstallMediaNonBootableForResetFailsClosedWhenMarkersUnverifiable(t *testing.T) {
	dir := t.TempDir()
	_ = qemu.MarkInstallBootHandedOff(dir, "test")
	err := ensureInstallMediaNonBootableForReset(dir, "test")
	if err == nil || !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("err=%v want fail-closed when markers exist but QMP is down", err)
	}
}

func TestEnsureInstallMediaNonBootableForResetFailsClosedWithoutMediaProof(t *testing.T) {
	dir := t.TempDir()
	err := ensureInstallMediaNonBootableForReset(dir, "test")
	if err == nil || !strings.Contains(err.Error(), "may still be bootable") {
		t.Fatalf("err=%v want fail-closed without QMP/markers", err)
	}
}

func TestWaitGuestLoopResetFailureFailsClosed(t *testing.T) {
	now, sleep, _ := fakeClock()
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       400 * time.Millisecond,
		Stall:         30 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			return polls.Add(1) <= 2
		},
		Reset: func(string) error {
			return errString("qmp system_reset: connection refused")
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "system_reset failed") {
		t.Fatalf("err=%v want reset failure", err)
	}
}

func TestWaitGuestLoopBeforeResetBlocksBareReset(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       400 * time.Millisecond,
		Stall:         30 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			return polls.Add(1) <= 2
		},
		BeforeReset: func(string) error {
			return errString("cannot QMP reset while install media may still be bootable")
		},
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "may still be bootable") {
		t.Fatalf("err=%v want bootable-media guard", err)
	}
	if resets.Load() != 0 {
		t.Fatalf("resets=%d want 0 when BeforeReset fails", resets.Load())
	}
}

func TestWaitGuestLoopUEFIEjectBeforeReset(t *testing.T) {
	now, sleep, _ := fakeClock()
	var resets atomic.Int32
	var recovers atomic.Int32
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       400 * time.Millisecond,
		Stall:         30 * time.Millisecond,
		ResetMax:      2,
		ResetOnStall:  true,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health: func(string) bool {
			return polls.Add(1) <= 2
		},
		Reset: func(string) error {
			resets.Add(1)
			return nil
		},
		Now:   now,
		Sleep: sleep,
		VisualInspect: func(vmDir, reason string) visualVerdict {
			if reason == "pre-reset" {
				return visualVerdict{EjectAndReset: true, Phase: "uefi_boot_manager", Confidence: 0.9}
			}
			return visualVerdict{}
		},
		AfterUEFIRecover: func(string) error {
			recovers.Add(1)
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if recovers.Load() != 1 {
		t.Fatalf("recovers=%d want 1", recovers.Load())
	}
	// Soft recovery counts as the first reset; at most one bare reset afterward.
	if resets.Load() > 1 {
		t.Fatalf("resets=%d want <=1 after UEFI soft recovery", resets.Load())
	}
}

func TestWaitGuestLoopResumesInstallReboot(t *testing.T) {
	now, sleep, _ := fakeClock()
	var polls, resumes atomic.Int32
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 5 },
		Health:        func(string) bool { return false },
		InstallReboot: func(string) (string, error) {
			if resumes.Add(1) == 2 {
				return "install media removed at Windows reboot", nil
			}
			return "", nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil || msg == "" {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
	if resumes.Load() < 2 {
		t.Fatalf("install reboot hook not polled: %d", resumes.Load())
	}
}

func TestWaitGuestLoopInstallRebootLockBusyDoesNotCount(t *testing.T) {
	now, sleep, _ := fakeClock()
	var polls atomic.Int32
	var logs []string
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 4 },
		Health:        func(string) bool { return false },
		InstallReboot: func(string) (string, error) {
			return "install reboot freeze; handoff lock busy (retry)", nil
		},
		Log: func(format string, args ...any) {
			logs = append(logs, fmt.Sprintf(format, args...))
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil || msg == "" {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
	for _, line := range logs {
		if strings.Contains(line, "Windows install reboot") {
			t.Fatalf("lock-busy must not inflate installReboots: %s", line)
		}
	}
}

func TestWaitGuestLoopInstallRebootFailureIsFatal(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		InstallReboot: func(string) (string, error) {
			return "", errString("install reboot handoff: VM left frozen runstate=shutdown (disk=9 GiB): qmp device_del failed")
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "runstate=shutdown") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitGuestLoopInstallStallFailsWithRootCause(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:            "/vm",
		Timeout:          time.Hour,
		PollInterval:     time.Second,
		ProgressEvery:    -1,
		Ready:            func(string, time.Duration) bool { return false },
		Health:           func(string) bool { return false },
		DiskBytes:        func(string) int64 { return 6 << 30 },
		InstallStall:     2 * time.Minute,
		InstallHandedOff: func(string) bool { return false },
		VisualInspect: func(string, string) visualVerdict {
			return visualVerdict{Phase: "win_setup_installing", Screenshot: "/tmp/x.png", ExtendWait: true}
		},
		FirmwareTail: func(string) []string { return []string{"BdsDxe: starting Boot0001"} },
		Now:          now,
		Sleep:        sleep,
	})
	if err == nil {
		t.Fatal("expected install stall error")
	}
	for _, want := range []string{"Windows Setup stalled", "I/O has not grown for 2m", "6.0 GiB", "/tmp/x.png", "FENPOD_INSTALL_STALL_SEC", "BdsDxe: starting Boot0001"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %q in %v", want, err)
		}
	}
}

func TestWaitGuestLoopInstallStallOffAfterHandoffOrWhileGrowing(t *testing.T) {
	for name, cfg := range map[string]struct {
		handedOff bool
		grow      bool
	}{"handed-off": {handedOff: true}, "growing": {grow: true}} {
		t.Run(name, func(t *testing.T) {
			now, sleep, _ := fakeClock()
			var disk atomic.Int64
			_, err := waitGuestLoop(waitGuestConfig{
				VMDir:         "/vm",
				Timeout:       10 * time.Minute,
				PollInterval:  time.Second,
				ProgressEvery: -1,
				Ready:         func(string, time.Duration) bool { return false },
				Health:        func(string) bool { return false },
				DiskBytes: func(string) int64 {
					if cfg.grow {
						return disk.Add(1)
					}
					return disk.Load()
				},
				InstallStall:     2 * time.Minute,
				InstallHandedOff: func(string) bool { return cfg.handedOff },
				Now:              now,
				Sleep:            sleep,
			})
			if err == nil || strings.Contains(err.Error(), "stalled") {
				t.Fatalf("want plain timeout, got %v", err)
			}
		})
	}
}

func TestWaitGuestLoopHostRecoverAndActivity(t *testing.T) {
	now, sleep, _ := fakeClock()
	var recovers atomic.Int32
	var logs []string
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       200 * time.Millisecond,
		PollInterval:  20 * time.Millisecond,
		ProgressEvery: 50 * time.Millisecond,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		HostRecover: func(string, *handoff.VisualPolicy) (string, error) {
			if recovers.Add(1) == 1 {
				return "host_uefi_stall_recovery", nil
			}
			return "", nil
		},
		ActivityLine: func(string) string { return "handoff=awaiting | disk=12.00GiB" },
		Log: func(format string, args ...any) {
			logs = append(logs, format)
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if recovers.Load() < 1 {
		t.Fatal("host recover not called")
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "host recovery") {
		t.Fatalf("logs=%q", joined)
	}
}

func TestWaitGuestLoopTimeoutReportsActualElapsed(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:            "/vm",
		Timeout:          100 * time.Millisecond,
		SetupCompleteMax: time.Second,
		PollInterval:     100 * time.Millisecond,
		ProgressEvery:    100 * time.Millisecond,
		Ready:            func(string, time.Duration) bool { return false },
		Health:           func(string) bool { return false },
		VisualInspect: func(string, string) visualVerdict {
			return visualVerdict{Phase: "win_setup_installing", ExtendWait: true}
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "guest not ready after 1s (budget 1s, agent seen=false") {
		t.Fatalf("err=%v", err)
	}
}

var errVisualAbort = errString("Windows Automatic Repair detected")

type errString string

func (e errString) Error() string { return string(e) }
