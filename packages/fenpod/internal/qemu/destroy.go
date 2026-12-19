package qemu

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type DestroyResult struct {
	VMDir   string
	Stopped bool
	Removed bool
	Message string
}

// StopVM sends SIGTERM (or SIGKILL if force) to the qemu.pid process.
func StopVM(vmName string, force bool) error {
	vmDir, err := VMDir(vmName)
	if err != nil {
		return err
	}
	pidFile := PidFilePath(vmDir)
	pid, err := ReadPID(pidFile)
	if err != nil {
		// No pidfile — still refuse if QMP answers (orphan QEMU / stolen pidfile).
		return ensureStoppedWithoutPidfile(vmName, vmDir)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		_ = os.Remove(pidFile)
		return ensureStoppedWithoutPidfile(vmName, vmDir)
	}
	if !force {
		_ = proc.Signal(syscall.SIGTERM)
		if waitProcessGone(pid, stopTermWait) {
			return clearPidFileIfStopped(vmName, vmDir, pidFile, pid)
		}
	}
	// A killed process always ends, but not at once: QEMU in the middle of disk
	// I/O (the host still writing out a large file, for instance) only goes when
	// that I/O returns. Waiting costs nothing when it is quick.
	_ = proc.Signal(syscall.SIGKILL)
	waitProcessGone(pid, stopKillWait)
	// Never drop qemu.pid while the process still lives — callers (disk-only handoff)
	// would Spawn a second QEMU and MarkInstallMediaGone against a twin install VM.
	return clearPidFileIfStopped(vmName, vmDir, pidFile, pid)
}

// How long StopVM waits for QEMU to end after asking (SIGTERM) and after
// killing it (SIGKILL). Variables so tests can shorten them.
var (
	stopTermWait = 5 * time.Second
	stopKillWait = 30 * time.Second
)

// waitProcessGone reports whether pid ended within d.
func waitProcessGone(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if !processAlive(pid) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func clearPidFileIfStopped(vmName, vmDir, pidFile string, pid int) error {
	if processAlive(pid) {
		return fmt.Errorf("VM %q still running (pid %d) after stop", vmName, pid)
	}
	// Dead/wrong pidfile must not clear sockets while another QEMU still answers QMP
	// (stale pid + orphan install VM → disk-only Spawn twins).
	deadline := time.Now().Add(2 * time.Second)
	for {
		if !qmpSocketLive(ControlSocketPath(vmDir)) && !qmpSocketLive(MonitorSocketPath(vmDir)) {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("VM %q pid %d is dead but QMP still answers — refuse stop/disk-only (stale pidfile / orphan QEMU?)", vmName, pid)
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = os.Remove(pidFile)
	_ = os.Remove(MonitorSocketPath(vmDir))
	_ = os.Remove(ControlSocketPath(vmDir))
	return nil
}

// ensureStoppedWithoutPidfile clears stale sockets only when QMP is dead. A live QMP
// with no qemu.pid means an orphan QEMU — fail closed so disk-only Spawn cannot twin.
func ensureStoppedWithoutPidfile(vmName, vmDir string) error {
	if qmpSocketLive(ControlSocketPath(vmDir)) || qmpSocketLive(MonitorSocketPath(vmDir)) {
		return fmt.Errorf("VM %q has no qemu.pid but QMP still answers — refuse stop/disk-only (orphan QEMU?)", vmName)
	}
	_ = os.Remove(MonitorSocketPath(vmDir))
	_ = os.Remove(ControlSocketPath(vmDir))
	return nil
}

// DestroyVM stops QEMU and removes ~/.fenpod/qemu/<name>/.
// Requires confirm=true — Go CLI never interactive-confirms.
func DestroyVM(vmName string, confirm bool) (DestroyResult, error) {
	if !confirm {
		return DestroyResult{}, fmt.Errorf(
			"destroy-vm refuses without --confirm (would delete ~/.fenpod/qemu/%s/)",
			vmName,
		)
	}
	if vmName == "" {
		return DestroyResult{}, fmt.Errorf("vm_name required")
	}
	vmDir, err := VMDir(vmName)
	if err != nil {
		return DestroyResult{}, err
	}
	if err := StopVM(vmName, true); err != nil {
		return DestroyResult{VMDir: vmDir}, err
	}
	st, err := os.Stat(vmDir)
	if err != nil {
		if os.IsNotExist(err) {
			return DestroyResult{
				VMDir: vmDir, Stopped: true, Removed: false,
				Message: fmt.Sprintf("VM %q already absent (%s)", vmName, vmDir),
			}, nil
		}
		return DestroyResult{VMDir: vmDir, Stopped: true}, err
	}
	if !st.IsDir() {
		return DestroyResult{}, fmt.Errorf("vm path is not a directory: %s", vmDir)
	}
	if err := os.RemoveAll(vmDir); err != nil {
		return DestroyResult{VMDir: vmDir, Stopped: true}, fmt.Errorf("remove %s: %w", vmDir, err)
	}
	// Keep parent ~/.fenpod/qemu if empty — do not touch siblings.
	_ = filepath.Dir(vmDir)
	return DestroyResult{
		VMDir: vmDir, Stopped: true, Removed: true,
		Message: fmt.Sprintf("destroyed QEMU VM %q (%s)", vmName, vmDir),
	}, nil
}
