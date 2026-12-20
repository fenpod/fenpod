package catalog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/steptime"
	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"
)

// ValidatePlan checks plan document invariants (shared with host via fenpod-core).
func ValidatePlan(plan Plan) error {
	return corecatalog.ValidatePlan(plan)
}

// RunPlan executes catalog plan steps with optional continue-on-error.
func RunPlan(ctx context.Context, plan Plan, rep *progress.Reporter, logPath, workdir string, continueOnError bool) (PlanRunResult, error) {
	if err := ValidatePlan(plan); err != nil {
		return PlanRunResult{}, err
	}
	scope := fsutil.DefaultScope(workdir)
	if resolved, err := ResolveLogPath(scope, logPath); err != nil {
		return PlanRunResult{}, fmt.Errorf("invalid log_path: %w", err)
	} else if resolved != "" {
		logPath = resolved
	}

	runState := &RunState{}

	if len(plan.Steps) == 0 {
		_ = AppendInstallLog(logPath, "Empty plan - nothing to install")
		if rep != nil && rep.Enabled() {
			_ = rep.Send(progress.StatusOK, "empty plan - nothing to install")
		}
		return PlanRunResult{StepsRun: 0, ExitCode: ExitSuccess, Message: "empty plan"}, nil
	}

	total := len(plan.Steps)
	_ = AppendInstallLog(logPath, fmt.Sprintf("catalog plan loaded (%d step(s), version %d)", total, plan.Version))
	if rep != nil && rep.Enabled() {
		rep.SetStep(0, total)
		_ = rep.Send(progress.StatusRunning, fmt.Sprintf("plan loaded (%d step(s))", total))
	}

	failures := 0
	for idx, step := range plan.Steps {
		stepNum := idx + 1
		pkgID := step.PackageID
		provider := step.Provider
		if rep != nil && rep.Enabled() {
			rep.SetStep(stepNum, total)
			taskPct := 0
			if total > 0 {
				taskPct = (stepNum * 100) / total
			}
			observability.Default().SetLocalTaskPct(taskPct, pkgID)
			_ = rep.Send(progress.StatusRunning, fmt.Sprintf("starting %s (%s)", pkgID, provider))
		}
		_ = AppendInstallLog(logPath, fmt.Sprintf("=== step %d/%d %s (%s) ===", stepNum, total, pkgID, provider))
		observability.Default().SetWaitingOn(fmt.Sprintf("catalog step %s (%s)", pkgID, provider))
		stepStarted := time.Now()
		stepKey := "package:" + pkgID
		pending := make([]string, 0, total-stepNum)
		for _, later := range plan.Steps[idx+1:] {
			pending = append(pending, "package:"+later.PackageID)
		}
		stopTiming := observability.WatchStepTiming(steptime.Load(), stepKey, stepStarted, pending)

		if provider == "exe" && strings.HasPrefix(pkgID, "vc-redist-") {
			if skipVCRedist(pkgID) {
				stopTiming()
				observability.Default().ClearWaitingOn()
				_ = AppendInstallLog(logPath, "skip "+pkgID+" (runtime present)")
				if rep != nil && rep.Enabled() {
					_ = rep.Send(progress.StatusSkipped, pkgID+" already installed")
				}
				continue
			}
		}

		onProgress := func(st, msg string) {
			if rep == nil || !rep.Enabled() {
				return
			}
			_ = rep.Send(progress.StatusFromProvider(st), msg)
		}

		result, err := RunProviderStepWithNetworkRetry(ctx, step, ProviderContext{
			LogPath:    logPath,
			OnProgress: onProgress,
			State:      runState,
			Paths:      scope,
		})
		stopTiming()
		observability.Default().ClearWaitingOn()
		if result.Status != "skipped" {
			steptime.RecordOutcome(stepKey, time.Since(stepStarted), err == nil)
		}
		if err != nil {
			failures++
			_ = AppendInstallLog(logPath, fmt.Sprintf("ERROR %s: %v", pkgID, err))
			if rep != nil && rep.Enabled() {
				_ = rep.Send(progress.StatusError, err.Error())
			}
			if !continueOnError {
				return PlanRunResult{
					StepsRun: stepNum,
					Failures: failures,
					ExitCode: 1,
					Message:  err.Error(),
				}, err
			}
			continue
		}
		st := result.Status
		if st == "" {
			st = "ok"
		}
		if rep != nil && rep.Enabled() {
			status := progress.StatusOK
			if st == "skipped" {
				status = progress.StatusSkipped
			}
			_ = rep.Send(status, fmt.Sprintf("%s finished (%s)", pkgID, st))
		}
	}

	if failures > 0 {
		msg := fmt.Sprintf("%d catalog step(s) failed (see %s)", failures, logPath)
		if rep != nil && rep.Enabled() {
			_ = rep.Send(progress.StatusError, msg)
		}
		return PlanRunResult{StepsRun: total, Failures: failures, ExitCode: 1, Message: msg}, fmt.Errorf("%s", msg)
	}

	rebootNeeded := runState.RebootRequested
	if pendingReboot() && !rebootNeeded {
		_ = AppendInstallLog(logPath,
			"WARN: guest pending reboot (registry) but no installer in this run requested reboot - completing without shutdown")
	}
	if rebootNeeded {
		_ = AppendInstallLog(logPath, "Catalog plan done; reboot required before further installs")
		if rep != nil && rep.Enabled() {
			_ = rep.Send(progress.StatusRunning, "reboot required before further installs")
		}
		writePlanExitCode(logPath, CatalogRebootExit)
		return PlanRunResult{
			StepsRun:        total,
			RebootRequested: true,
			ExitCode:        CatalogRebootExit,
			Message:         "reboot required",
		}, nil
	}

	msg := fmt.Sprintf("Catalog plan complete (%d steps)", total)
	_ = AppendInstallLog(logPath, msg)
	if rep != nil && rep.Enabled() {
		_ = rep.Send(progress.StatusOK, "catalog plan complete")
	}
	writePlanExitCode(logPath, ExitSuccess)
	return PlanRunResult{StepsRun: total, ExitCode: ExitSuccess, Message: msg}, nil
}

func skipVCRedist(pkgID string) bool {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = `C:\Windows`
	}
	dll := filepath.Join(windir, "System32", "vcruntime140.dll")
	if strings.Contains(pkgID, "x86") {
		dll = filepath.Join(windir, "SysWOW64", "vcruntime140.dll")
	}
	_, err := os.Stat(dll)
	return err == nil
}

func writePlanExitCode(logPath string, code int) {
	dir := filepath.Dir(logPath)
	if dir == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "catalog-plan.exitcode"), []byte(fmt.Sprintf("%d", code)), 0o644)
}
