package setup

import (
	"strings"
	"time"
)

// Some Windows hosts stay loaded for minutes after their work ended: the servicing
// stack (TrustedInstaller, TiWorker) idles for two minutes after every session, even
// a read-only update scan, and the Windows Installer service does the same after an
// MSI. Their presence says nothing; whether they use CPU or disk does.
var lingeringHostProcesses = map[string]bool{
	"trustedinstaller.exe": true,
	"tiworker.exe":         true,
	"msiexec.exe":          true,
	"mousocoreworker.exe":  true,
}

const (
	// A resident idle host uses no CPU at all between two samples; real work uses far
	// more than this.
	activeCPUDelta = 50 * time.Millisecond
	activeIODelta  = 256 << 10 // bytes read + written + other
)

// procUsage is the cumulative CPU time and I/O volume of one process.
type procUsage struct {
	cpu time.Duration
	io  uint64
}

// activityTracker tells working processes from resident idle ones by comparing two
// consecutive samples.
type activityTracker struct {
	last map[uint32]procUsage
}

// active reports whether pid did measurable work since the previous sample. Unknown
// counts as working: a process seen for the first time (it has just been started), one
// whose counters went backwards (the id was reused) and one that cannot be measured.
func (t *activityTracker) active(pid uint32, now procUsage, measured bool) bool {
	if t.last == nil {
		t.last = map[uint32]procUsage{}
	}
	prev, seen := t.last[pid]
	if !measured {
		delete(t.last, pid)
		return true
	}
	t.last[pid] = now
	if !seen || now.cpu < prev.cpu || now.io < prev.io {
		return true
	}
	return now.cpu-prev.cpu >= activeCPUDelta || now.io-prev.io >= activeIODelta
}

// forget drops processes that are gone, so a reused id starts as new.
func (t *activityTracker) forget(alive map[uint32]bool) {
	for pid := range t.last {
		if !alive[pid] {
			delete(t.last, pid)
		}
	}
}

// isWorkLabel reports whether a busy label names work that is in progress, as
// opposed to overall CPU load or a "reboot needed" registry flag. Only work should
// delay a reboot: a reboot is how the flags are cleared, and Windows shuts background
// scans down cleanly.
func isWorkLabel(label string) bool {
	l := strings.ToLower(label)
	if strings.HasPrefix(l, "cpu ") {
		return false
	}
	for _, flag := range []string{"reboot pending", "reboot required", "reboot in progress", "packages pending"} {
		if strings.Contains(l, flag) {
			return false
		}
	}
	return true
}

func workLabels(busy []string) []string {
	var out []string
	for _, b := range busy {
		if isWorkLabel(b) {
			out = append(out, b)
		}
	}
	return out
}

// servicingAtWork reports whether a busy list names the Windows servicing stack.
func servicingAtWork(busy []string) bool {
	for _, b := range busy {
		l := strings.ToLower(b)
		if strings.Contains(l, "trustedinstaller") || strings.Contains(l, "tiworker") || strings.Contains(l, "dism") {
			return true
		}
	}
	return false
}

// processListUnavailable is the busy label of a sample that could not read the
// process list: nothing can then be said about which hosts are loaded.
const processListUnavailable = "process list unavailable"

func processListKnown(busy []string) bool {
	for _, b := range busy {
		if b == processListUnavailable {
			return false
		}
	}
	return true
}

// probeState is the answer of one Windows Installer probe.
type probeState int

const (
	probeAbsent  probeState = iota // the probe positively saw no transaction
	probePresent                   // the probe saw a transaction in progress
	probeUnknown                   // the probe could not be read
)

// installerTransactionActive reports whether a Windows Installer transaction runs,
// from the _MSIExecute mutex and the Installer\InProgress key. A probe that cannot be
// read counts as a transaction: the quiet signal lets the host restart Windows and
// start the next install, so in doubt the guest is busy. A key left behind by a
// crashed install keeps a running msiexec busy; the host's quiet wait has its own
// time limit (FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC), so this delays, never blocks.
func installerTransactionActive(mutex, inProgressKey probeState) bool {
	return mutex != probeAbsent || inProgressKey != probeAbsent
}

// msiexecAtWork reports whether a running msiexec must count as work even when it
// uses no CPU or I/O itself: while an install transaction is open, or while one of
// its child processes (an EXE custom action, a bundle) still runs.
func msiexecAtWork(transaction, liveChild bool) bool {
	return transaction || liveChild
}

// procInfo is one entry of the process list: its id, its parent's id, and its
// creation time (zero when it could not be read).
type procInfo struct {
	pid, parent uint32
	created     time.Time
}

// parentsWithLiveChild returns the ids of the given parents that have a running child.
// Windows reuses process ids and keeps a dead parent's id in its orphans, so a child
// only counts when it was created after the parent. An unknown creation time counts
// as a child: in doubt the parent is busy.
func parentsWithLiveChild(procs []procInfo, parents map[uint32]bool) map[uint32]bool {
	created := map[uint32]time.Time{}
	for _, p := range procs {
		if parents[p.pid] {
			created[p.pid] = p.created
		}
	}
	out := map[uint32]bool{}
	for _, p := range procs {
		if p.parent == 0 || p.parent == p.pid || !parents[p.parent] {
			continue
		}
		pc := created[p.parent]
		if pc.IsZero() || p.created.IsZero() || !p.created.Before(pc) {
			out[p.parent] = true
		}
	}
	return out
}

// processVerdict is how one listed process counts in a quiescence sample.
type processVerdict int

const (
	verdictIgnored  processVerdict = iota // not a process that means work
	verdictBusy                           // working
	verdictResident                       // loaded but idle
)

// classifyProcess decides how a process counts. msiexec with an open transaction or a
// live child is busy without looking at its own CPU or I/O. A lingering host is
// resident while active() says it is idle; active is only called for those hosts.
// known says whether the name is in the busy-process list.
func classifyProcess(name string, known, transaction, liveChild bool, active func() bool) processVerdict {
	if !known {
		return verdictIgnored
	}
	if name == "msiexec.exe" && msiexecAtWork(transaction, liveChild) {
		return verdictBusy
	}
	if lingeringHostProcesses[name] && !active() {
		return verdictResident
	}
	return verdictBusy
}
