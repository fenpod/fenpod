package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/installcache"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/phase"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
	"github.com/fenpod/fenpod/packages/fenpod/internal/vmstop"
)

// Injected for tests (QMP fallback path).
var (
	postSetupEjectInstallMedia      = qemu.EjectInstallMedia
	postSetupAssertMediaNotBootable = qemu.AssertInstallMediaNotBootable
	postSetupResetVM                = qemu.ResetVM
	postSetupColdRestart            = coldRestartStuckGuest
	postSetupRebootWait             = env.PostSetupCompleteRebootWait
	postSetupRecoverAfter           = env.PostSetupCompleteRebootRecoverAfter
	postSetupRestoreRebootAction    = qemu.RestoreNormalRebootAction
	postSetupQueryRunState          = qemu.QueryRunState
	postSetupCapture                = func(vmDir, label string) vmscreenshot.Result {
		return vmscreenshot.Capture(vmDir, label, false, "")
	}
	postSetupLoadSpec      = qemu.LoadCreateVmSpec
	postSetupStopVM        = qemu.StopVM
	postSetupStartVM       = qemu.StartExistingVM
	postSetupGracefulStop  = vmstop.Graceful
	postSetupInstallStore  = installcache.Store
	postSetupInstallReq    = installcache.RequestForVMDir
	postSetupInspectVM     = qemu.InspectVM
	postSetupConfirmDisk   = qemu.ConfirmDiskOnlyHandoff
	postSetupMarkMediaGone = qemu.MarkInstallMediaGone
	postSetupAgentClient   = agent.ClientForVMDir
	postSetupWaitReady     = waitGuestAfterPostSetupCompleteReboot
	postSetupWaitExit      = waitVMExit
)

const postSetupCompleteRebootMarker = "post-setupcomplete-reboot.json"

type postSetupCompleteRebootMarkerData struct {
	OK          bool   `json:"ok"`
	Reason      string `json:"reason"`
	IssuedAt    string `json:"issuedAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
}

// ensurePostSetupCompleteReboot issues one host-orchestrated guest reboot after
// SetupComplete before catalog apply. Idempotent via a per-VM marker under
// <vmDir>/.fenpod/:
//   - completed → skip
//   - issued but not completed → resume wait only (no second reboot)
//   - missing → quiet-wait, reboot, mark issued, wait, mark completed
//
// Disable with FENPOD_POST_SETUPCOMPLETE_REBOOT=0.
func ensurePostSetupCompleteReboot(client *agent.Client, vmDir string) error {
	return ensurePostInstallRestart(client, vmDir, false)
}

// EnsurePostInstallRestart is ensurePostSetupCompleteReboot for callers outside this
// package. freshInstall says this very run installed Windows on the VM and nothing
// else has touched it since: only then may the restart be used to keep the install
// for later rebuilds (see saveInstallDuringRestart).
func EnsurePostInstallRestart(vmDir string, freshInstall bool) error {
	client, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	return ensurePostInstallRestart(&client, vmDir, freshInstall)
}

func ensurePostInstallRestart(client *agent.Client, vmDir string, freshInstall bool) error {
	if client == nil {
		return fmt.Errorf("nil agent client")
	}
	if !env.PostSetupCompleteRebootEnabled() {
		return nil
	}
	if strings.TrimSpace(vmDir) == "" {
		return fmt.Errorf("post-SetupComplete reboot required but vmDir is empty")
	}
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	if data, ok := readPostSetupCompleteRebootMarker(marker); ok {
		if strings.TrimSpace(data.CompletedAt) != "" {
			return nil
		}
		// Reboot already issued; prior run timed out waiting for ready/WU.
		fmt.Fprintln(os.Stderr, "Post-SetupComplete reboot: marker issued — resuming ready wait (no second reboot)")
		if err := waitGuestAfterPostSetupCompleteReboot(client, vmDir); err != nil {
			return fmt.Errorf("guest not ready after post-SetupComplete reboot: %w (%w)", err, ErrRestartIssued)
		}
		if err := writePostSetupCompleteRebootMarker(marker, data.IssuedAt, time.Now().UTC()); err != nil {
			fmt.Fprintf(os.Stderr, "WARN: post-SetupComplete reboot marker not finalized: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot complete (marker %s)\n", marker)
		}
		return nil
	}

	fmt.Fprintln(os.Stderr, "Post-SetupComplete reboot: waiting for guest active work to quiet…")
	if pub := deployprogress.Active(); pub != nil {
		pub.BeginPhase(deployprogress.PhasePostSetupReboot, "waiting for guest quiet before reboot")
	}
	quietBudget := env.PostSetupCompleteQuietWait()
	printDue := everyInterval(30 * time.Second)
	quietOK, quietDetail := client.WaitQuietForReboot(postSetupCompleteQuietDrainOpts(quietBudget,
		func(elapsed time.Duration, activeBusy []string, guestDetail []string) {
			if pub := deployprogress.Active(); pub != nil {
				msg := fmt.Sprintf("quiet drain (%s)", elapsed.Round(time.Second))
				if len(activeBusy) > 0 {
					msg = strings.Join(activeBusy, "; ")
				}
				pub.TickWait(elapsed, quietBudget, msg)
			}
			if printDue(elapsed) {
				if len(activeBusy) == 0 {
					fmt.Fprintf(os.Stderr, "  still waiting for min quiet (%s elapsed)\n", elapsed)
				} else {
					fmt.Fprintf(os.Stderr, "  guest busy (%s): %v\n", elapsed, activeBusy)
					for _, d := range guestDetail {
						fmt.Fprintf(os.Stderr, "    %s\n", d)
					}
				}
			}
		},
	))
	if !quietOK && agent.ServicingUnsettledDetail(quietDetail) {
		return fmt.Errorf("post-SetupComplete reboot refused while Windows servicing is active: %s", quietDetail)
	}
	if quietOK {
		fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: %s — rebooting guest\n", quietDetail)
	} else {
		fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: quiet wait ended (%s) — rebooting anyway\n", quietDetail)
	}

	issuedAt := time.Now().UTC()
	saved := false
	if freshInstall {
		// A clean shutdown and start does what the reboot does, and lets a
		// registered store keep the disk while Windows is off.
		var saveErr error
		saved, saveErr = saveInstallDuringRestart(vmDir, marker, issuedAt)
		if saveErr != nil {
			return fmt.Errorf("restart after saving the Windows install: %w", saveErr)
		}
	}
	if !saved {
		viaQMP, err := issuePostSetupCompleteReboot(client, vmDir)
		if err != nil {
			return fmt.Errorf("post-SetupComplete reboot request: %w", err)
		}
		issuedAt = time.Now().UTC()
		// Persist issued before wait so a timeout/retry does not reboot again mid-WU.
		if err := writePostSetupCompleteRebootMarker(marker, issuedAt.Format(time.RFC3339), time.Time{}); err != nil {
			return fmt.Errorf("post-SetupComplete reboot issued but marker write failed (retry would double-reboot): %w (%w)", err, ErrRestartIssued)
		}

		// Agent schedules reboot after delaySeconds; QMP reset is immediate — still
		// settle briefly so the agent socket drops before ready polling.
		settle := env.PostSetupCompleteRebootSettle()
		if viaQMP && settle < 15*time.Second {
			settle = 15 * time.Second
		}
		if settle > 0 {
			time.Sleep(settle)
		}
	}

	if err := waitGuestAfterPostSetupCompleteReboot(client, vmDir); err != nil {
		return fmt.Errorf("guest not ready after post-SetupComplete reboot: %w (%w)", err, ErrRestartIssued)
	}

	if err := writePostSetupCompleteRebootMarker(marker, issuedAt.Format(time.RFC3339), time.Now().UTC()); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: post-SetupComplete reboot marker not written: %v\n", err)
	} else {
		fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot complete (marker %s)\n", marker)
	}
	return nil
}

// ErrShutdownUnfinished means Windows was asked to shut down but QEMU was still
// running after the second wait: Windows may still be powering off, so the VM
// must not be reported as running.
var ErrShutdownUnfinished = errors.New("shutdown requested but not finished")

// ErrRestartIssued marks an error raised after the guest was already rebooted
// or restarted: the guest may still be coming back.
var ErrRestartIssued = errors.New("guest restart already issued")

// saveInstallDuringRestart replaces the guest reboot with a clean shutdown, a call to
// the registered saved-install store, and a start from disk. handled is false when
// there is no store, the install cannot be identified, one is already saved, or
// no shutdown could be requested — the caller then reboots the guest as usual and
// nothing is saved. An error means either the VM is off and could not be started
// again, or a shutdown was requested but did not finish (ErrShutdownUnfinished):
// the VM may still be running while Windows powers off.
func saveInstallDuringRestart(vmDir, marker string, issuedAt time.Time) (handled bool, err error) {
	store := postSetupInstallStore()
	if store == nil {
		return false, nil
	}
	req, ok := postSetupInstallReq(vmDir)
	if !ok || !store.Wanted(req) {
		return false, nil
	}
	return stopSaveStart(vmDir, req, store, saveStep{
		announce: "Saving this Windows install so the next rebuild can skip Windows Setup: shutting Windows down…",
		phase:    "saving the Windows install (clean shutdown)",
		what:     "Windows install",
		// Written before saving: a VM restored from this install must also wait for
		// Windows to settle after its first start, and must not be restarted again.
		beforeSave: func() error {
			return writePostSetupCompleteRebootMarker(marker, issuedAt.Format(time.RFC3339), time.Time{})
		},
	})
}

// saveStep words one stop-save-start cycle and may prepare the VM folder just
// before the disk is saved.
type saveStep struct {
	announce, phase, what string
	beforeSave            func() error
	// hold names the step for a save that belongs to no phase of its own (after
	// the software install): the progress stays where it is instead of going
	// back to the first restart.
	hold string
}

// waitVMExit polls until QEMU for vmName is no longer running, for at most
// timeout. It reports whether the VM stopped.
func waitVMExit(vmName string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, st, err := postSetupInspectVM(vmName); err == nil && st != qemu.VMRunning {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(time.Second)
	}
}

// stopSaveStart shuts Windows down cleanly, hands the disk to the store and
// starts the VM again. handled=false means the VM was left running untouched
// (no shutdown could be requested). Once a shutdown was requested the VM is
// never rebooted or reset: a shutdown that does not finish is an error. A failed save is only a warning: the VM is
// started either way.
func stopSaveStart(vmDir string, req ext.InstalledDiskRequest, store ext.InstalledDiskCache, step saveStep) (handled bool, err error) {
	fmt.Fprintln(os.Stderr, step.announce)
	if pub := deployprogress.Active(); pub != nil {
		if step.hold != "" {
			pub.Hold(step.hold, step.phase)
		} else {
			pub.BeginPhase(deployprogress.PhasePostSetupReboot, step.phase)
		}
	}
	if _, gerr := postSetupGracefulStop(req.VMName, vmstop.Options{Timeout: env.GuestShutdownTimeout()}); gerr != nil {
		if _, state, ierr := postSetupInspectVM(req.VMName); ierr != nil || state == qemu.VMRunning {
			if !errors.Is(gerr, vmstop.ErrTimeout) {
				// No shutdown was started: the VM is untouched.
				fmt.Fprintf(os.Stderr, "Windows did not shut down cleanly (%v): %s not saved\n", gerr, step.what)
				return false, nil
			}
			// Windows was told to shut down and may be installing updates on the
			// way out. A reboot or reset now would interrupt it: wait for QEMU to
			// exit instead, and never fall back to a reboot.
			fmt.Fprintf(os.Stderr, "Windows is still shutting down (%v); waiting for it to finish…\n", gerr)
			if !postSetupWaitExit(req.VMName, env.GuestShutdownTimeout()) {
				return true, fmt.Errorf("Windows was asked to shut down but VM %s is still running after a second wait; it was not reset or restarted: %w", req.VMName, ErrShutdownUnfinished)
			}
		}
	}
	// QEMU has exited; this only clears its pid file and sockets.
	if err := postSetupStopVM(req.VMName, false); err != nil {
		return false, fmt.Errorf("stop VM %s after shutdown: %w", req.VMName, err)
	}
	var prepErr error
	if step.beforeSave != nil {
		prepErr = step.beforeSave()
	}
	if prepErr != nil {
		fmt.Fprintf(os.Stderr, "WARN: %s not saved: %v\n", step.what, prepErr)
	} else if msg, serr := store.Save(req); serr != nil {
		fmt.Fprintf(os.Stderr, "WARN: %s not saved: %v\n", step.what, serr)
	} else if msg != "" {
		fmt.Fprintln(os.Stderr, msg)
	}
	if _, err := postSetupStartVM(req.VMName); err != nil {
		return true, fmt.Errorf("start VM %s: %w (%w)", req.VMName, err, ErrRestartIssued)
	}
	if err := postSetupConfirmDisk(vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: disk-only boot check after restart: %v\n", err)
	} else if err := postSetupMarkMediaGone(vmDir, "saved-install-restart"); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: install media marker after restart: %v\n", err)
	}
	if err := postSetupRestoreRebootAction(vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: restore reboot action after restart: %v\n", err)
	}
	return true, nil
}

// SaveInstalledSoftware keeps this VM, with the software just installed on it,
// so that a rebuild asking for the same software starts from here. It shuts
// Windows down, saves the disk, starts the VM and waits until it is ready again.
//
// Call it only for a VM whose whole history is known to this run: Windows
// installed or restored by it, then exactly the plan behind softwareFingerprint.
// saved=false with a nil error means nothing was done (no store, already saved,
// or no shutdown could be requested) and the VM is running as before. A shutdown
// that was requested but never finished is an error.
func SaveInstalledSoftware(vmDir, softwareFingerprint string) (saved bool, err error) {
	softwareFingerprint = strings.TrimSpace(softwareFingerprint)
	if softwareFingerprint == "" || strings.TrimSpace(vmDir) == "" {
		return false, nil
	}
	store := postSetupInstallStore()
	if store == nil {
		return false, nil
	}
	req, ok := postSetupInstallReq(vmDir)
	if !ok {
		return false, nil
	}
	req.SoftwareFingerprint = softwareFingerprint
	if !store.Wanted(req) {
		return false, nil
	}
	client, err := postSetupAgentClient(vmDir)
	if err != nil {
		return false, nil // cannot wait for the restart: leave the VM alone
	}
	handled, err := stopSaveStart(vmDir, req, store, saveStep{
		announce: "Saving this VM with its software installed, so the next rebuild can start from here: shutting Windows down…",
		phase:    "saving the VM with its software (clean shutdown)",
		what:     "VM with its software",
		hold:     "save for rebuilds",
	})
	if err != nil || !handled {
		return false, err
	}
	if err := postSetupWaitReady(&client, vmDir); err != nil {
		return true, fmt.Errorf("after saving the VM with its software: %w (%w)", err, ErrRestartIssued)
	}
	return true, nil
}

// issuePostSetupCompleteReboot clears install pause-on-reboot, then tries agent
// /v1/reboot. On persistent failure, ejects install media and issues QMP
// system_reset so a wedged agent after DISM cannot block the whole guest apply.
// viaQMP is true when the hard reset path was used.
func issuePostSetupCompleteReboot(client *agent.Client, vmDir string) (viaQMP bool, err error) {
	if client == nil {
		return false, fmt.Errorf("nil agent client")
	}
	// Install launch uses -action reboot=shutdown. Soft eject should already have
	// cleared that; restore again here so a guest soft-reboot cannot freeze QEMU
	// for the entire post-SetupComplete ready wait. Soft eject often already
	// restored the action — still attempt agent reboot if this QMP call fails;
	// waitGuestAfterPostSetupCompleteReboot unfreezes pause-on-reboot if needed.
	if strings.TrimSpace(vmDir) != "" {
		if restoreErr := restoreRebootActionWithRetry(vmDir, 3); restoreErr != nil {
			fmt.Fprintf(os.Stderr, "WARN: restore normal reboot action before post-SetupComplete reboot: %v\n", restoreErr)
		} else {
			fmt.Fprintln(os.Stderr, "Post-SetupComplete reboot: QEMU reboot action set to reset (guest reboot will not pause)")
		}
	}
	err = client.RequestRebootRetry(
		"post-setupcomplete",
		5,
		env.PostSetupCompleteRebootAttempts(),
		env.PostSetupCompleteRebootHTTPTimeout(),
	)
	if err == nil {
		return false, nil
	}
	var accepted *agent.RebootAcceptedError
	if errors.As(err, &accepted) {
		fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: agent connection dropped during /v1/reboot (%v) — treating as reboot accepted\n", accepted.Err)
		return false, nil
	}
	fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: agent /v1/reboot failed after retries: %v\n", err)
	if strings.TrimSpace(vmDir) == "" {
		return false, fmt.Errorf("%w (no vmDir for QMP fallback)", err)
	}
	if ejectErr := postSetupEjectInstallMedia(vmDir, "post-setupcomplete-qmp-fallback"); ejectErr != nil {
		fmt.Fprintf(os.Stderr, "WARN: install media eject before QMP reset: %v\n", ejectErr)
	} else {
		fmt.Fprintln(os.Stderr, "Post-SetupComplete reboot: install media ejected before QMP reset")
	}
	// Live verify — markers alone must not unlock ResetVM with a bootable ISO.
	if verifyErr := postSetupAssertMediaNotBootable(vmDir); verifyErr != nil {
		return false, fmt.Errorf("%w; cannot QMP reset while install media may still be bootable: %v", err, verifyErr)
	}
	if resetErr := postSetupResetVM(vmDir); resetErr != nil {
		return false, fmt.Errorf("%w; QMP system_reset also failed: %v", err, resetErr)
	}
	fmt.Fprintln(os.Stderr, "Post-SetupComplete reboot: QMP system_reset issued (agent reboot unavailable)")
	return true, nil
}

// waitGuestAfterPostSetupCompleteReboot waits for /v1/ready. If the agent is still down
// after PostSetupCompleteRebootRecoverAfter, the VM is cold-restarted once (unless the
// screen shows Windows still working) and the wait continues within the same budget.
// While waiting, a QEMU runstate of shutdown/paused is unfrozen via system_reset —
// that is the install pause-on-reboot trap if restore was missed.
func waitGuestAfterPostSetupCompleteReboot(client *agent.Client, vmDir string) error {
	if client == nil {
		return fmt.Errorf("nil agent client")
	}
	budget := postSetupRebootWait()
	recoverAfter := postSetupRecoverAfter()
	fmt.Fprintf(os.Stderr, "Waiting for guest after post-SetupComplete reboot (up to %s)…\n", budget)
	started := time.Now()
	var unfrozeOnce atomic.Bool
	waitFor := func(d time.Duration) (bool, string) {
		opts := agent.DefaultWaitReadyAfterRebootOptions()
		opts.Timeout = d
		opts.ProgressEvery = 30 * time.Second
		opts.OnTick = func(_ time.Duration, detail string) {
			elapsed := time.Since(started).Round(time.Second)
			if pub := deployprogress.Active(); pub != nil {
				pub.TickWait(elapsed, budget, restartWaitMessage(detail))
			}
			fmt.Fprintf(os.Stderr, "  still waiting after post-SetupComplete reboot (%s): %s\n", elapsed, detail)
			if strings.TrimSpace(vmDir) == "" || unfrozeOnce.Load() {
				return
			}
			if did, why := unfreezePausedPostSetupGuest(vmDir); did {
				unfrozeOnce.Store(true)
				fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: %s\n", why)
			}
		}
		return client.WaitReadyAfterRebootStable(opts)
	}

	first := budget
	if recoverAfter > 0 && recoverAfter < budget && strings.TrimSpace(vmDir) != "" {
		first = recoverAfter
	}
	ok, detail := waitFor(first)
	recovery := ""
	if !ok && first < budget {
		restarted, why, err := postSetupColdRestart(vmDir)
		switch {
		case err != nil:
			recovery = fmt.Sprintf("; cold restart after %s failed: %v", first, err)
			fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: cold restart failed: %v\n", err)
		case restarted:
			recovery = fmt.Sprintf("; cold-restarted VM after %s (%s)", first, why)
			fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: agent down %s — cold-restarted VM (%s)\n", first, why)
		default:
			fmt.Fprintf(os.Stderr, "Post-SetupComplete reboot: agent down %s — not restarting (%s)\n", first, why)
		}
		if err == nil {
			ok, detail = waitFor(budget - time.Since(started))
		}
	}
	elapsed := time.Since(started).Round(time.Second)
	if !ok {
		if detail == "" {
			detail = "agent not ready after reboot"
		}
		return fmt.Errorf("%s (waited %s%s)", detail, elapsed, recovery)
	}
	fmt.Fprintf(os.Stderr, "Guest ready after post-SetupComplete reboot (%s%s)\n", elapsed, recovery)
	return nil
}

// unfreezePausedPostSetupGuest issues system_reset when QEMU froze on a guest
// reboot under install -action reboot=shutdown.
func unfreezePausedPostSetupGuest(vmDir string) (bool, string) {
	st, err := postSetupQueryRunState(vmDir)
	if err != nil {
		return false, ""
	}
	switch strings.ToLower(strings.TrimSpace(st)) {
	case "shutdown", "paused", "guest-panicked":
	default:
		return false, ""
	}
	if err := postSetupResetVM(vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: post-SetupComplete unfreeze from runstate=%s failed: %v\n", st, err)
		return false, ""
	}
	return true, fmt.Sprintf("QEMU was %s after guest reboot — issued system_reset", st)
}

// coldRestartStuckGuest stops and restarts the VM disk-only. It refuses while the
// framebuffer shows Windows installing/specializing, where a power cut would corrupt it.
// When the screenshot is unavailable, it still recovers: that is exactly the failure
// mode seen when QEMU is paused/wedged and the agent never returns.
func coldRestartStuckGuest(vmDir string) (bool, string, error) {
	if did, why := unfreezePausedPostSetupGuest(vmDir); did {
		return true, why, nil
	}
	shot := postSetupCapture(vmDir, "post-setupcomplete-stuck")
	if shot.OK {
		m := phase.ClassifyPNG(shot.PNGPath, "", qemu.ImageManifestID(vmDir))
		screen := fmt.Sprintf("screen phase=%s screenshot=%s", m.Phase, shot.PNGPath)
		if m.Phase == phase.PhaseWinSetupInstalling || m.Phase == phase.PhaseSpecialize {
			return false, screen + " — Windows still working", nil
		}
		return doPostSetupColdRestart(vmDir, screen)
	}
	detail := strings.TrimSpace(shot.Detail)
	if detail == "" {
		detail = "screendump failed"
	}
	// Agent has already been unreachable for RecoverAfter. Waiting longer never
	// helped; refuse-blind left from-scratch dead for the remaining budget.
	return doPostSetupColdRestart(vmDir, "screenshot unavailable ("+detail+") — agent still down")
}

func doPostSetupColdRestart(vmDir, why string) (bool, string, error) {
	spec, err := postSetupLoadSpec(vmDir)
	if err != nil || spec.VMName == "" {
		return false, why, fmt.Errorf("load launch spec for restart: %v", err)
	}
	if err := postSetupStopVM(spec.VMName, true); err != nil {
		return false, why, fmt.Errorf("stop VM %s: %w", spec.VMName, err)
	}
	if _, err := postSetupStartVM(spec.VMName); err != nil {
		return false, why, fmt.Errorf("start VM %s: %w", spec.VMName, err)
	}
	if err := postSetupConfirmDisk(vmDir); err != nil {
		return false, why, fmt.Errorf("cold restart handoff check: %w", err)
	}
	if err := postSetupMarkMediaGone(vmDir, "post-setupcomplete-cold-restart"); err != nil {
		return false, why, err
	}
	if err := postSetupRestoreRebootAction(vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: restore reboot action after cold restart: %v\n", err)
	}
	return true, why, nil
}

func readPostSetupCompleteRebootMarker(path string) (postSetupCompleteRebootMarkerData, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return postSetupCompleteRebootMarkerData{}, false
	}
	var data postSetupCompleteRebootMarkerData
	if err := json.Unmarshal(raw, &data); err != nil {
		return postSetupCompleteRebootMarkerData{}, false
	}
	// Legacy: ok+completedAt means done. Bare {"ok":true} without timestamps is NOT
	// treated as completed — that would skip the one-shot reboot forever.
	if strings.TrimSpace(data.CompletedAt) == "" && strings.TrimSpace(data.IssuedAt) == "" && data.OK {
		return postSetupCompleteRebootMarkerData{}, false
	}
	return data, true
}

func writePostSetupCompleteRebootMarker(path, issuedAt string, completedAt time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	payload := postSetupCompleteRebootMarkerData{
		OK:       true,
		Reason:   "post-setupcomplete",
		IssuedAt: issuedAt,
	}
	if !completedAt.IsZero() {
		payload.CompletedAt = completedAt.UTC().Format(time.RFC3339)
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// restartWaitMessage words a wait for the guest after a restart for the status
// shown in the guest: a request that failed because Windows is not up yet is
// "Windows is restarting", not the request's error text.
func restartWaitMessage(detail string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" || strings.Contains(detail, "http://") || strings.Contains(detail, "agent not ready") {
		return "Windows is restarting"
	}
	return detail
}
