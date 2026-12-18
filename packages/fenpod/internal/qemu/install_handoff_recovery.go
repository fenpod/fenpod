package qemu

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

// EnsureWarmRebootDefer records a defer + peak disk once Windows has written
// enough clusters that a later plateau should trigger host recovery. Safe to call
// every poll; the first write wins the mtime used as defer age.
func EnsureWarmRebootDefer(vmDir string, diskBytes int64) {
	if vmDir == "" || diskBytes < handoff.EjectMinDiskBytes() {
		return
	}
	if InstallMediaNonBootable(vmDir) {
		return
	}
	if !WarmRebootDeferred(vmDir) {
		WriteInstallBootLog(vmDir, fmt.Sprintf(
			"install-handoff: deferring install handoff (disk=%s, media still attached)",
			handoff.FmtDiskBytes(diskBytes),
		))
		MarkWarmRebootDeferred(vmDir, diskBytes)
		return
	}
	if ReadPeakDiskAtDefer(vmDir) < diskBytes {
		WritePeakDiskAtDefer(vmDir, diskBytes)
	}
}

// RecoverOpts is what wait-guest can observe when it asks for host recovery.
type RecoverOpts struct {
	GuestLikelyRunning bool
	// Visual is the latest wait-guest framebuffer sample (may be nil).
	Visual    *handoff.VisualPolicy
	Quiescent *handoff.Quiescent
	// ClassifyVisual, when set, takes a fresh framebuffer sample (nil = unknown).
	// Recovery strategies may call it to re-check the screen before acting.
	ClassifyVisual func() *handoff.VisualPolicy
}

// InstallStallRecovery decides whether a stalled install handoff (install medium
// still reclaiming UEFI boot) needs host action, and performs it. One value is
// created per wait so a strategy can keep state between polls.
type InstallStallRecovery interface {
	Recover(vmDir, diskPath string, opts RecoverOpts) (string, error)
}

var (
	stallRecoveryMu      sync.RWMutex
	stallRecoveryFactory func() InstallStallRecovery
)

// RegisterInstallStallRecovery replaces the default recovery strategy.
func RegisterInstallStallRecovery(f func() InstallStallRecovery) {
	stallRecoveryMu.Lock()
	defer stallRecoveryMu.Unlock()
	stallRecoveryFactory = f
}

// NewInstallStallRecovery returns the registered strategy, or the basic one.
func NewInstallStallRecovery() InstallStallRecovery {
	stallRecoveryMu.RLock()
	f := stallRecoveryFactory
	stallRecoveryMu.RUnlock()
	if f != nil {
		if r := f(); r != nil {
			return r
		}
	}
	return BasicStallRecovery{}
}

// BasicStallRecovery is the default: when the guest is not reachable and the
// disk has stopped growing for the full force-cap window after Windows wrote
// enough data, relaunch QEMU from disk only. It never acts while the guest agent
// answers, and it does not read the screen.
type BasicStallRecovery struct{}

// Recover implements InstallStallRecovery.
func (BasicStallRecovery) Recover(vmDir, diskPath string, opts RecoverOpts) (string, error) {
	if !env.InstallHandoffHostRecoveryEnabled() || InstallMediaNonBootable(vmDir) {
		return "", nil
	}
	diskB := DiskAllocatedBytes(diskPath)
	EnsureWarmRebootDefer(vmDir, diskB)
	if !WarmRebootDeferred(vmDir) || diskB < handoff.EjectMinDiskBytes() {
		return "", nil
	}
	if opts.GuestLikelyRunning || (opts.Quiescent != nil && opts.Quiescent.OK) {
		return "", nil
	}
	age, ok := WarmRebootDeferAge(vmDir, time.Now())
	if !ok || age.Seconds() < handoff.WarmForceCapSec() {
		return "", nil
	}
	if !PeakDiskStable(vmDir, time.Duration(handoff.WarmPlateauStableSec())*time.Second) {
		return "", nil
	}
	const reason = "host_force_cap_recovery"
	ok, relaunched, err := RecoverStalledInstallHandoff(vmDir, reason, false)
	if err != nil || !ok {
		return "", err
	}
	detail := reason + " (basic: disk plateau past force cap)"
	if relaunched {
		detail += "; qemu-relaunched"
	}
	return detail, nil
}

// PeakDiskStable reports that the peak-disk marker has not been rewritten for at least
// stable (disk growth updates the marker mtime via EnsureWarmRebootDefer).
func PeakDiskStable(vmDir string, stable time.Duration) bool {
	st, err := os.Stat(PeakDiskMarkerPath(vmDir))
	if err != nil {
		st, err = os.Stat(WarmRebootDeferMarkerPath(vmDir))
	}
	if err != nil {
		return false
	}
	return time.Since(st.ModTime()) >= stable
}

// RecoverStalledInstallHandoff ejects install media (soft) or relaunches disk-only.
// qemuRelaunched is true only when StopVM+StartExistingVM replaced the QEMU process
// (wait-guest must rebind the QMP event listener). Soft eject / ResetVM keep the process.
func RecoverStalledInstallHandoff(vmDir, reason string, guestLikelyRunning bool) (ok bool, qemuRelaunched bool, err error) {
	if InstallMediaNonBootable(vmDir) {
		return false, false, nil
	}
	if !tryAcquireHandoffLock(vmDir) {
		return false, false, nil
	}
	defer releaseHandoffLock(vmDir)
	if InstallMediaNonBootable(vmDir) {
		return false, false, nil
	}

	spec, err := LoadCreateVmSpec(vmDir)
	if err != nil {
		WriteInstallBootLog(vmDir, "install-handoff: host recovery ABORT — "+err.Error())
		return false, false, err
	}
	disk := DiskPath(vmDir, spec.VMName)
	diskB := DiskAllocatedBytes(disk)
	WriteInstallBootLog(vmDir, fmt.Sprintf("install-handoff: host recovery triggered (%s) disk=%d", reason, diskB))

	if guestLikelyRunning {
		if err := EjectInstallMedia(vmDir, reason); err == nil {
			// Soft eject while the install action had frozen the VM (runstate=shutdown)
			// needs a real reset+cont now that pause-on-reboot is cleared.
			// Retry query-status briefly: a single QMP blip after media is secured must
			// not fail the whole automate run (ConfirmDiskOnlyHandoff uses the same budget).
			st, stErr := queryRunStateWithRetry(vmDir, 5*time.Second)
			if stErr == nil && st == "running" {
				WriteInstallBootLog(vmDir, "install-handoff: soft handoff SUCCESS — install media ejected; QEMU unchanged")
				return true, false, nil
			}
			// Empty / non-running status is not "running" — Reset after eject from a freeze.
			if resetErr := ResetVM(vmDir); resetErr == nil {
				WriteInstallBootLog(vmDir, "install-handoff: soft handoff SUCCESS — install media ejected; ResetVM after non-running state")
				return true, false, nil
			} else {
				// Media is already gone; aborting here leaves the guest frozen and blocks
				// later HostRecover (InstallMediaNonBootable). Fall through to disk-only.
				WriteInstallBootLog(vmDir, "install-handoff: soft handoff eject ok but ResetVM failed; falling back to disk-only: "+resetErr.Error())
			}
		} else {
			WriteInstallBootLog(vmDir, "install-handoff: soft handoff QMP eject failed; falling back to disk-only relaunch")
		}
	}

	if spec.VMName == "" {
		return false, false, fmt.Errorf("host recovery: launch-spec missing vm_name")
	}
	if stopErr := StopVM(spec.VMName, true); stopErr != nil {
		WriteInstallBootLog(vmDir, "install-handoff: StopVM before disk-only relaunch: "+stopErr.Error())
		return false, false, fmt.Errorf("disk-only relaunch: StopVM: %w", stopErr)
	}
	if _, err := StartExistingVM(spec.VMName); err != nil {
		WriteInstallBootLog(vmDir, "install-handoff: host recovery FAILED")
		return false, false, err
	}
	if err := ConfirmDiskOnlyHandoff(vmDir); err != nil {
		WriteInstallBootLog(vmDir, "install-handoff: host recovery FAILED — "+err.Error())
		return false, false, err
	}
	if err := MarkInstallMediaGone(vmDir, fmt.Sprintf("%s disk_bytes=%d", reason, diskB)); err != nil {
		return false, false, err
	}
	WriteInstallBootLog(vmDir, "install-handoff: host recovery SUCCESS — disk-only QEMU started")
	return true, true, nil
}

// QEMUPidAlive reports whether the VM's recorded QEMU process is alive.
func QEMUPidAlive(vmDir string) bool {
	pid, err := ReadPID(PidFilePath(vmDir))
	if err != nil {
		return false
	}
	return processAlive(pid)
}

// TryAcquireHandoffLock takes the per-VM handoff lock (false when held elsewhere).
func TryAcquireHandoffLock(vmDir string) bool { return tryAcquireHandoffLock(vmDir) }

// ReleaseHandoffLock releases TryAcquireHandoffLock.
func ReleaseHandoffLock(vmDir string) { releaseHandoffLock(vmDir) }

// QueryRunStateWithRetry returns the QMP run state, retrying transport blips within budget.
func QueryRunStateWithRetry(vmDir string, budget time.Duration) (string, error) {
	return queryRunStateWithRetry(vmDir, budget)
}

// WarmRebootDeferLogSnippet is the install-boot.log text written when handoff is deferred.
const WarmRebootDeferLogSnippet = warmRebootDeferLogSnippet
