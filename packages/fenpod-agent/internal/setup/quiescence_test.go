package setup

import (
	"testing"
	"time"
)

func TestQuiescenceTrackerAccumulatesQuietTime(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	idle := quiescenceSample{setupComplete: true, cpuBusy: 3}

	if q := tr.observe(idle, t0); !q.Quiet || q.QuietForSeconds != 0 {
		t.Fatalf("first idle sample: %+v", q)
	}
	if q := tr.observe(idle, t0.Add(40*time.Second)); !q.Quiet || q.QuietForSeconds != 40 {
		t.Fatalf("want quiet for 40s, got %+v", q)
	}
}

func TestQuiescenceTrackerResetsOnBackgroundWork(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	idle := quiescenceSample{setupComplete: true, cpuBusy: 3}
	tr.observe(idle, t0)
	tr.observe(idle, t0.Add(60*time.Second))

	busy := quiescenceSample{setupComplete: true, cpuBusy: 3, busy: []string{"windows servicing (TiWorker) (tiworker.exe)"}}
	if q := tr.observe(busy, t0.Add(65*time.Second)); q.Quiet || q.QuietForSeconds != 0 || len(q.Busy) != 1 {
		t.Fatalf("servicing must reset quiet: %+v", q)
	}
	if q := tr.observe(idle, t0.Add(70*time.Second)); !q.Quiet || q.QuietForSeconds != 0 {
		t.Fatalf("quiet time must restart from zero: %+v", q)
	}
}

func TestQuiescenceTrackerBusyReasons(t *testing.T) {
	cases := []struct {
		name   string
		sample quiescenceSample
		reason string
	}{
		{"setup running", quiescenceSample{setupComplete: false, cpuBusy: 1}, "windows setup not complete"},
		{"cpu busy", quiescenceSample{setupComplete: true, cpuBusy: 80}, "cpu busy 80%"},
		{"cpu unknown", quiescenceSample{setupComplete: true, cpuBusy: -1}, "cpu sample pending"},
	}
	for _, tc := range cases {
		var tr quiescenceTracker
		q := tr.observe(tc.sample, time.Unix(1000, 0))
		if q.Quiet || len(q.Busy) != 1 || q.Busy[0] != tc.reason {
			t.Errorf("%s: got %+v, want busy=[%q]", tc.name, q, tc.reason)
		}
	}
}

func TestIsWindowsSetupImage(t *testing.T) {
	windowsSetup := []string{
		`C:\Windows\System32\oobe\Setup.exe`,
		`C:\$WINDOWS.~BT\Sources\SetupHost.exe`,
		`D:\sources\setup.exe`,
		"", // unreadable path: assume Windows Setup
	}
	for _, p := range windowsSetup {
		if !isWindowsSetupImage(p) {
			t.Errorf("%q should count as Windows Setup", p)
		}
	}
	other := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\129.0.2792.52\Installer\setup.exe`,
		`C:\Users\FenpodVm\AppData\Local\Temp\vendor\setup.exe`,
	}
	for _, p := range other {
		if isWindowsSetupImage(p) {
			t.Errorf("%q is not Windows Setup", p)
		}
	}
}

func TestActivityTrackerTellsIdleHostsFromWorkingOnes(t *testing.T) {
	var tr activityTracker
	const pid = 4242
	if !tr.active(pid, procUsage{cpu: time.Second, io: 1 << 20}, true) {
		t.Fatal("a process seen for the first time counts as working")
	}
	if tr.active(pid, procUsage{cpu: time.Second, io: 1 << 20}, true) {
		t.Fatal("no CPU and no I/O since the last sample is idle")
	}
	if tr.active(pid, procUsage{cpu: time.Second + 10*time.Millisecond, io: 1<<20 + 4096}, true) {
		t.Fatal("a few milliseconds and a few kilobytes are housekeeping, not work")
	}
	if !tr.active(pid, procUsage{cpu: 2 * time.Second, io: 1<<20 + 4096}, true) {
		t.Fatal("a second of CPU is work")
	}
	if !tr.active(pid, procUsage{cpu: 2 * time.Second, io: 8 << 20}, true) {
		t.Fatal("megabytes of I/O are work")
	}
	if !tr.active(pid, procUsage{}, false) {
		t.Fatal("a process that cannot be measured counts as working")
	}
	if !tr.active(pid, procUsage{cpu: 2 * time.Second, io: 8 << 20}, true) {
		t.Fatal("after a failed measurement the next sample starts over as working")
	}
}

func TestActivityTrackerTreatsReusedProcessIDAsNew(t *testing.T) {
	var tr activityTracker
	tr.active(7, procUsage{cpu: 5 * time.Second, io: 9 << 20}, true)
	if !tr.active(7, procUsage{cpu: time.Millisecond, io: 100}, true) {
		t.Fatal("counters that went backwards mean a new process")
	}
	tr.active(8, procUsage{cpu: time.Second}, true)
	tr.forget(map[uint32]bool{7: true})
	if !tr.active(8, procUsage{cpu: time.Second}, true) {
		t.Fatal("a forgotten process id starts over as working")
	}
}

func TestWorkQuietIgnoresCPULoadAndRebootFlags(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	loaded := quiescenceSample{setupComplete: true, cpuBusy: 60, activityBased: true,
		busy: []string{"servicing reboot pending", "windows update reboot required"}}
	tr.observe(loaded, t0)
	q := tr.observe(loaded, t0.Add(45*time.Second))
	if q.Quiet || q.QuietForSeconds != 0 {
		t.Fatalf("CPU load keeps the guest not quiet: %+v", q)
	}
	if q.WorkQuietForSeconds != 45 || !q.ActivityBased {
		t.Fatalf("want work-quiet for 45s, got %+v", q)
	}
	if q.ServicingIdleSeconds != -1 || q.TrackedForSeconds != 45 {
		t.Fatalf("no servicing seen in 45s of tracking, got %+v", q)
	}
}

func TestWorkQuietResetsOnWorkAndRemembersServicing(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	idle := quiescenceSample{setupComplete: true, cpuBusy: 2, activityBased: true,
		resident: []string{"windows servicing (TrustedInstaller) (trustedinstaller.exe)"}}
	tr.observe(idle, t0)
	if q := tr.observe(idle, t0.Add(60*time.Second)); q.WorkQuietForSeconds != 60 || !q.Quiet || len(q.Resident) != 1 {
		t.Fatalf("an idle resident host must not count as work: %+v", q)
	}
	working := quiescenceSample{setupComplete: true, cpuBusy: 2, activityBased: true,
		busy: []string{"windows servicing (TiWorker) (tiworker.exe)"}}
	if q := tr.observe(working, t0.Add(65*time.Second)); q.WorkQuietForSeconds != 0 || q.ServicingIdleSeconds != 0 {
		t.Fatalf("servicing at work resets both counters: %+v", q)
	}
	q := tr.observe(idle, t0.Add(100*time.Second))
	if q.WorkQuietForSeconds != 0 || q.ServicingIdleSeconds != 35 {
		t.Fatalf("first quiet sample after work: %+v", q)
	}
	q = tr.observe(idle, t0.Add(130*time.Second))
	if q.WorkQuietForSeconds != 30 || q.ServicingIdleSeconds != 65 {
		t.Fatalf("want work-quiet 30s, servicing idle 65s: %+v", q)
	}
	installer := quiescenceSample{setupComplete: true, cpuBusy: 2, activityBased: true,
		busy: []string{"windows installer (msiexec.exe)"}}
	q = tr.observe(installer, t0.Add(135*time.Second))
	if q.WorkQuietForSeconds != 0 || q.ServicingIdleSeconds != 70 {
		t.Fatalf("an installer is work but not servicing: %+v", q)
	}
}

func TestSetupNotCompleteIsWork(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	s := quiescenceSample{setupComplete: false, cpuBusy: 1, activityBased: true}
	tr.observe(s, t0)
	if q := tr.observe(s, t0.Add(30*time.Second)); q.WorkQuietForSeconds != 0 {
		t.Fatalf("Windows setup in progress is work: %+v", q)
	}
}

func TestInteractiveDesktopIsReported(t *testing.T) {
	var tr quiescenceTracker
	q := tr.observe(quiescenceSample{setupComplete: true, cpuBusy: 1, desktop: true}, time.Unix(1000, 0))
	if !q.InteractiveDesktop {
		t.Fatalf("desktop flag lost: %+v", q)
	}
}

func TestQuiescenceTrackerReportsServicingUnloaded(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	at := func(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }
	working := quiescenceSample{setupComplete: true, cpuBusy: 3, activityBased: true,
		busy: []string{"windows servicing (TiWorker) (tiworker.exe)"}}
	resident := quiescenceSample{setupComplete: true, cpuBusy: 3, activityBased: true,
		resident: []string{"windows servicing (TiWorker) (tiworker.exe)", "windows servicing (TrustedInstaller) (trustedinstaller.exe)"}}
	gone := quiescenceSample{setupComplete: true, cpuBusy: 3, activityBased: true}

	if q := tr.observe(working, at(0)); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("servicing at work: %+v", q)
	}
	// Loaded but idle, as between two bursts: still loaded.
	if q := tr.observe(resident, at(60)); q.ServicingUnloadedSeconds != -1 || q.ServicingIdleSeconds != 60 {
		t.Fatalf("resident servicing hosts are loaded: %+v", q)
	}
	if q := tr.observe(gone, at(120)); q.ServicingUnloadedSeconds != 0 {
		t.Fatalf("first sample without the hosts: %+v", q)
	}
	if q := tr.observe(gone, at(135)); q.ServicingUnloadedSeconds != 15 || q.ServicingIdleSeconds != 135 {
		t.Fatalf("unloaded for 15s: %+v", q)
	}
	// It comes back: the count starts again from the next unload.
	if q := tr.observe(resident, at(140)); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("loaded again: %+v", q)
	}
	if q := tr.observe(gone, at(150)); q.ServicingUnloadedSeconds != 0 {
		t.Fatalf("unloaded again: %+v", q)
	}
	// A DISM host counts as the servicing stack too.
	dism := quiescenceSample{setupComplete: true, cpuBusy: 3, activityBased: true, busy: []string{"dism (dismhost.exe)"}}
	if q := tr.observe(dism, at(155)); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("dism host loaded: %+v", q)
	}
}

func TestQuiescenceTrackerServicingUnloadedUnknown(t *testing.T) {
	var tr quiescenceTracker
	t0 := time.Unix(1000, 0)
	// The process list could not be read: nothing is known about loaded hosts.
	blind := quiescenceSample{setupComplete: true, cpuBusy: 3, activityBased: true, busy: []string{processListUnavailable}}
	if q := tr.observe(blind, t0); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("unknown process list: %+v", q)
	}
	// A sampler that cannot tell idle hosts from working ones says nothing either.
	old := quiescenceSample{setupComplete: true, cpuBusy: 3}
	if q := tr.observe(old, t0.Add(5*time.Second)); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("presence-based sampler: %+v", q)
	}
}
