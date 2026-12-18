package automate

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

func TestWaitGuestLoopQMPPanicIsFatal(t *testing.T) {
	now, sleep, _ := fakeClock()
	events := make(chan qmp.Event, 1)
	events <- qmp.Event{Name: "GUEST_PANICKED", Reason: "guest-panic"}
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Hour,
		PollInterval:  time.Second,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		QMPEvents:     events,
		Now:           now,
		Sleep:         sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "guest panicked") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitGuestLoopQMPGuestRebootTriggersInstallReboot(t *testing.T) {
	now, sleep, _ := fakeClock()
	events := make(chan qmp.Event, 1)
	events <- qmp.Event{Name: "SHUTDOWN", Guest: true, Reason: "guest-reset"}
	var resumes atomic.Int32
	var polls atomic.Int32
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 3 },
		Health:        func(string) bool { return false },
		InstallReboot: func(string) (string, error) {
			resumes.Add(1)
			return "install media removed", nil
		},
		QMPEvents: events,
		Now:       now,
		Sleep:     sleep,
	})
	if err != nil || msg == "" {
		t.Fatalf("msg=%q err=%v", msg, err)
	}
	if resumes.Load() < 1 {
		t.Fatalf("expected InstallReboot from QMP event, got %d", resumes.Load())
	}
}

func TestWaitGuestLoopDiskIOBytesDrivesStall(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:            "/vm",
		Timeout:          time.Hour,
		PollInterval:     time.Second,
		ProgressEvery:    -1,
		Ready:            func(string, time.Duration) bool { return false },
		Health:           func(string) bool { return false },
		DiskBytes:        func(string) int64 { return 8 << 30 },
		DiskIOBytes:      func(string) int64 { return 100 }, // flat I/O → stall
		InstallStall:     2 * time.Minute,
		InstallHandedOff: func(string) bool { return false },
		VisualInspect: func(string, string) visualVerdict {
			return visualVerdict{Phase: "win_setup_installing", Screenshot: "/tmp/io.png"}
		},
		Now:   now,
		Sleep: sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "I/O has not grown") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitGuestLoopDiskIOProbeGapDoesNotMixFileSize(t *testing.T) {
	now, sleep, _ := fakeClock()
	var ioCalls atomic.Int32
	// Flat DiskBytes at 8GiB would false-stall in <2m if mixed into the I/O series
	// during a QMP gap. Gaps return -1 and must slide the stall clock instead.
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       5 * time.Minute,
		PollInterval:  time.Second,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return ioCalls.Load() > 200 },
		Health:        func(string) bool { return false },
		DiskBytes:     func(string) int64 { return 8 << 30 },
		DiskIOBytes: func(string) int64 {
			n := ioCalls.Add(1)
			if n < 3 {
				return 1000
			}
			if n < 180 {
				return -1 // multi-minute QMP gap while file size is huge/flat
			}
			return 1000 + int64(n) // resume growing
		},
		InstallStall:     2 * time.Minute,
		InstallHandedOff: func(string) bool { return false },
		Now:              now,
		Sleep:            sleep,
	})
	if err != nil {
		t.Fatalf("probe gaps must not false-stall via DiskBytes; got %v", err)
	}
}

func TestWaitGuestLoopFailsOnPausedRunState(t *testing.T) {
	now, sleep, _ := fakeClock()
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       time.Hour,
		PollInterval:  time.Second,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return false },
		Health:        func(string) bool { return false },
		RunState:      func(string) string { return "paused" },
		Now:           now,
		Sleep:         sleep,
	})
	if err == nil || !strings.Contains(err.Error(), "runstate=paused") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitGuestLoopRebindsQMPEventsWhenStreamEnds(t *testing.T) {
	now, sleep, _ := fakeClock()
	var binds atomic.Int32
	events := make(chan qmp.Event)
	close(events) // listener died without host recovery
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       5 * time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 3 },
		Health:        func(string) bool { return false },
		QMPEvents:     events,
		RebindQMPEvents: func() <-chan qmp.Event {
			binds.Add(1)
			return make(chan qmp.Event)
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	if binds.Load() < 1 {
		t.Fatalf("expected RebindQMPEvents after stream end, got %d", binds.Load())
	}
}

func TestWaitGuestLoopRebindsQMPEventsAfterHostRecover(t *testing.T) {
	now, sleep, _ := fakeClock()
	var binds atomic.Int32
	events := make(chan qmp.Event) // stays open until host recovery
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       5 * time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 5 },
		Health:        func(string) bool { return false },
		QMPEvents:     events,
		RebindQMPEvents: func() <-chan qmp.Event {
			binds.Add(1)
			return make(chan qmp.Event)
		},
		HostRecover: func(string, *handoff.VisualPolicy) (string, error) {
			if binds.Load() == 0 {
				return "host_uefi_stall_recovery (…); qemu-relaunched", nil
			}
			return "", nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	if binds.Load() < 1 {
		t.Fatalf("expected RebindQMPEvents after disk-only host recovery, got %d", binds.Load())
	}
}

func TestWaitGuestLoopSkipsQMPRebindAfterSoftHostRecover(t *testing.T) {
	now, sleep, _ := fakeClock()
	var binds atomic.Int32
	events := make(chan qmp.Event)
	var polls atomic.Int32
	_, err := waitGuestLoop(waitGuestConfig{
		VMDir:         "/vm",
		Timeout:       5 * time.Second,
		PollInterval:  10 * time.Millisecond,
		ProgressEvery: -1,
		Ready:         func(string, time.Duration) bool { return polls.Add(1) > 5 },
		Health:        func(string) bool { return false },
		QMPEvents:     events,
		RebindQMPEvents: func() <-chan qmp.Event {
			binds.Add(1)
			return make(chan qmp.Event)
		},
		HostRecover: func(string, *handoff.VisualPolicy) (string, error) {
			if polls.Load() == 1 {
				// Realistic soft detail: Assess often appends "without disk-only relaunch".
				return "host_guest_quiescent_recovery (guest_quiescent: …; install-boot.log: warm defer without disk-only relaunch)", nil
			}
			return "", nil
		},
		Now:   now,
		Sleep: sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	if binds.Load() != 0 {
		t.Fatalf("soft host recovery must not rebind QMP events, got %d", binds.Load())
	}
}

func TestHostRecoverRelaunchedQEMUMatcher(t *testing.T) {
	if !hostRecoverRelaunchedQEMU("host_force_cap_recovery (…); qemu-relaunched") {
		t.Fatal("qemu-relaunched must rebind")
	}
	if !hostRecoverRelaunchedQEMU("unstick after media handoff (disk-only relaunch)") {
		t.Fatal("disk-only relaunch must rebind")
	}
	if hostRecoverRelaunchedQEMU("host_guest_quiescent_recovery (warm defer without disk-only relaunch)") {
		t.Fatal("Assess 'without disk-only relaunch' must not rebind")
	}
}
