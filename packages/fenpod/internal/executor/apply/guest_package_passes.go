package apply

import (
	"fmt"
	"os"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// guestPackagePassOpts drives the soft-fail × reboot-pass loop shared by
// guest_script, guest_url_catalog, and agent_task providers.
type guestPackagePassOpts struct {
	Client    *agent.Client
	Project   *project.Project
	VMDir     string
	PackageID string
	// Provider is the catalog provider id (guest_script / guest_url_catalog / agent_task).
	Provider string
	// LogLabel prefixes stderr progress lines (e.g. "agent_task pkg (fenpod.repo-sync)").
	LogLabel string
	Timeout  time.Duration
	// OKMessage is stored on success (row["message"]).
	OKMessage string
	// FailFallback builds the final error when retries are exhausted.
	FailFallback func(run agent.TaskRunResult) string
	// RunOnce executes one guest attempt (no reboot/drain logic).
	RunOnce func() agent.TaskRunResult
}

// runGuestPackageWithPasses runs soft-failure retries around reboot passes.
// Behavior matches the previous per-provider nested loops exactly.
func runGuestPackageWithPasses(opts guestPackagePassOpts, row map[string]any) (map[string]any, string) {
	maxPasses := env.GuestScriptRebootPasses()
	extraFails := env.GuestPackageFailureRetries()
	var run agent.TaskRunResult
	for failAttempt := 0; failAttempt <= extraFails; failAttempt++ {
		if failAttempt > 0 {
			msg := guestPackageFailureMessage(run, opts.FailFallback(run))
			fmt.Fprintf(os.Stderr, "%s: soft-failure retry %d/%d after: %s\n",
				opts.LogLabel, failAttempt, extraFails, truncateForLog(msg, 240))
			sleepGuestPackageFailureRetry(failAttempt)
		}
		for attempt := 1; attempt <= maxPasses; attempt++ {
			fmt.Fprintf(os.Stderr, "%s: starting attempt %d/%d (timeout=%s)\n",
				opts.LogLabel, attempt, maxPasses, opts.Timeout.Round(time.Second))
			if drainMsg, soft := drainPendingServicingRebootSoft(
				opts.Client, opts.Project, opts.VMDir, opts.Provider+" "+opts.PackageID,
				opts.Provider, opts.PackageID, failAttempt, extraFails,
			); drainMsg != "" {
				run = agent.TaskRunResult{OK: false, ExitCode: 1, Error: drainMsg}
				if soft {
					break
				}
				row["status"] = "error"
				row["message"] = drainMsg
				return row, drainMsg
			}
			run = opts.RunOnce()
			need, kind := guestPackageNeedsRebootPass(run)
			if handled, msg := handleServicingRebootPass(
				opts.Client, opts.Project, opts.VMDir, opts.Provider, opts.PackageID,
				&need, &kind, run, attempt, maxPasses,
			); handled {
				if msg != "" {
					row["status"] = "error"
					row["message"] = msg
					row["returncode"] = run.ExitCode
					return row, msg
				}
				continue
			}
			if !need {
				break
			}
			if attempt >= maxPasses {
				msg := fmt.Sprintf(
					"%s %s (%s) but retry limit reached (%d passes; set FENPOD_GUEST_SCRIPT_REBOOT_PASSES)",
					opts.Provider, kind, opts.PackageID, maxPasses,
				)
				row["status"] = "error"
				row["message"] = msg
				row["returncode"] = run.ExitCode
				return row, msg
			}
			if err := recoverGuestPackageRebootPass(
				opts.Client, opts.Project, opts.VMDir, opts.Provider, opts.PackageID,
				kind, attempt, maxPasses, run,
			); err != nil {
				msg := "Guest not ready after " + opts.Provider + " " + kind + ": " + err.Error()
				row["status"] = "error"
				row["message"] = msg
				row["returncode"] = run.ExitCode
				return row, msg
			}
		}
		if run.OK && run.ExitCode == 0 {
			row["status"] = "ok"
			row["message"] = opts.OKMessage
			row["returncode"] = 0
			return row, ""
		}
	}
	msg := guestPackageFailureMessage(run, opts.FailFallback(run))
	row["status"] = "error"
	row["message"] = msg
	row["returncode"] = run.ExitCode
	return row, msg
}
