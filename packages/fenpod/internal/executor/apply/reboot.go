package apply

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

// waitGuestAfterCatalogReboot waits for stable /v1/ready after exit 301 and
// re-ensures artifact HTTP (Python _wait_guest_after_catalog_reboot parity).
// When vmDir is set, restores normal reboot action and unfreezes pause-on-reboot
// the same way as the post-SetupComplete wait path.
func waitGuestAfterCatalogReboot(client *agent.Client, proj *project.Project, vmDir string) error {
	return waitGuestAfterReboot(client, proj, vmDir, waitGuestAfterRebootParams{
		Label: "catalog reboot",
	})
}

type waitGuestAfterRebootParams struct {
	Label   string        // log label, e.g. "catalog reboot" / "servicing soft-reboot"
	Timeout time.Duration // 0 → DefaultWaitReadyAfterRebootOptions().Timeout
}

func waitGuestAfterReboot(client *agent.Client, proj *project.Project, vmDir string, p waitGuestAfterRebootParams) error {
	if client == nil {
		return fmt.Errorf("nil agent client")
	}
	label := strings.TrimSpace(p.Label)
	if label == "" {
		label = "catalog reboot"
	}
	if strings.TrimSpace(vmDir) != "" {
		if err := restoreRebootActionWithRetry(vmDir, 3); err != nil {
			fmt.Fprintf(os.Stderr, "WARN: restore reboot action before %s wait: %v\n", label, err)
		} else {
			fmt.Fprintf(os.Stderr, "Reboot wait (%s): QEMU reboot action set to reset\n", label)
		}
	}
	opts := agent.DefaultWaitReadyAfterRebootOptions()
	if p.Timeout > opts.Timeout {
		opts.Timeout = p.Timeout
	}
	fmt.Fprintf(os.Stderr, "Waiting for guest after %s (up to %s)…\n", label, opts.Timeout)
	started := time.Now()
	var unfrozeOnce atomic.Bool
	tryUnfreeze := func() {
		if strings.TrimSpace(vmDir) == "" || unfrozeOnce.Load() {
			return
		}
		if did, why := unfreezePausedPostSetupGuest(vmDir); did {
			unfrozeOnce.Store(true)
			fmt.Fprintf(os.Stderr, "Reboot wait (%s): %s\n", label, why)
		}
	}
	// Attempt once before the poll loop — pause-on-reboot freezes QEMU immediately.
	tryUnfreeze()
	opts.OnTick = func(_ time.Duration, detail string) {
		fmt.Fprintf(os.Stderr, "  still waiting after %s (%s): %s\n",
			label, time.Since(started).Round(time.Second), detail)
		tryUnfreeze()
	}
	ok, detail := client.WaitReadyAfterRebootStable(opts)
	elapsed := time.Since(started).Round(time.Second)
	if !ok {
		if detail == "" {
			detail = "agent not ready after reboot"
		}
		fmt.Fprintf(os.Stderr, "Guest %s wait failed after %s: %s\n", label, elapsed, detail)
		return fmt.Errorf("%s", detail)
	}
	fmt.Fprintf(os.Stderr, "Guest ready after %s (%s)\n", label, elapsed)
	if proj != nil {
		// Ensure (no extra ref) restarts the listener if it died during reboot; outer
		// Acquire holders keep the refcount so we do not stop mid-apply.
		if _, err := artifact.Ensure(artifactRoots(proj)); err != nil {
			fmt.Fprintf(os.Stderr, "Artifact HTTP server not available after reboot: %v\n", err)
		} else {
			fmt.Fprintln(os.Stderr, "Artifact HTTP re-checked after reboot")
		}
	}
	return nil
}

// restoreRebootActionWithRetry clears install pause-on-reboot. Brief QMP blips
// after a guest reboot should not leave reboot=shutdown armed for the next soft reboot.
func restoreRebootActionWithRetry(vmDir string, attempts int) error {
	if strings.TrimSpace(vmDir) == "" {
		return fmt.Errorf("vmDir required")
	}
	if attempts < 1 {
		attempts = 1
	}
	var last error
	for i := 0; i < attempts; i++ {
		last = postSetupRestoreRebootAction(vmDir)
		if last == nil {
			return nil
		}
		if i+1 < attempts {
			time.Sleep(500 * time.Millisecond)
		}
	}
	return last
}

func isCatalogRebootExit(code int) bool {
	return code == CatalogPlanExitReboot || code == agent.ExitCatalogReboot
}

// guestPackageNeedsRebootPass reports whether the host should wait for the guest
// and re-run the package. Covers exit 301 (scheduled reboot) and agent death
// mid-job (common when DISM/optional-features reboots before the job can return 301).
func guestPackageNeedsRebootPass(run agent.TaskRunResult) (need bool, kind string) {
	if isCatalogRebootExit(run.ExitCode) {
		return true, "exit-301"
	}
	if catalogPlanInterrupted(run) {
		return true, "agent-interrupt"
	}
	return false, ""
}

// recoverGuestPackageRebootPass waits for a stable guest after a reboot/interrupt
// and logs enough context to diagnose IIS/DISM agent drops vs hard failures.
func recoverGuestPackageRebootPass(
	client *agent.Client,
	proj *project.Project,
	vmDir, provider, packageID, kind string,
	attempt, maxPasses int,
	run agent.TaskRunResult,
) error {
	fmt.Fprintf(os.Stderr,
		"%s %s: %s mid-run (exit=%d ok=%v job=%s) — waiting for guest then re-running (pass %d/%d)\n",
		provider, packageID, kind, run.ExitCode, run.OK, strings.TrimSpace(run.JobID), attempt+1, maxPasses,
	)
	if detail := strings.TrimSpace(run.Error); detail != "" {
		fmt.Fprintf(os.Stderr, "  error: %s\n", truncateForLog(detail, 400))
	}
	if detail := strings.TrimSpace(run.Stderr); detail != "" && detail != strings.TrimSpace(run.Error) {
		fmt.Fprintf(os.Stderr, "  stderr: %s\n", truncateForLog(detail, 400))
	}
	logGuestInterruptDiagnostics(client, vmDir)
	if err := waitGuestAfterCatalogReboot(client, proj, vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "%s %s: guest did not return after %s: %v\n", provider, packageID, kind, err)
		return err
	}
	fmt.Fprintf(os.Stderr, "%s %s: guest ready after %s — re-running package\n", provider, packageID, kind)
	return nil
}

func logGuestInterruptDiagnostics(client *agent.Client, vmDir string) {
	if client != nil {
		health := client.Health(3 * time.Second)
		ready, readyDetail := client.ReadyDetail(5 * time.Second)
		fmt.Fprintf(os.Stderr, "  probe: health=%v ready=%v detail=%s\n",
			health, ready, truncateForLog(readyDetail, 200))
	}
	if strings.TrimSpace(vmDir) == "" {
		fmt.Fprintln(os.Stderr, "  probe: vmDir empty (skip QEMU checks)")
		return
	}
	pidPath := qemu.PidFilePath(vmDir)
	mon := qemu.CommandSocketPath(vmDir)
	if raw, err := os.ReadFile(pidPath); err == nil {
		if pid := strings.TrimSpace(string(raw)); pid != "" {
			fmt.Fprintf(os.Stderr, "  qemu: pidfile=%s pid=%s\n", pidPath, pid)
		}
	} else {
		fmt.Fprintf(os.Stderr, "  qemu: pidfile missing (%s): %v\n", pidPath, err)
	}
	conn, err := net.DialTimeout("unix", mon, 2*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  qemu: QMP monitor unreachable (%s): %v\n", mon, err)
		return
	}
	_ = conn.Close()
	fmt.Fprintf(os.Stderr, "  qemu: QMP monitor ok (%s)\n", mon)
}

func truncateForLog(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
