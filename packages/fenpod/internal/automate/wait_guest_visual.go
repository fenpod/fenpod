package automate

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/phase"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vminput"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
)

// visualVerdict is the wait-guest reaction for one framebuffer sample.
type visualVerdict struct {
	Phase         phase.InstallPhase
	Confidence    float64
	Abort         error
	EjectAndReset bool
	ExtendWait    bool
	Screenshot    string
}

func classifyWaitGuestVisual(vmDir, reason string, logFn func(string, ...any)) visualVerdict {
	out := visualVerdict{Phase: phase.PhaseUnknown}
	if vmDir == "" || !phase.ClassifierEnabled() {
		return out
	}
	if logFn == nil {
		logFn = func(string, ...any) {}
	}
	sock := vmscreenshot.MonitorSocket(vmDir)
	_ = vminput.MovePointer(sock, 380, 280, 800, 600)
	label := "wait-guest-visual"
	if reason != "" {
		label = "wait-guest-visual-" + reason
	}
	res := vmscreenshot.Capture(vmDir, label, false, "")
	if !res.OK {
		logFn("wait-guest visual capture (%s) failed: %s", reason, res.Detail)
		return out
	}
	out.Screenshot = res.PNGPath
	manifestID := qemu.ImageManifestID(vmDir)
	match := phase.ClassifyPNG(res.PNGPath, "", manifestID)
	out.Phase = match.Phase
	out.Confidence = match.Confidence
	logFn("wait-guest %s", match.LogLine())
	policy := phase.HandoffPolicyForPhase(match.Phase)
	if policy.AbortSetup {
		switch match.Phase {
		case phase.PhaseAutomaticRepair:
			out.Abort = fmt.Errorf(
				"Windows Automatic Repair detected (\"Diagnosing your PC\") via visual phase=%s conf=%.2f — aborting wait-guest; "+
					"QMP reset will not recover this state. Screenshot: %s. "+
					"Retry: fenpod project up --project DIR --from-scratch --confirm (or inspect recovery / disk)",
				match.Phase, match.Confidence, res.PNGPath,
			)
		case phase.PhaseSetupErrorDialog:
			out.Abort = fmt.Errorf(
				"Windows setup error dialog detected via visual phase=%s conf=%.2f — aborting wait-guest. Screenshot: %s",
				match.Phase, match.Confidence, res.PNGPath,
			)
		default:
			out.Abort = fmt.Errorf(
				"fatal visual phase=%s conf=%.2f — aborting wait-guest. Screenshot: %s",
				match.Phase, match.Confidence, res.PNGPath,
			)
		}
		return out
	}
	if policy.PreferSoftEject && match.Phase == phase.PhaseUEFIBootManager && match.Confidence >= 0.70 {
		out.EjectAndReset = true
	}
	if policy.ExtendWait {
		out.ExtendWait = true
	}
	return out
}

// ensureInstallMediaNonBootableForReset makes install media non-bootable before any bare
// QMP system_reset so UEFI cannot re-enter Setup. Prefers bootindex=-1 (keeps the drive
// letter for specialize staging) and falls back to soft eject.
func ensureInstallMediaNonBootableForReset(vmDir, reason string) error {
	if vmDir == "" {
		return fmt.Errorf("cannot QMP reset: vmDir required to verify install media")
	}
	if qemu.InstallMediaNonBootable(vmDir) {
		idx, err := qemu.InstallMediaBootindex(vmDir)
		switch {
		case err == nil && idx < 0:
			return nil
		case err == nil && idx >= 0:
			qemu.WriteInstallBootLog(vmDir, fmt.Sprintf(
				"install-handoff: non-bootable marker stale (bootindex=%d) — re-securing before reset", idx))
			// fall through to unboot/eject
		case err != nil && installMediaAbsentErr(err):
			inserted, qerr := qemu.InstallMediumInserted(vmDir)
			if qerr != nil {
				return fmt.Errorf("cannot QMP reset: cannot verify media absent: %w", qerr)
			}
			if inserted {
				qemu.WriteInstallBootLog(vmDir, "install-handoff: non-bootable marker stale — install medium still inserted; re-securing before reset")
				break
			}
			return nil
		case err != nil:
			// QMP down or ambiguous — never bare ResetVM on marker faith alone.
			return fmt.Errorf("cannot QMP reset: markers say non-bootable but cannot verify: %w", err)
		}
	}
	unbootErr := qemu.UnbootInstallMedia(vmDir)
	if unbootErr == nil {
		if markErr := qemu.MarkInstallBootHandedOff(vmDir, reason); markErr != nil {
			return markErr
		}
		return nil
	}
	ejectErr := qemu.EjectInstallMedia(vmDir, reason)
	if ejectErr == nil {
		return nil
	}
	// Markers alone must not unlock Reset after live unboot/eject both failed.
	if verifyErr := qemu.AssertInstallMediaNotBootable(vmDir); verifyErr != nil {
		return fmt.Errorf("cannot QMP reset while install media may still be bootable: unboot=%v; eject=%v; %w",
			unbootErr, ejectErr, verifyErr)
	}
	return nil
}

func installMediaAbsentErr(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "not reachable") || strings.Contains(low, "timed out") ||
		strings.Contains(low, "connection refused") || strings.Contains(low, "no such file") {
		return false
	}
	// Only clear DeviceNotFound / PropertyNotFound style misses — not broad "no such".
	return strings.Contains(low, "device not found") ||
		strings.Contains(low, "property not found") ||
		strings.Contains(low, "was not found")
}

func recoverUEFIBootStall(vmDir string, logFn func(string, ...any)) error {
	if logFn == nil {
		logFn = func(string, ...any) {}
	}
	spec, specErr := qemu.LoadCreateVmSpec(vmDir)
	onDisk := specErr == nil && qemu.WindowsOnDisk(vmDir, spec.VMName)
	if specErr == nil && !onDisk {
		logFn("wait-guest: UEFI \"Start boot option\" before Windows is on disk — relaunching the install VM")
		qemu.WriteInstallBootLog(vmDir, "wait-guest: UEFI stall before Windows-on-disk — relaunch install VM")
		if err := qemu.RelaunchInstallVM(spec.VMName); err != nil {
			return fmt.Errorf("UEFI stall install relaunch failed: %w", err)
		}
		logFn("wait-guest: install QEMU restarted (install media bootindex=1, disk bootindex=2)")
		return nil
	}
	logFn("wait-guest: UEFI \"Start boot option\" / boot-manager stall — removing install media from boot path")
	ejectErr := qemu.EjectInstallMedia(vmDir, "wait-guest-uefi-boot-manager")
	if ejectErr != nil {
		logFn("wait-guest: install media eject: %v", ejectErr)
	} else {
		logFn("wait-guest: install media ejected (marker %s)", qemu.InstallMediaEjectedMarkerPath(vmDir))
	}
	// Soft eject alone often leaves UEFI stuck; if Windows is on disk, stop and
	// relaunch disk-only (no install USB in argv) — the reliable fix.
	if specErr == nil && spec.VMName != "" && (onDisk || qemu.InstallMediaEjected(vmDir)) {
		logFn("wait-guest: disk-only relaunch (stop + start without install ISO)")
		if err := qemu.StopVM(spec.VMName, true); err != nil {
			return fmt.Errorf("UEFI stall disk-only relaunch: StopVM: %w", err)
		}
		if _, err := qemu.StartExistingVM(spec.VMName); err != nil {
			return fmt.Errorf("UEFI stall disk-only relaunch failed: %w", err)
		}
		if err := qemu.ConfirmDiskOnlyHandoff(vmDir); err != nil {
			return fmt.Errorf("UEFI stall disk-only relaunch: %w", err)
		}
		// Specialize may re-attach non-bootable USB; keep handoff markers so HostRecover
		// and install-stall do not treat this as a fresh install.
		if err := qemu.MarkInstallMediaGone(vmDir, "wait-guest-uefi-disk-only"); err != nil {
			return err
		}
		qemu.WriteInstallBootLog(vmDir, "install-handoff: host recovery SUCCESS — disk-only QEMU started")
		logFn("wait-guest: disk-only QEMU started")
		return nil
	}
	// Never bare ResetVM while install media may still be bootable (live QMP, not markers).
	if err := qemu.AssertInstallMediaNotBootable(vmDir); err != nil {
		if ejectErr != nil {
			return fmt.Errorf("UEFI stall: cannot reset while install media may still be bootable: %v; %w", ejectErr, err)
		}
		return fmt.Errorf("UEFI stall: cannot reset while install media may still be bootable: %w", err)
	}
	if err := qemu.ResetVM(vmDir); err != nil {
		return fmt.Errorf("UEFI stall recovery reset failed after eject: %w", err)
	}
	logFn("wait-guest: QMP system_reset after install-media eject")
	return nil
}
