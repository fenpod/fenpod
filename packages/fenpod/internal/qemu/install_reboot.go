package qemu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// RunStateInstallReboot is the QMP runstate of an install VM frozen on a guest reboot
// by -action reboot=shutdown,shutdown=pause.
const RunStateInstallReboot = "shutdown"

const installBootHandoffMarker = ".fenpod-install-boot-handoff"

// installRebootActionArgs freezes the install VM on every guest reboot, power-off, or
// pvpanic so the host can make the no-prompt install media non-bootable / inspect.
func installRebootActionArgs() []string {
	if !env.InstallHandoffEnabled() {
		return nil
	}
	return []string{"-action", "reboot=shutdown,shutdown=pause,panic=pause"}
}

// InstallBootHandoffMarkerPath is written once the install media stopped being bootable.
func InstallBootHandoffMarkerPath(vmDir string) string {
	return filepath.Join(vmDir, installBootHandoffMarker)
}

// clearInstallHandoffMarkers drops eject / handoff / guest-installed / warm-defer
// signals when bootable install media is re-attached (fresh install argv). Specialize
// USB without bootindex must not call this.
func clearInstallHandoffMarkers(vmDir string) {
	if vmDir == "" {
		return
	}
	_ = os.Remove(InstallMediaEjectedMarkerPath(vmDir))
	_ = os.Remove(InstallBootHandoffMarkerPath(vmDir))
	_ = os.Remove(GuestInstalledMarkerPath(vmDir))
	_ = os.Remove(WarmRebootDeferMarkerPath(vmDir))
	_ = os.Remove(PeakDiskMarkerPath(vmDir))
	// Prior-boot handoff-safe must not defer HostRecover / skip live ready
	// (vmDir artifact-progress and optional FENPOD_PROJECT_DIR progress copy).
	for _, path := range handoff.GuestHandoffJSONLCandidates(vmDir) {
		_ = os.Remove(path)
	}
}

// MarkInstallBootHandedOff records that install media should no longer be treated as
// the boot target (qom-set bootindex=-1, specialize continue, guest-installed).
// It does NOT write the eject marker — that must only be set when media was actually
// removed from this QEMU (soft eject) or is absent from argv (disk-only relaunch).
func MarkInstallBootHandedOff(vmDir, reason string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	if st, err := os.Stat(InstallBootHandoffMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return nil
	}
	body := fmt.Sprintf("reason=%s\nat=%s\n", strings.TrimSpace(reason), time.Now().UTC().Format(time.RFC3339))
	if err := os.WriteFile(InstallBootHandoffMarkerPath(vmDir), []byte(body), 0o644); err != nil {
		return fmt.Errorf("write install boot handoff marker: %w", err)
	}
	return nil
}

// MarkInstallMediaGone records that install media is not attached to this QEMU
// (disk-only relaunch). Writes both eject and handoff markers.
// Callers must ConfirmDiskOnlyHandoff first so markers cannot lie about a bootable ISO.
func MarkInstallMediaGone(vmDir, reason string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	if !InstallMediaEjected(vmDir) {
		body := fmt.Sprintf("reason=%s\nhandoff=disk_only\n", strings.TrimSpace(reason))
		if err := os.WriteFile(InstallMediaEjectedMarkerPath(vmDir), []byte(body), 0o644); err != nil {
			return fmt.Errorf("write eject marker: %w", err)
		}
	}
	return MarkInstallBootHandedOff(vmDir, reason)
}

// ConfirmDiskOnlyHandoff verifies the running QEMU is not booting install media before
// writing disk-only handoff markers (cmdline + live bootindex).
func ConfirmDiskOnlyHandoff(vmDir string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	if raw, err := os.ReadFile(filepath.Join(vmDir, "qemu-last-cmdline.txt")); err == nil {
		if cmdlineClearsInstallEjectMarker(string(raw)) {
			return fmt.Errorf("disk-only handoff refused: last cmdline still has bootable install media")
		}
	}
	var last error
	deadline := time.Now().Add(5 * time.Second)
	for {
		last = confirmDiskOnlyBootindex(vmDir)
		if last == nil {
			return nil
		}
		if !qmpTransportErr(last) || time.Now().After(deadline) {
			return last
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func confirmDiskOnlyBootindex(vmDir string) error {
	idx, err := InstallMediaBootindex(vmDir)
	if err == nil {
		if idx >= 0 {
			return fmt.Errorf("disk-only handoff refused: install media still bootable (bootindex=%d)", idx)
		}
		return nil
	}
	if qmpTransportErr(err) {
		return fmt.Errorf("disk-only handoff refused: cannot verify media non-bootable: %w", err)
	}
	// Wrong QOM path can look like "not found" while query-block still shows the ISO.
	inserted, ierr := InstallMediumInserted(vmDir)
	if ierr != nil {
		return fmt.Errorf("disk-only handoff refused: cannot verify media: %w", ierr)
	}
	if inserted {
		return fmt.Errorf("disk-only handoff refused: install medium still inserted")
	}
	return nil
}

func qmpTransportErr(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "not reachable") ||
		strings.Contains(low, "timed out") ||
		strings.Contains(low, "connection refused") ||
		strings.Contains(low, "no such file")
}

// AssertInstallMediaNotBootable is a live QMP check (bootindex / medium presence).
// File markers alone are not enough — use before any bare ResetVM.
func AssertInstallMediaNotBootable(vmDir string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	idx, err := InstallMediaBootindex(vmDir)
	if err == nil {
		if idx >= 0 {
			return fmt.Errorf("install media still bootable (bootindex=%d)", idx)
		}
		return nil
	}
	if qmpTransportErr(err) {
		return fmt.Errorf("cannot verify install media non-bootable: %w", err)
	}
	inserted, ierr := InstallMediumInserted(vmDir)
	if ierr != nil {
		return fmt.Errorf("cannot verify install media non-bootable: %w", ierr)
	}
	if !inserted {
		return nil
	}
	// Medium attached without a readable bootindex — need cmdline proof it is non-bootable
	// (specialize USB). Missing cmdline fails closed.
	raw, rerr := os.ReadFile(filepath.Join(vmDir, "qemu-last-cmdline.txt"))
	if rerr != nil {
		return fmt.Errorf("install medium still inserted; cannot prove non-bootable without cmdline: %w", rerr)
	}
	if cmdlineClearsInstallEjectMarker(string(raw)) {
		return fmt.Errorf("install media still attached with bootable cmdline")
	}
	return nil
}

// InstallBootHandedOff reports that Windows Setup finished its media-boot phase.
func InstallBootHandedOff(vmDir string) bool {
	if InstallMediaEjected(vmDir) {
		return true
	}
	if st, err := os.Stat(GuestInstalledMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return true
	}
	return InstallMediaNonBootable(vmDir)
}

// InstallMediaNonBootable is true when install media was ejected or un-booted
// (bootindex=-1 handoff). Guest-installed alone does NOT count — the ISO may
// still be attached and bootable until Unboot/eject succeeds.
func InstallMediaNonBootable(vmDir string) bool {
	if InstallMediaEjected(vmDir) {
		return true
	}
	st, err := os.Stat(InstallBootHandoffMarkerPath(vmDir))
	return err == nil && !st.IsDir()
}

// InstallRebootResult describes one install-reboot resume.
type InstallRebootResult struct {
	Paused    bool
	HandedOff bool
	DiskBytes int64
	Detail    string
}

// QueryRunState returns the QMP runstate ("running", "shutdown", "prelaunch", ...).
func QueryRunState(vmDir string) (string, error) {
	res := qmp.Execute(CommandSocketPath(vmDir), "query-status", nil, 5*time.Second)
	if !res.OK {
		return "", fmt.Errorf("qmp query-status: %s", res.Error)
	}
	m, ok := res.ReturnValue.(map[string]any)
	if !ok {
		return "", fmt.Errorf("qmp query-status: unexpected reply %v", res.ReturnValue)
	}
	status, _ := m["status"].(string)
	return status, nil
}

// queryRunStateWithRetry retries transport blips (socket bounce after eject / reset).
// A clear non-running status is returned immediately so callers can ResetVM.
func queryRunStateWithRetry(vmDir string, budget time.Duration) (string, error) {
	if budget <= 0 {
		return QueryRunState(vmDir)
	}
	var last error
	deadline := time.Now().Add(budget)
	for {
		st, err := QueryRunState(vmDir)
		if err == nil {
			return st, nil
		}
		last = err
		if !qmpTransportErr(err) || time.Now().After(deadline) {
			return "", last
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// DiskAllocatedBytes is the qcow2 file size (grows as Windows Setup writes new clusters).
func DiskAllocatedBytes(diskPath string) int64 {
	st, err := os.Stat(diskPath)
	if err != nil {
		return 0
	}
	return st.Size()
}

// ResumeAfterInstallReboot resumes a VM frozen by the install reboot action.
//
// Once Setup has written Windows to disk (≥ FENPOD_QEMU_INSTALL_EJECT_GIB) the install
// media keeps its drive letter but loses its bootindex: specialize and first logon still
// stage C:\Provisioning from it, while QEMU's rebuilt fw_cfg boot order (and EDK2, which
// drops unlisted PCI boot options) can no longer restart Setup from it. Normal reboot
// handling is restored. Before that threshold the VM reboots with the media unchanged.
func ResumeAfterInstallReboot(vmDir, diskPath string) (InstallRebootResult, error) {
	var out InstallRebootResult
	state, err := QueryRunState(vmDir)
	if err != nil {
		return out, err
	}
	if state != RunStateInstallReboot {
		return out, nil
	}
	if !tryAcquireHandoffLock(vmDir) {
		// Host recovery owns the freeze; next poll retries. Non-empty Detail clears
		// the install-stall clock so lock-busy does not look like a hung Setup.
		out.Paused = true
		out.Detail = "install reboot freeze; handoff lock busy (retry)"
		return out, nil
	}
	defer releaseHandoffLock(vmDir)
	// Re-check after lock: recovery may have already handed off / resumed.
	if state, err = QueryRunState(vmDir); err != nil {
		return out, err
	}
	if state != RunStateInstallReboot {
		return out, nil
	}
	out.Paused = true
	out.DiskBytes = DiskAllocatedBytes(diskPath)
	minBytes := handoff.EjectMinDiskBytes()
	sock := CommandSocketPath(vmDir)
	disk := handoff.FmtDiskBytes(out.DiskBytes)

	if out.DiskBytes < minBytes && !InstallBootHandedOff(vmDir) {
		if err := qmpSteps(sock,
			qmpStep{"set-action", map[string]any{"reboot": "reset"}},
			qmpStep{"system_reset", nil},
			qmpStep{"set-action", map[string]any{"reboot": "shutdown", "shutdown": "pause", "panic": "pause"}},
			qmpStep{"cont", nil},
		); err != nil {
			return out, fmt.Errorf("install reboot resume (media kept, disk=%s): %w", disk, err)
		}
		out.Detail = fmt.Sprintf("early install reboot (disk=%s < %s); install media still bootable",
			disk, handoff.FmtDiskBytes(minBytes))
		WriteInstallBootLog(vmDir, "install-handoff: "+out.Detail)
		return out, nil
	}

	if err := UnbootInstallMedia(vmDir); err != nil {
		if ejectErr := EjectInstallMedia(vmDir, "install-reboot disk="+disk); ejectErr != nil {
			return out, fmt.Errorf("install reboot handoff: VM left frozen runstate=shutdown (disk=%s): un-boot install media: %v; eject: %w",
				disk, err, ejectErr)
		}
	}
	// Resume before writing the marker so a WriteFile failure cannot leave the guest
	// frozen in runstate=shutdown after a successful unboot/eject.
	if err := qmpSteps(sock,
		qmpStep{"set-action", map[string]any{"reboot": "reset", "shutdown": "poweroff", "panic": "none"}},
		qmpStep{"system_reset", nil},
		qmpStep{"cont", nil},
	); err != nil {
		return out, fmt.Errorf("install reboot handoff: media made non-bootable but resume failed: %w", err)
	}
	body := fmt.Sprintf("disk=%s\nat=%s\n", disk, time.Now().UTC().Format(time.RFC3339))
	if err := os.WriteFile(InstallBootHandoffMarkerPath(vmDir), []byte(body), 0o644); err != nil {
		return out, fmt.Errorf("install reboot handoff: resumed but write marker failed: %w", err)
	}
	out.HandedOff = true
	out.Detail = fmt.Sprintf("Windows on disk (disk=%s) — install media no longer bootable; booting from disk", disk)
	WriteInstallBootLog(vmDir, "install-handoff: "+out.Detail)
	return out, nil
}

type qmpStep struct {
	execute string
	args    map[string]any
}

func qmpSteps(sock string, steps ...qmpStep) error {
	for _, s := range steps {
		if res := qmp.Execute(sock, s.execute, s.args, 15*time.Second); !res.OK {
			return fmt.Errorf("qmp %s: %s", s.execute, res.Error)
		}
	}
	return nil
}
