package apply

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hardening"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/timing"
)

type ApplyResult struct {
	OK             bool             `json:"ok"`
	Status         string           `json:"status"`
	Message        string           `json:"message"`
	RunID          string           `json:"run_id,omitempty"`
	JobID          string           `json:"job_id,omitempty"`
	GuestSteps     []map[string]any `json:"guest_steps,omitempty"`
	Errors         []string         `json:"errors,omitempty"`
	PlanPath       string           `json:"plan_path,omitempty"`
	DiagnosticPath string           `json:"diagnostic_path,omitempty"`
	// Timings says how long each phase of the apply took.
	Timings []timing.Phase `json:"timings,omitempty"`
}

type ApplyOptions struct {
	Project  *project.Project
	PlanPath string
	Plan     map[string]any // if set, skip loading PlanPath
	Client   *agent.Client
	VMDir    string
	DryRun   bool
	Resume   bool
	SkipGate bool
	Timeout  time.Duration
	LogPath  string
	// FreshInstall: this run installed Windows on the VM and nothing has changed
	// it since, so the restart before the first apply may keep the install for
	// later rebuilds.
	FreshInstall bool
}

func LoadGuestCatalogPlanFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var plan map[string]any
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, fmt.Errorf("parse catalog plan: %w", err)
	}
	return plan, nil
}

func writePlanFile(path string, plan map[string]any) error {
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func planStepCount(plan map[string]any) int {
	switch steps := plan["steps"].(type) {
	case []any:
		return len(steps)
	case []map[string]any:
		return len(steps)
	default:
		return 0
	}
}

// ApplyGuestCatalogPlan runs the pre-apply health gate then fenpod.catalog-plan via the agent.
func ApplyGuestCatalogPlan(opts ApplyOptions) ApplyResult {
	rec := timing.Start()
	res := applyGuestCatalogPlan(opts, rec)
	res.Timings = rec.Phases()
	return res
}

func applyGuestCatalogPlan(opts ApplyOptions, rec *timing.Recorder) ApplyResult {
	var errors []string
	planPath := opts.PlanPath
	plan := opts.Plan
	if plan == nil {
		if planPath == "" && opts.Project != nil {
			planPath = guest.HostCatalogPlanPath(opts.Project, opts.Project.HarnessRoot)
		}
		if planPath == "" {
			return ApplyResult{OK: false, Status: "plan_missing", Message: "catalog plan path required", Errors: []string{"pass --plan or project with .fenpod/guest-catalog-plan.json"}}
		}
		loaded, err := LoadGuestCatalogPlanFile(planPath)
		if err != nil {
			return ApplyResult{OK: false, Status: "plan_error", Message: err.Error(), Errors: []string{err.Error()}, PlanPath: planPath}
		}
		plan = loaded
	}

	n := planStepCount(plan)
	if n == 0 {
		return ApplyResult{
			OK: true, Status: "guest_ok", Message: "empty catalog plan (nothing to install)",
			PlanPath: planPath, GuestSteps: nil,
		}
	}
	if err := guest.ValidateGuestCatalogPlan(plan); err != nil {
		return ApplyResult{OK: false, Status: "plan_invalid", Message: err.Error(), Errors: []string{err.Error()}, PlanPath: planPath}
	}

	if opts.Project != nil && opts.Project.HarnessRoot != "" {
		if _, err := guest.EnrichCatalogPlanPostScripts(plan, opts.Project, opts.Project.HarnessRoot); err != nil {
			return ApplyResult{OK: false, Status: "post_script_error", Message: err.Error(), Errors: []string{err.Error()}, PlanPath: planPath}
		}
	}

	runID := ""
	if opts.Project != nil && !opts.DryRun {
		runID = scratch.ResolveApplyRunID(opts.Project, !opts.Resume)
		if opts.Resume {
			scratch.TouchApplyRunPhase(opts.Project, runID, "guest_apply_resume", "resume")
		} else {
			scratch.StartGuestApplyRun(opts.Project, runID)
			scratch.TouchApplyRunPhase(opts.Project, runID, "guest_apply_start", "guest catalog")
		}
	}

	if opts.DryRun {
		return ApplyResult{
			OK: true, Status: "dry_run", Message: fmt.Sprintf("would apply %d catalog step(s) via fenpod.catalog-plan", n),
			RunID: runID, PlanPath: planPath,
			GuestSteps: []map[string]any{{"status": "planned", "steps": n}},
		}
	}

	client, fail := resolveApplyAgentClient(opts.Client, opts.VMDir)
	if fail != nil {
		fail.PlanPath = planPath
		return *fail
	}
	if opts.Project != nil {
		syncDurableGuestIdentity(opts.Project, opts.VMDir, client)
	}

	stopArt, artErr := ensureArtifactHTTP(opts.Project)
	if artErr != nil {
		return ApplyResult{OK: false, Status: "artifact_http_error", Message: artErr.Error(),
			Errors: []string{artErr.Error()}, PlanPath: planPath}
	}
	defer stopArt()

	if !opts.SkipGate {
		guestFS := agent.GuestFiles{Client: *client}
		strict := true
		verify := hardening.VerifyGuestSetupComplete(guestFS, &strict)
		isoReady, isoCurrent, isoPath := resolveProvisioningISOSnapshot(harnessRoot(opts.Project), opts.VMDir)
		pingOK := client.Health(5 * time.Second)
		ok, gateErrs := scratch.RunPreApplyHealthGate(scratch.HealthChecks{
			VerifySetupComplete: func(s bool) (bool, string) {
				if !s {
					w := false
					r := hardening.VerifyGuestSetupComplete(guestFS, &w)
					return r.OK, r.Summary
				}
				return verify.OK, verify.Summary
			},
			Snapshot: func() hardening.DeploymentSnapshot {
				return hardening.DeploymentSnapshot{
					ProvisioningISOReady:   isoReady,
					ProvisioningISOCurrent: isoCurrent,
					GuestPingOK:            &pingOK,
				}
			},
			RebuildISO: func() (bool, error) {
				hr := harnessRoot(opts.Project)
				if hr == "" || isoPath == "" {
					return false, fmt.Errorf("harness root / ISO path required to rebuild provisioning ISO")
				}
				windowsVM := filepath.Join(hr, "packages", "windows-vm")
				// Empty catalog split still stages required plan JSON files; without
				// Catalog, ValidateProvisioningStaging fails and the health gate cannot
				// self-heal a stale ISO (seen on from-scratch resume --skip-create).
				out, err := provision.BuildProvisioningISO(provision.BuildISOOptions{
					VMDir:       windowsVM,
					HarnessRoot: hr,
					TokenVMDir:  opts.VMDir,
					OutputISO:   isoPath,
					Catalog:     provision.EmptyCatalogSplit(),
				})
				if err != nil {
					return false, err
				}
				return out != "", nil
			},
		}, nil, nil)
		if !ok {
			msg := scratch.FormatHealthGateFailure(gateErrs)
			observability.PrintOperationFailure(observability.FailureReport{
				Headline:             "Pre-apply deployment health gate failed (fail closed)",
				Errors:               gateErrs,
				HarnessRoot:          harnessRoot(opts.Project),
				Project:              opts.Project,
				IncludeGuestLogHints: true,
			})
			fb := observability.EmitGuestFailureDiagnostics(
				"pre-apply health gate", client, opts.VMDir, opts.Project, harnessRoot(opts.Project),
			)
			for _, line := range observability.FormatGuestFeedbackHints(fb) {
				fmt.Fprintln(os.Stderr, line)
			}
			return ApplyResult{
				OK: false, Status: "health_gate", Message: msg, Errors: gateErrs,
				RunID: runID, PlanPath: planPath, DiagnosticPath: fb.DiagnosticPath,
			}
		}
	}

	rec.Mark("Checks before the install")

	// One-shot clean boot after SetupComplete so FenpodAgent starts as a normal
	// auto-start service (avoids waiting on an accidental Windows Update reboot).
	// Requires host vmDir for durable marker + QMP fallback; agent-only applies skip.
	if strings.TrimSpace(opts.VMDir) != "" {
		if pub := deployprogress.Active(); pub != nil {
			pub.BeginPhase(deployprogress.PhasePostSetupReboot, "post-SetupComplete reboot")
		}
		if err := ensurePostInstallRestart(client, opts.VMDir, opts.FreshInstall); err != nil {
			errors = append(errors, err.Error())
			observability.PrintOperationFailure(observability.FailureReport{
				Headline:             "Post-SetupComplete reboot failed",
				Errors:               errors,
				HarnessRoot:          harnessRoot(opts.Project),
				Project:              opts.Project,
				IncludeGuestLogHints: true,
			})
			fb := observability.EmitGuestFailureDiagnostics(
				"post-SetupComplete reboot", client, opts.VMDir, opts.Project, harnessRoot(opts.Project),
			)
			return ApplyResult{
				OK: false, Status: "post_setupcomplete_reboot_error", Message: err.Error(), Errors: errors,
				RunID: runID, PlanPath: planPath, DiagnosticPath: fb.DiagnosticPath,
			}
		}
	}

	rec.Mark("Wait for Windows to settle and restart it")

	if hr := harnessRoot(opts.Project); hr != "" {
		if err := guest.StagePlanArtifacts(client, plan, hr); err != nil {
			errors = append(errors, err.Error())
			observability.PrintOperationFailure(observability.FailureReport{
				Headline:             "Guest catalog artifact staging failed",
				Errors:               errors,
				HarnessRoot:          hr,
				Project:              opts.Project,
				IncludeGuestLogHints: true,
			})
			fb := observability.EmitGuestFailureDiagnostics(
				"guest catalog artifact staging", client, opts.VMDir, opts.Project, hr,
			)
			return ApplyResult{
				OK: false, Status: "artifact_stage_error", Message: err.Error(), Errors: errors,
				RunID: runID, PlanPath: planPath, DiagnosticPath: fb.DiagnosticPath,
				GuestSteps: []map[string]any{{"package_id": "catalog-plan", "status": "error", "message": err.Error()}},
			}
		}
		if planPath != "" {
			_ = writePlanFile(planPath, plan)
		}
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = catalogPlanTimeout(plan)
	}
	progress := map[string]any{
		"run_id":     runID,
		"package_id": "catalog-plan",
		"provider":   "plan",
		"phase":      "guest-catalog-plan",
		"step":       1,
		"total":      1,
	}
	rec.Mark("Copy files to the VM")
	defer rec.Mark("Install software")
	if pub := deployprogress.Active(); pub != nil {
		pub.BeginPhase(deployprogress.PhaseCatalogPlan, "running fenpod.catalog-plan")
		// Packages install inside the plan: follow the guest's step events.
		defer pub.FollowGuestSteps(2 * time.Second)()
	}
	// Retry on agent restart / unreachable mid-job and exit-301 reboot passes.
	var task agent.TaskRunResult
	const catalogPlanInterruptAttempts = 5
	maxRebootPasses := env.CatalogRebootPasses()
	rebootPass := 0
	var busyStart time.Time
catalogPlanLoop:
	for rebootPass = 0; rebootPass < maxRebootPasses; rebootPass++ {
		busyStart = time.Time{} // each busy episode gets the whole plan time limit
		for attempt := 1; attempt <= catalogPlanInterruptAttempts; attempt++ {
			task = client.RunCatalogPlanTask(plan, agent.CatalogPlanTaskOptions{
				LogPath:  opts.LogPath,
				Timeout:  timeout,
				RunID:    runID,
				Progress: progress,
			})
			if catalogPlanOwnRunBusy(task, runID) {
				// Our own first post is still running in the VM (older agents
				// answer "already running" instead of attaching): wait on its
				// own budget, bounded by the plan timeout, not the interrupt one.
				if busyStart.IsZero() {
					busyStart = time.Now()
				}
				if wait, ok := catalogPlanBusyWait(time.Since(busyStart), timeout); ok {
					fmt.Fprintf(os.Stderr, "Catalog-plan still running in the VM (run %s); waiting %s…\n", runID, wait)
					time.Sleep(wait)
					attempt--
					continue
				}
				break
			}
			busyStart = time.Time{}
			if catalogPlanInterrupted(task) && attempt < catalogPlanInterruptAttempts {
				fmt.Fprintf(os.Stderr,
					"Catalog-plan interrupted (exit=%d job=%s); retry %d/%d…\n",
					task.ExitCode, strings.TrimSpace(task.JobID), attempt+1, catalogPlanInterruptAttempts,
				)
				if detail := strings.TrimSpace(task.Error); detail != "" {
					fmt.Fprintf(os.Stderr, "  error: %s\n", truncateForLog(detail, 400))
				}
				logGuestInterruptDiagnostics(client, opts.VMDir)
				time.Sleep(time.Duration(attempt) * 5 * time.Second)
				if err := waitGuestReady(client, 180*time.Second); err != nil {
					task.OK = false
					if task.Error == "" {
						task.Error = "guest not ready after catalog-plan interrupt: " + err.Error()
					}
					fmt.Fprintf(os.Stderr, "Catalog-plan interrupt recovery failed: %v\n", err)
					break catalogPlanLoop
				}
				fmt.Fprintf(os.Stderr, "Catalog-plan: guest ready — re-posting plan (interrupt attempt %d)\n", attempt+1)
				continue
			}
			break
		}
		if isCatalogRebootExit(task.ExitCode) {
			if rebootPass+1 >= maxRebootPasses {
				task.OK = false
				task.Error = fmt.Sprintf(
					"catalog plan exit 301 after max reboot passes (FENPOD_CATALOG_REBOOT_PASSES=%d)",
					maxRebootPasses,
				)
				break
			}
			if err := waitGuestAfterCatalogReboot(client, opts.Project, opts.VMDir); err != nil {
				task.OK = false
				task.Error = "Guest not ready after catalog reboot: " + err.Error()
				break
			}
			fmt.Fprintln(os.Stderr, "Guest online after reboot — re-running catalog plan (agent task)")
			continue
		}
		break
	}
	importGuestStepHistory(client)
	if !task.OK || task.ExitCode != 0 {
		errMsg := task.Error
		if errMsg == "" {
			errMsg = task.Stderr
		}
		if errMsg == "" {
			errMsg = fmt.Sprintf("catalog-plan task failed (exit %d)", task.ExitCode)
		}
		errors = append(errors, errMsg)
		hr := harnessRoot(opts.Project)
		observability.RecordGuestControlRun(hr, observability.GuestControlRun{
			Title:      "guest catalog-plan",
			ReturnCode: task.ExitCode,
			Stdout:     task.Stdout,
			Stderr:     task.Stderr,
			Context:    "catalog",
			Project:    opts.Project,
		})
		observability.PrintOperationFailure(observability.FailureReport{
			Headline:             "Guest catalog plan apply failed",
			Errors:               errors,
			HarnessRoot:          hr,
			Project:              opts.Project,
			IncludeGuestLogHints: true,
		})
		if hint := networkFailureHint(errMsg, opts.Project, opts.VMDir); hint != "" {
			fmt.Fprintln(os.Stderr, hint)
		}
		fb := observability.EmitGuestFailureDiagnostics(
			"guest catalog plan apply", client, opts.VMDir, opts.Project, hr,
		)
		for _, line := range observability.FormatGuestFeedbackHints(fb) {
			fmt.Fprintln(os.Stderr, line)
		}
		if opts.Project != nil {
			scratch.RecordGuestPackageCheckpoint(opts.Project, runID, "catalog-plan", "plan", "error", errMsg)
		}
		return ApplyResult{
			OK: false, Status: "guest_error", Message: errMsg, Errors: errors,
			RunID: runID, JobID: task.JobID, PlanPath: planPath, DiagnosticPath: fb.DiagnosticPath,
			GuestSteps: []map[string]any{{"package_id": "catalog-plan", "status": "error", "message": errMsg}},
		}
	}

	observability.RecordGuestControlRun(harnessRoot(opts.Project), observability.GuestControlRun{
		Title:      "guest catalog-plan",
		ReturnCode: task.ExitCode,
		Stdout:     task.Stdout,
		Stderr:     task.Stderr,
		Context:    "catalog",
		Project:    opts.Project,
	})
	if opts.Project != nil {
		scratch.RecordGuestPackageCheckpoint(opts.Project, runID, "catalog-plan", "plan", "ok", "")
		scratch.TouchApplyRunPhase(opts.Project, runID, "guest_apply_done", "ok")
	}
	return ApplyResult{
		OK: true, Status: "guest_ok", Message: "Guest catalog plan applied via agent.",
		RunID: runID, JobID: task.JobID, PlanPath: planPath,
		GuestSteps: []map[string]any{{"package_id": "catalog-plan", "status": "ok", "steps": n}},
	}
}

func harnessRoot(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	return proj.HarnessRoot
}

// resolveProvisioningISOSnapshot mirrors automate.auditExisting ISO freshness checks.
func resolveProvisioningISOSnapshot(harnessRoot, vmDir string) (ready bool, current *bool, isoPath string) {
	if harnessRoot == "" {
		return false, nil, ""
	}
	var candidates []string
	if strings.TrimSpace(vmDir) != "" {
		candidates = append(candidates, filepath.Join(vmDir, "cache", env.ProvisioningISOFilename()))
	}
	candidates = append(candidates, filepath.Join(harnessRoot, "packages", "windows-vm", "cache", env.ProvisioningISOFilename()))
	for _, cand := range candidates {
		st, err := os.Stat(cand)
		if err != nil || st.IsDir() {
			continue
		}
		isoPath = cand
		ready = true
		break
	}
	if !ready {
		return false, nil, ""
	}
	windowsVM := filepath.Join(harnessRoot, "packages", "windows-vm")
	cur := provision.ProvisioningISOIsCurrent(isoPath, windowsVM, harnessRoot, vmDir)
	return true, &cur, isoPath
}

func catalogPlanInterrupted(task agent.TaskRunResult) bool {
	blob := strings.ToLower(task.Error + " " + task.Stderr + " " + task.Stdout)
	if task.ExitCode == -1 {
		return true
	}
	return strings.Contains(blob, "stale persisted status") ||
		strings.Contains(blob, "agent restarted while job was in-flight") ||
		strings.Contains(blob, "agent may have restarted") ||
		strings.Contains(blob, "agent unreachable while job was in-flight") ||
		strings.Contains(blob, "job was in-memory only") ||
		strings.Contains(blob, "job not found")
}

// catalogPlanOwnRunBusy reports the agent's "already running" answer (exit 75)
// that names this host's own run: the first post is still running in the VM, so
// the host waits and re-posts (a current agent attaches to it) instead of failing.
func catalogPlanOwnRunBusy(task agent.TaskRunResult, runID string) bool {
	runID = strings.TrimSpace(runID)
	if task.ExitCode != 75 || runID == "" {
		return false
	}
	return strings.Contains(task.Error+" "+task.Stderr+" "+task.Stdout, "(run "+runID+")")
}

// catalogPlanBusyPoll is the pause between re-posts while our own run is busy.
const catalogPlanBusyPoll = 15 * time.Second

// catalogPlanBusyWait returns how long to wait before re-posting while our own
// run is still busy in the VM, and false once the plan timeout is used up.
func catalogPlanBusyWait(elapsed, timeout time.Duration) (time.Duration, bool) {
	if timeout <= 0 || elapsed >= timeout {
		return 0, false
	}
	if left := timeout - elapsed; left < catalogPlanBusyPoll {
		return left, true
	}
	return catalogPlanBusyPoll, true
}

func waitGuestReady(client *agent.Client, timeout time.Duration) error {
	if client == nil {
		return fmt.Errorf("nil agent client")
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok, _ := client.ReadyDetail(5 * time.Second); ok {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("agent /v1/ready not ok within %s", timeout)
}
