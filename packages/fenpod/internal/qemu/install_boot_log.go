package qemu

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	installBootLogName        = "install-boot.log"
	warmRebootDeferMarkerName = ".fenpod-install-handoff-warm-reboot"
	peakDiskMarkerName        = ".fenpod-install-handoff-peak-disk"
	warmRebootDeferLogSnippet = "deferring install handoff"
	handoffLockName           = ".fenpod-install-handoff-active.lock"
)

// InstallBootLogPath is the per-VM host journal for install/eject/handoff events.
func InstallBootLogPath(vmDir string) string {
	return filepath.Join(vmDir, installBootLogName)
}

func WarmRebootDeferMarkerPath(vmDir string) string {
	return filepath.Join(vmDir, warmRebootDeferMarkerName)
}

func PeakDiskMarkerPath(vmDir string) string {
	return filepath.Join(vmDir, peakDiskMarkerName)
}

func HandoffLockPath(vmDir string) string {
	return filepath.Join(vmDir, handoffLockName)
}

// WriteInstallBootLog appends one UTC line. Failures are ignored so diagnostics
// never abort the install path.
func WriteInstallBootLog(vmDir, message string) {
	if vmDir == "" || strings.TrimSpace(message) == "" {
		return
	}
	_ = os.MkdirAll(vmDir, 0o755)
	line := time.Now().UTC().Format(time.RFC3339) + " " + strings.TrimSpace(message) + "\n"
	f, err := os.OpenFile(InstallBootLogPath(vmDir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
	if strings.Contains(message, warmRebootDeferLogSnippet) {
		MarkWarmRebootDeferred(vmDir, 0)
	}
}

// ReadInstallBootLogTail returns the last maxLines non-empty lines.
func ReadInstallBootLogTail(vmDir string, maxLines int) []string {
	raw, err := os.ReadFile(InstallBootLogPath(vmDir))
	if err != nil {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(string(raw), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

func WritePeakDiskAtDefer(vmDir string, diskBytes int64) {
	if vmDir == "" || diskBytes <= 0 {
		return
	}
	_ = os.MkdirAll(vmDir, 0o755)
	_ = os.WriteFile(PeakDiskMarkerPath(vmDir), []byte(strconv.FormatInt(diskBytes, 10)+"\n"), 0o644)
}

func ReadPeakDiskAtDefer(vmDir string) int64 {
	raw, err := os.ReadFile(PeakDiskMarkerPath(vmDir))
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// MarkWarmRebootDeferred records that install media stayed attached through a
// Windows reboot (ARM/HVF often never emits QEMU SHUTDOWN).
func MarkWarmRebootDeferred(vmDir string, peakDiskBytes int64) {
	if vmDir == "" {
		return
	}
	_ = os.MkdirAll(vmDir, 0o755)
	_ = os.WriteFile(WarmRebootDeferMarkerPath(vmDir), []byte("deferred\n"), 0o644)
	if peakDiskBytes > 0 {
		WritePeakDiskAtDefer(vmDir, peakDiskBytes)
	}
}

func WarmRebootDeferred(vmDir string) bool {
	if st, err := os.Stat(WarmRebootDeferMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return true
	}
	return SyncWarmRebootDeferred(vmDir)
}

// SyncWarmRebootDeferred promotes a defer line from install-boot.log into the marker.
func SyncWarmRebootDeferred(vmDir string) bool {
	if st, err := os.Stat(WarmRebootDeferMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return true
	}
	raw, err := os.ReadFile(InstallBootLogPath(vmDir))
	if err != nil || !strings.Contains(string(raw), warmRebootDeferLogSnippet) {
		return false
	}
	MarkWarmRebootDeferred(vmDir, 0)
	return true
}

func WarmRebootDeferAge(vmDir string, now time.Time) (time.Duration, bool) {
	st, err := os.Stat(WarmRebootDeferMarkerPath(vmDir))
	if err != nil {
		return 0, false
	}
	return now.Sub(st.ModTime()), true
}

func tryAcquireHandoffLock(vmDir string) bool {
	path := HandoffLockPath(vmDir)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err == nil {
		_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
		_ = f.Close()
		return true
	}
	// Stale lock from a killed wait-guest / host-recovery process: reclaim if PID is dead.
	if !os.IsExist(err) {
		return false
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		return false
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if convErr != nil || pid <= 0 {
		_ = os.Remove(path)
	} else if processAlive(pid) {
		return false
	} else {
		_ = os.Remove(path)
	}
	f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	_ = f.Close()
	return true
}

func releaseHandoffLock(vmDir string) {
	_ = os.Remove(HandoffLockPath(vmDir))
}
