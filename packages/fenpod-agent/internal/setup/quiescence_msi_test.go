package setup

import (
	"testing"
	"time"
)

func TestInstallerTransactionActive(t *testing.T) {
	cases := []struct {
		mutex, key probeState
		want       bool
	}{
		{probeAbsent, probeAbsent, false},
		{probePresent, probeAbsent, true},
		{probeAbsent, probePresent, true},
		{probeUnknown, probeAbsent, true},
		{probeAbsent, probeUnknown, true},
		{probeUnknown, probeUnknown, true},
	}
	for _, c := range cases {
		if got := installerTransactionActive(c.mutex, c.key); got != c.want {
			t.Errorf("installerTransactionActive(%v, %v) = %v, want %v", c.mutex, c.key, got, c.want)
		}
	}
}

func TestMsiexecAtWork(t *testing.T) {
	cases := []struct {
		txn, child, want bool
	}{
		{false, false, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	}
	for _, c := range cases {
		if got := msiexecAtWork(c.txn, c.child); got != c.want {
			t.Errorf("msiexecAtWork(%v, %v) = %v, want %v", c.txn, c.child, got, c.want)
		}
	}
}

func TestParentsWithLiveChild(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	var zero time.Time
	parents := map[uint32]bool{100: true}
	cases := []struct {
		name   string
		procs  []procInfo
		parent uint32
		want   bool
	}{
		{"no child", []procInfo{{pid: 100, created: t0}}, 100, false},
		{"child started after", []procInfo{{pid: 100, created: t0}, {pid: 7, parent: 100, created: t0.Add(time.Second)}}, 100, true},
		{"orphan of reused pid", []procInfo{{pid: 100, created: t0}, {pid: 7, parent: 100, created: t0.Add(-time.Minute)}}, 100, false},
		{"child time unknown", []procInfo{{pid: 100, created: t0}, {pid: 7, parent: 100, created: zero}}, 100, true},
		{"parent time unknown", []procInfo{{pid: 100}, {pid: 7, parent: 100, created: t0}}, 100, true},
		{"child of other process", []procInfo{{pid: 100, created: t0}, {pid: 7, parent: 55, created: t0.Add(time.Second)}}, 100, false},
		{"self parent", []procInfo{{pid: 100, parent: 100, created: t0}}, 100, false},
	}
	for _, c := range cases {
		if got := parentsWithLiveChild(c.procs, parents)[c.parent]; got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestClassifyProcess(t *testing.T) {
	cases := []struct {
		name                       string
		known, txn, child, measure bool // measure: what active() reports
		want                       processVerdict
		wantActiveCalled           bool
	}{
		{"msiexec.exe", true, true, false, false, verdictBusy, false},
		{"msiexec.exe", true, false, true, false, verdictBusy, false},
		{"msiexec.exe", true, false, false, false, verdictResident, true},
		{"msiexec.exe", true, false, false, true, verdictBusy, true},
		{"tiworker.exe", true, true, true, false, verdictResident, true},
		{"tiworker.exe", true, false, false, true, verdictBusy, true},
		{"dism.exe", true, false, false, false, verdictBusy, false},
		{"notepad.exe", false, true, true, true, verdictIgnored, false},
	}
	for _, c := range cases {
		called := false
		active := func() bool { called = true; return c.measure }
		got := classifyProcess(c.name, c.known, c.txn, c.child, active)
		if got != c.want || called != c.wantActiveCalled {
			t.Errorf("%s txn=%v child=%v measure=%v: got %v (active called %v), want %v (%v)",
				c.name, c.txn, c.child, c.measure, got, called, c.want, c.wantActiveCalled)
		}
	}
}
