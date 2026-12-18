package apply

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agentupgrade"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
)

// CatalogPlanExitReboot matches Install-FenpodCatalogPlan / agent_task reboot signal.
const CatalogPlanExitReboot = 301

// GuestScriptInstallOptions drives guest_script / guest_url_catalog apply.
type GuestScriptInstallOptions struct {
	Project  *project.Project
	Packages []catalog.ResolvedPackage
	Client   *agent.Client
	VMDir    string
	DryRun   bool
	RunID    string
	// Resume skips packages already ok in the current-run checkpoint (smokes always run).
	Resume bool
	// FromScratch clears durable-ok + in-run checkpoint so every package runs on a clean VM.
	FromScratch bool
}

// GuestScriptInstalls runs guest_script, guest_url_catalog, agent_task, and agent_upgrade
// packages via the agent (Python run_guest_script_installs parity).
func GuestScriptInstalls(opts GuestScriptInstallOptions) ApplyResult {
	// Keep state/install order. SortGuestPackages is for catalog-plan only and would
	// place guest_script before guest_url_catalog (breaking sumex download→install).
	pkgs := guest.FilterGuestScriptPackages(opts.Packages)
	pkgs = guest.FilterGuestScriptPackagesByID(pkgs, env.GuestScriptOnlyPackageIDs())
	if opts.FromScratch && opts.Project != nil {
		scratch.ClearFromScratchApplyState(opts.Project)
	}
	client := opts.Client
	if !opts.DryRun {
		var fail *ApplyResult
		client, fail = resolveApplyAgentClient(opts.Client, opts.VMDir)
		if fail != nil {
			return *fail
		}
	} else if err := verifyGuestProtocols(client); err != nil {
		return ApplyResult{OK: false, Status: "protocol_error", Message: err.Error(), Errors: []string{err.Error()}}
	}
	// Bind durable skips to this guest reincarnation before filtering.
	if opts.Project != nil {
		syncDurableGuestIdentity(opts.Project, opts.VMDir, client)
	}
	if len(pkgs) > 0 && opts.Project != nil {
		ids := make([]string, 0, len(pkgs))
		byID := make(map[string]catalog.ResolvedPackage, len(pkgs))
		for _, p := range pkgs {
			ids = append(ids, p.PackageID)
			byID[p.PackageID] = p
		}
		remaining, skippedResume := scratch.FilterPackageIDsForResume(opts.Project, ids, opts.Resume)
		remaining, skippedDurable := scratch.FilterPackagesSkipCompleted(opts.Project, remaining)
		if n := len(skippedResume) + len(skippedDurable); n > 0 {
			fmt.Fprintf(os.Stderr, "Skipping %d already-ok guest package(s) (resume=%d durable=%d); smoke/login/deploy always re-run\n",
				n, len(skippedResume), len(skippedDurable))
		}
		filtered := make([]catalog.ResolvedPackage, 0, len(remaining))
		for _, id := range remaining {
			if p, ok := byID[id]; ok {
				filtered = append(filtered, p)
			}
		}
		pkgs = filtered
	}
	if len(pkgs) == 0 {
		return ApplyResult{
			OK: true, Status: "noop",
			Message: "No guest_script / guest_url_catalog packages to apply.",
		}
	}
	hr := harnessRoot(opts.Project)
	if opts.DryRun {
		steps := make([]map[string]any, 0, len(pkgs))
		for _, p := range pkgs {
			row := map[string]any{
				"package_id": p.PackageID, "provider": p.Provider, "status": "planned",
			}
			install := p.Install
			if install == nil {
				install = map[string]any{}
			}
			switch p.Provider {
			case "agent_task":
				task, payload := agentTaskSpec(install, p.PackageID)
				row["message"] = fmt.Sprintf("agent_task %s payload=%v", task, payload)
			case "agent_upgrade":
				row["message"] = fmt.Sprintf("agent_upgrade wait_timeout=%ds", agentUpgradeWaitSec(install))
			}
			steps = append(steps, row)
		}
		return ApplyResult{
			OK: true, Status: "dry_run",
			Message:    fmt.Sprintf("would apply %d guest_script/guest_url_catalog package(s)", len(pkgs)),
			GuestSteps: steps,
		}
	}

	stopArt, artErr := ensureArtifactHTTP(opts.Project)
	if artErr != nil {
		return ApplyResult{OK: false, Status: "artifact_http_error", Message: artErr.Error(),
			Errors: []string{artErr.Error()}}
	}
	defer stopArt()

	var steps []map[string]any
	var errors []string
	recordOK := func(pkg catalog.ResolvedPackage, step map[string]any) {
		observability.RecordGuestControlRun(hr, observability.GuestControlRun{
			Title:      pkg.Provider + " · " + pkg.PackageID,
			ReturnCode: 0,
			Stdout:     fmt.Sprint(step["message"]),
			Context:    "catalog",
			Project:    opts.Project,
		})
		if opts.Project != nil && opts.RunID != "" {
			scratch.RecordGuestPackageCheckpoint(opts.Project, opts.RunID, pkg.PackageID, pkg.Provider, "ok", fmt.Sprint(step["message"]))
		}
		if opts.Project != nil {
			scratch.RecordDurablePackageOK(opts.Project, pkg.PackageID, pkg.Provider)
		}
	}
	failPartial := func(pkgID, errMsg string) ApplyResult {
		errors = append(errors, errMsg)
		observability.RecordGuestControlRun(hr, observability.GuestControlRun{
			Title: "guest · " + pkgID, ReturnCode: 1, Stderr: errMsg, Context: "catalog", Project: opts.Project,
		})
		observability.PrintOperationFailure(observability.FailureReport{
			Headline: "Guest script package failed", Errors: errors,
			HarnessRoot: hr, Project: opts.Project, IncludeGuestLogHints: true,
		})
		fb := observability.EmitGuestFailureDiagnostics(
			"guest "+pkgID, client, opts.VMDir, opts.Project, hr,
		)
		return ApplyResult{
			OK: false, Status: "guest_partial_failure",
			Message: fmt.Sprintf("guest_script stopped after %s failed (later steps not run; fix and re-apply)", pkgID),
			Errors:  errors, GuestSteps: steps, DiagnosticPath: fb.DiagnosticPath, RunID: opts.RunID,
		}
	}

	packageIDs := make([]string, len(pkgs))
	for i, pkg := range pkgs {
		packageIDs[i] = pkg.PackageID
	}
	for i := 0; i < len(pkgs); {
		if ovSteps, next, errMsg, handled := tryRunVisualStudioWithOverlap(
			client, opts.Project, hr, pkgs, i, opts.RunID, opts.VMDir,
		); handled {
			steps = append(steps, ovSteps...)
			failID := pkgs[i].PackageID
			for _, st := range ovSteps {
				pid, _ := st["package_id"].(string)
				prov, _ := st["provider"].(string)
				status, _ := st["status"].(string)
				if pid == "" {
					continue
				}
				if status == "ok" {
					recordOK(catalog.ResolvedPackage{PackageID: pid, Provider: prov}, st)
				} else if errMsg != "" {
					failID = pid
				}
			}
			if errMsg != "" {
				return failPartial(failID, errMsg)
			}
			i = next
			continue
		}

		pkg := pkgs[i]
		i++
		rememberPackageWindow(pkg.PackageID, i-1, packageIDs)
		fmt.Fprintf(os.Stderr, "guest package start provider=%s package=%s\n", pkg.Provider, pkg.PackageID)
		pkgStarted := time.Now()
		if pub := deployprogress.Active(); pub != nil {
			// Spread package index across the guest-packages phase.
			pct := 0
			if len(pkgs) > 0 {
				pct = (i - 1) * 100 / len(pkgs)
			}
			pub.SetTask(pkg.PackageID, pkg.PackageID, pct, "running",
				fmt.Sprintf("starting %s (%d/%d)", pkg.PackageID, i, len(pkgs)))
		}
		captureApplyScreenshot(opts.VMDir, "apply-start-"+sanitizeShotLabel(pkg.PackageID))
		step, errMsg := runOneGuestScriptPackage(client, opts.Project, hr, pkg, opts.RunID, opts.VMDir)
		deployprogress.NoteResult("package:"+pkg.PackageID, time.Since(pkgStarted), errMsg == "")
		importGuestStepHistory(client)
		steps = append(steps, step)
		if errMsg != "" {
			captureApplyScreenshot(opts.VMDir, "apply-fail-"+sanitizeShotLabel(pkg.PackageID))
			return failPartial(pkg.PackageID, errMsg)
		}
		captureApplyScreenshot(opts.VMDir, "apply-ok-"+sanitizeShotLabel(pkg.PackageID))
		recordOK(pkg, step)
	}
	return ApplyResult{
		OK: true, Status: "guest_ok",
		Message:    fmt.Sprintf("Applied %d guest_script/guest_url_catalog package(s).", len(pkgs)),
		GuestSteps: steps, RunID: opts.RunID,
	}
}

func runOneGuestScriptPackage(
	client *agent.Client, proj *project.Project, harnessRoot string, pkg catalog.ResolvedPackage, runID, vmDir string,
) (map[string]any, string) {
	_ = runID
	install := pkg.Install
	if install == nil {
		install = map[string]any{}
	}
	row := map[string]any{
		"spec": pkg.Spec.Raw, "package_id": pkg.PackageID, "provider": pkg.Provider,
	}
	switch pkg.Provider {
	case "guest_script":
		return runGuestScriptProvider(client, proj, harnessRoot, pkg, install, row, vmDir)
	case "guest_url_catalog":
		return runGuestURLCatalogProvider(client, proj, harnessRoot, pkg, install, row, vmDir)
	case "agent_task":
		return runAgentTaskProvider(client, proj, pkg, install, row, vmDir)
	case "agent_upgrade":
		return runAgentUpgradeProvider(client, install, row)
	default:
		return failGuestScriptRow(row, fmt.Sprintf("unsupported guest script provider %q", pkg.Provider))
	}
}

func runGuestScriptProvider(
	client *agent.Client, proj *project.Project, harnessRoot string,
	pkg catalog.ResolvedPackage, install map[string]any, row map[string]any, vmDir string,
) (map[string]any, string) {
	hostScript, err := guest.ResolveGuestScriptHostPath(proj, install, harnessRoot)
	if err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	raw, err := os.ReadFile(hostScript)
	if err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	guestName := filepath.Base(hostScript)
	guestPath := guest.GuestScriptPathInGuest(guestName)
	if err := client.WriteFileRetry(guestPath, raw, 60*time.Second, 0); err != nil {
		return failGuestScriptRow(row, "script copy failed: "+err.Error())
	}
	if err := stageGuestScriptCopies(client, proj, harnessRoot, install); err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	timeout := time.Duration(env.ResolveGuestScriptTimeoutMs(install)) * time.Millisecond
	return runGuestPackageWithPasses(guestPackagePassOpts{
		Client: client, Project: proj, VMDir: vmDir,
		PackageID: pkg.PackageID, Provider: "guest_script",
		LogLabel:  "guest_script " + pkg.PackageID,
		Timeout:   timeout,
		OKMessage: "guest_script finished",
		FailFallback: func(run agent.TaskRunResult) string {
			return fmt.Sprintf("guest_script exit %d", run.ExitCode)
		},
		RunOnce: func() agent.TaskRunResult {
			return client.RunGuestScriptTaskOpts(agent.GuestScriptTaskOptions{
				ScriptPath: guestPath,
				Argv:       guest.GuestScriptArgv(install),
				Timeout:    timeout,
				OnTick:     packageProgressTicker(vmDir, pkg.PackageID),
				TickEvery:  packageTick,
			})
		},
	}, row)
}

func runGuestURLCatalogProvider(
	client *agent.Client, proj *project.Project, harnessRoot string,
	pkg catalog.ResolvedPackage, install map[string]any, row map[string]any, vmDir string,
) (map[string]any, string) {
	workspace := ""
	if proj != nil {
		workspace = proj.WorkspaceRoot
	}
	hostManifest, guestName, err := catalog.MaterializeGuestURLCatalogManifest(
		harnessRoot, workspace, install, pkg.PackageID,
	)
	if err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	raw, err := os.ReadFile(hostManifest)
	if err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	guestManifest := guest.GuestURLCatalogGuestManifestPath(guestName)
	if err := client.WriteFileRetry(guestManifest, raw, 60*time.Second, 0); err != nil {
		return failGuestScriptRow(row, "manifest copy failed: "+err.Error())
	}
	if err := stageGuestScriptCopies(client, proj, harnessRoot, install); err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	timeout, err := guest.GuestURLCatalogScriptTimeout(proj, install, harnessRoot, pkg.PackageID)
	if err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	if err := guest.EnsureGuestURLCatalogInstallScript(client, harnessRoot); err != nil {
		return failGuestScriptRow(row, err.Error())
	}
	staging := ""
	if s, ok := install["staging_dir"].(string); ok {
		staging = strings.TrimSpace(s)
	}
	return runGuestPackageWithPasses(guestPackagePassOpts{
		Client: client, Project: proj, VMDir: vmDir,
		PackageID: pkg.PackageID, Provider: "guest_url_catalog",
		LogLabel:  "guest_url_catalog " + pkg.PackageID,
		Timeout:   timeout,
		OKMessage: "guest_url_catalog finished (agent task)",
		FailFallback: func(run agent.TaskRunResult) string {
			return fmt.Sprintf("guest_url_catalog exit %d", run.ExitCode)
		},
		RunOnce: func() agent.TaskRunResult {
			return client.RunGuestURLCatalogTask(agent.GuestURLCatalogTaskOptions{
				ManifestPath: guestManifest,
				StagingDir:   staging,
				Timeout:      timeout,
				OnTick:       packageProgressTicker(vmDir, pkg.PackageID),
				TickEvery:    packageTick,
			})
		},
	}, row)
}

func agentTaskSpec(install map[string]any, packageID string) (task string, payload map[string]any) {
	task = strings.TrimSpace(stringAny(install["task"]))
	if task == "" {
		task = strings.TrimSpace(stringAny(install["agent_task"]))
	}
	payload = map[string]any{}
	if p, ok := install["payload"].(map[string]any); ok {
		for k, v := range p {
			payload[k] = v
		}
	}
	if task == "" {
		recipe := strings.TrimSpace(stringAny(install["recipe"]))
		if recipe == "" {
			recipe = packageID
		}
		task = "fenpod.toolchain-install"
		payload["recipe"] = recipe
	}
	return task, payload
}

func agentTaskTimeout(install map[string]any, task string) time.Duration {
	def := 3600.0
	if task == "fenpod.toolchain-install" {
		def = 7200.0
	}
	raw := install["timeout_seconds"]
	if raw == nil {
		return time.Duration(def) * time.Second
	}
	sec := floatFromAny(raw)
	if sec < 60 {
		sec = 60
	}
	return time.Duration(sec) * time.Second
}

func agentUpgradeWaitSec(install map[string]any) int {
	raw := install["wait_timeout_seconds"]
	if raw == nil {
		raw = install["timeout_seconds"]
	}
	if raw == nil {
		return 300
	}
	sec := int(floatFromAny(raw))
	if sec < 30 {
		sec = 30
	}
	return sec
}

func floatFromAny(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return f
		}
	}
	return 0
}

func stringAny(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func runAgentTaskProvider(
	client *agent.Client, proj *project.Project, pkg catalog.ResolvedPackage, install map[string]any, row map[string]any, vmDir string,
) (map[string]any, string) {
	if !env.AgentUseTasks() {
		return failGuestScriptRow(row, "agent_task requires FENPOD_AGENT_USE_TASKS=1 (no PowerShell fallback)")
	}
	task, payload := agentTaskSpec(install, pkg.PackageID)
	if task == "fenpod.repo-sync" {
		if err := ensureWorkspaceRepoZip(proj, payload); err != nil {
			return failGuestScriptRow(row, err.Error())
		}
	}
	timeout := agentTaskTimeout(install, task)
	return runGuestPackageWithPasses(guestPackagePassOpts{
		Client: client, Project: proj, VMDir: vmDir,
		PackageID: pkg.PackageID, Provider: "agent_task",
		LogLabel:  fmt.Sprintf("agent_task %s (%s)", pkg.PackageID, task),
		Timeout:   timeout,
		OKMessage: task + " agent task",
		FailFallback: func(run agent.TaskRunResult) string {
			return fmt.Sprintf("%s exit %d", task, run.ExitCode)
		},
		RunOnce: func() agent.TaskRunResult {
			return client.RunTaskOpts(task, payload, agent.RunTaskOptions{
				Timeout: timeout, OnTick: packageProgressTicker(vmDir, pkg.PackageID), TickEvery: packageTick,
			})
		},
	}, row)
}

func guestPackageFailureMessage(run agent.TaskRunResult, fallback string) string {
	msg := strings.TrimSpace(run.Error)
	if msg == "" {
		msg = strings.TrimSpace(run.Stderr)
	}
	if msg == "" {
		return fallback
	}
	return msg
}

// sleepGuestPackageFailureRetry backs off before soft-failure retry N (1-based).
func sleepGuestPackageFailureRetry(failAttempt int) {
	base := env.GuestPackageFailureRetryBackoff()
	if base <= 0 || failAttempt < 1 {
		return
	}
	d := base * time.Duration(failAttempt)
	fmt.Fprintf(os.Stderr, "guest package failure: backing off %s before retry\n", d)
	time.Sleep(d)
}

func runAgentUpgradeProvider(
	client *agent.Client, install map[string]any, row map[string]any,
) (map[string]any, string) {
	if !env.AgentUseTasks() {
		return failGuestScriptRow(row, "agent_upgrade requires FENPOD_AGENT_USE_TASKS=1")
	}
	wait := time.Duration(agentUpgradeWaitSec(install)) * time.Second
	res := agentupgrade.Upgrade(agentupgrade.Options{
		Client: client, WaitTimeout: wait,
	})
	if !res.OK {
		msg := res.Detail
		if msg == "" {
			msg = "agent_upgrade failed"
		}
		return failGuestScriptRow(row, msg)
	}
	row["status"] = "ok"
	row["message"] = "agent_upgrade finished"
	if res.Detail != "" {
		row["message"] = res.Detail
	}
	row["host_sha256"] = res.HostSHA256
	row["guest_sha256"] = res.GuestSHA256
	return row, ""
}
