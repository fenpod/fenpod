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
