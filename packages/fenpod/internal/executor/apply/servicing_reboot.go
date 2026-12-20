package apply

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// pendingServicingRebootReasons reads /v1/info quiescence for CBS/WU reboot-needed labels.
func pendingServicingRebootReasons(client *agent.Client) []string {
	if client == nil || !env.ServicingRebootDrainEnabled() {
		return nil
	}
	info := client.Info(12 * time.Second)
	if info == nil {
		return nil
	}
	return agent.RebootPendingReasons(agent.QuiescenceFromInfo(info).Busy)
}

// drainPendingServicingReboot soft-reboots when Windows reports reboot-pending
// (packages pending / WU reboot required). Skips when unset or already quiet of
// those signals. Refuses to reboot while TiWorker/DISM are still actively running.
func drainPendingServicingReboot(
	client *agent.Client,
	proj *project.Project,
	vmDir, context string,
) error {
	if client == nil || !env.ServicingRebootDrainEnabled() {
		return nil
	}
	pending := pendingServicingRebootReasons(client)
	if len(pending) == 0 {
		return nil
	}
	ctx := strings.TrimSpace(context)
	if ctx == "" {
		ctx = "guest package"
	}
	fmt.Fprintf(os.Stderr,
		"Windows servicing reboot pending (%s) — quiet-drain then soft-reboot before %s\n",
		strings.Join(pending, "; "), ctx,
	)

	quietBudget := env.PostSetupCompleteQuietWait()
	if quietBudget > 15*time.Minute {
		quietBudget = 15 * time.Minute
	}
	printDue := everyInterval(30 * time.Second)
	quietOK, quietDetail := client.WaitQuietForReboot(postSetupCompleteQuietDrainOpts(quietBudget,
		func(elapsed time.Duration, activeBusy []string, guestDetail []string) {
			if printDue(elapsed) {
				if len(activeBusy) == 0 {
					fmt.Fprintf(os.Stderr, "  servicing reboot: still waiting for min quiet (%s)\n", elapsed.Round(time.Second))
				} else {
					fmt.Fprintf(os.Stderr, "  servicing reboot: guest busy (%s): %v\n", elapsed.Round(time.Second), activeBusy)
					for _, d := range guestDetail {
						fmt.Fprintf(os.Stderr, "    %s\n", d)
					}
				}
			}
		},
	))
	if !quietOK && agent.ServicingUnsettledDetail(quietDetail) {
		return fmt.Errorf("refusing soft-reboot while Windows servicing is active: %s", quietDetail)
	}
	if quietOK {
		fmt.Fprintf(os.Stderr, "Servicing reboot: %s — rebooting guest\n", quietDetail)
	} else {
		fmt.Fprintf(os.Stderr, "Servicing reboot: quiet wait ended (%s) — rebooting anyway\n", quietDetail)
	}

	if strings.TrimSpace(vmDir) != "" {
		if err := restoreRebootActionWithRetry(vmDir, 3); err != nil {
			fmt.Fprintf(os.Stderr, "WARN: restore reboot action before servicing reboot: %v\n", err)
		}
	}
	err := client.RequestRebootRetry(
		"servicing-reboot-pending",
		5,
		env.PostSetupCompleteRebootAttempts(),
		env.PostSetupCompleteRebootHTTPTimeout(),
	)
	if err != nil && !agent.RebootRequestLikelyAccepted(err) {
		return fmt.Errorf("servicing soft-reboot request: %w", err)
	}
	if settle := env.PostSetupCompleteRebootSettle(); settle > 0 {
		time.Sleep(settle)
	}
	if err := waitGuestAfterReboot(client, proj, vmDir, waitGuestAfterRebootParams{
		Label:   "servicing soft-reboot",
		Timeout: env.ServicingRebootWaitTimeout(),
	}); err != nil {
		return fmt.Errorf("guest not ready after servicing soft-reboot: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Servicing reboot complete — continuing %s\n", ctx)
	return nil
}

// drainPendingServicingRebootSoft runs drainPendingServicingReboot. On failure,
// softRetry=true means the caller's outer GuestPackageFailureRetries loop should
// continue instead of aborting the whole apply (human relaunch).
func drainPendingServicingRebootSoft(
	client *agent.Client,
	proj *project.Project,
	vmDir, context, provider, packageID string,
	failAttempt, extraFails int,
) (msg string, softRetry bool) {
	if err := drainPendingServicingReboot(client, proj, vmDir, context); err != nil {
		msg = "servicing reboot drain failed: " + err.Error()
		if failAttempt < extraFails {
			fmt.Fprintf(os.Stderr,
				"%s %s: %s — will soft-retry drain (%d/%d)\n",
				provider, packageID, msg, failAttempt+1, extraFails,
			)
			return msg, true
		}
		return msg, false
	}
	return "", false
}

// handleServicingRebootPass upgrades a failed package run into a reboot pass when
// /v1/info still shows CBS/WU reboot-pending. Returns handled=true when the caller
// should continue the attempt loop (msg empty) or abort (msg set).
func handleServicingRebootPass(
	client *agent.Client,
	proj *project.Project,
	vmDir, provider, packageID string,
	need *bool,
	kind *string,
	run agent.TaskRunResult,
	attempt, maxPasses int,
) (handled bool, msg string) {
	if need == nil || kind == nil || (*need) || (run.OK && run.ExitCode == 0) {
		return false, ""
	}
	reasons := pendingServicingRebootReasons(client)
	if len(reasons) == 0 {
		return false, ""
	}
	*need, *kind = true, "servicing-reboot-pending"
	fmt.Fprintf(os.Stderr,
		"%s %s: failure with Windows reboot pending (%s) — soft-rebooting then retrying\n",
		provider, packageID, strings.Join(reasons, "; "),
	)
	if attempt >= maxPasses {
		return true, fmt.Sprintf(
			"%s %s (servicing-reboot-pending) but retry limit reached (%d passes; set FENPOD_GUEST_SCRIPT_REBOOT_PASSES)",
			provider, packageID, maxPasses,
		)
	}
	if err := drainPendingServicingReboot(client, proj, vmDir, provider+" "+packageID+" after failure"); err != nil {
		return true, "Guest not ready after " + provider + " servicing reboot: " + err.Error()
	}
	return true, ""
}
