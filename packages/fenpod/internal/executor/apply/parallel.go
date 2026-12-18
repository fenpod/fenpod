package apply

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

// Packages safe to run while Visual Studio is installing (no MSBuild / IIS / reboot).
func overlapSafeWithVisualStudio(packageID string) bool {
	return workloadhints.OverlapSafeWithVisualStudio(packageID)
}

func isVisualStudioPackage(pkg catalog.ResolvedPackage) bool {
	if workloadhints.IsVisualStudioPackage(pkg.PackageID) {
		return true
	}
	install := pkg.Install
	if install == nil {
		return false
	}
	if recipe, _ := install["recipe"].(string); strings.EqualFold(strings.TrimSpace(recipe), "visual-studio") {
		return true
	}
	if payload, ok := install["payload"].(map[string]any); ok {
		if recipe, _ := payload["recipe"].(string); strings.EqualFold(strings.TrimSpace(recipe), "visual-studio") {
			return true
		}
	}
	return false
}

// ApplyParallelWithVSEnabled controls VS-overlap concurrency (default on).
func ApplyParallelWithVSEnabled() bool {
	return env.DefaultOn("APPLY_PARALLEL_WITH_VS")
}

type packageOutcome struct {
	pkg    catalog.ResolvedPackage
	step   map[string]any
	errMsg string
}

// tryRunVisualStudioWithOverlap starts VS async, runs following overlap-safe
// packages concurrently, waits for VS, and returns next index into pkgs.
// handled=false means the caller should run pkgs[vsIndex] serially.
func tryRunVisualStudioWithOverlap(
	client *agent.Client,
	proj *project.Project,
	hr string,
	pkgs []catalog.ResolvedPackage,
	vsIndex int,
	runID, vmDir string,
) (steps []map[string]any, nextIndex int, errMsg string, handled bool) {
	_ = hr
	_ = runID
	if !ApplyParallelWithVSEnabled() || vsIndex < 0 || vsIndex >= len(pkgs) {
		return nil, vsIndex, "", false
	}
	vsPkg := pkgs[vsIndex]
	if !isVisualStudioPackage(vsPkg) || vsPkg.Provider != "agent_task" {
		return nil, vsIndex, "", false
	}
	if !env.AgentUseTasks() {
		return nil, vsIndex, "", false
	}

	install := vsPkg.Install
	if install == nil {
		install = map[string]any{}
	}
	task, payload := agentTaskSpec(install, vsPkg.PackageID)
	timeout := agentTaskTimeout(install, task)

	ids := make([]string, len(pkgs))
	for n, pkg := range pkgs {
		ids[n] = pkg.PackageID
	}
	rememberPackageWindow(vsPkg.PackageID, vsIndex, ids)
	fmt.Fprintf(os.Stderr, "guest package start provider=%s package=%s (async; overlapping safe packages)\n",
		vsPkg.Provider, vsPkg.PackageID)
	vsStarted := time.Now()
	captureApplyScreenshot(vmDir, "apply-start-"+sanitizeShotLabel(vsPkg.PackageID))

	post := client.PostTask(task, payload, 90*time.Second)
	if post.Mode != "async" || strings.TrimSpace(post.JobID) == "" {
		return nil, vsIndex, "", false
	}
	fmt.Fprintf(os.Stderr, "  VS job started jobId=%s — running overlap packages in parallel\n", post.JobID)

	var overlap []catalog.ResolvedPackage
	j := vsIndex + 1
	for j < len(pkgs) && overlapSafeWithVisualStudio(pkgs[j].PackageID) {
		overlap = append(overlap, pkgs[j])
		j++
	}

	outcomes := make([]packageOutcome, len(overlap))
	var wg sync.WaitGroup
	for i, pkg := range overlap {
		wg.Add(1)
		go func(i int, pkg catalog.ResolvedPackage) {
			defer wg.Done()
			rememberPackageWindow(pkg.PackageID, vsIndex+1+i, ids)
			fmt.Fprintf(os.Stderr, "guest package start provider=%s package=%s (overlap with VS)\n",
				pkg.Provider, pkg.PackageID)
			started := time.Now()
			captureApplyScreenshot(vmDir, "apply-start-"+sanitizeShotLabel(pkg.PackageID))
			step, msg := runOneGuestScriptPackage(client, proj, hr, pkg, runID, vmDir)
			deployprogress.NoteResult("package:"+pkg.PackageID, time.Since(started), msg == "")
			importGuestStepHistory(client)
			outcomes[i] = packageOutcome{pkg: pkg, step: step, errMsg: msg}
			if msg == "" {
				captureApplyScreenshot(vmDir, "apply-ok-"+sanitizeShotLabel(pkg.PackageID))
			} else {
				captureApplyScreenshot(vmDir, "apply-fail-"+sanitizeShotLabel(pkg.PackageID))
			}
		}(i, pkg)
	}

	vsRow := map[string]any{
		"spec": vsPkg.Spec.Raw, "package_id": vsPkg.PackageID, "provider": vsPkg.Provider,
	}
	extraFails := env.GuestPackageFailureRetries()
	jobID := post.JobID
	var vsErr string
	for failAttempt := 0; failAttempt <= extraFails; failAttempt++ {
		if failAttempt > 0 {
			fmt.Fprintf(os.Stderr, "%s: soft-failure retry %d/%d after: %s\n",
				vsPkg.PackageID, failAttempt, extraFails, truncateForLog(vsErr, 240))
			sleepGuestPackageFailureRetry(failAttempt)
			if err := drainPendingServicingReboot(client, proj, vmDir, "visual-studio soft-retry"); err != nil {
				fmt.Fprintf(os.Stderr, "WARN: servicing drain before VS retry: %v\n", err)
			}
			retry := client.PostTask(task, payload, 90*time.Second)
			if retry.Mode != "async" || strings.TrimSpace(retry.JobID) == "" {
				vsErr = "visual-studio retry could not start async job"
				break
			}
			jobID = retry.JobID
			fmt.Fprintf(os.Stderr, "  VS job retry jobId=%s\n", jobID)
		}
		job := client.WaitJobOpts(jobID, agent.WaitJobOptions{
			Timeout:   timeout,
			OnTick:    packageProgressTicker(vmDir, vsPkg.PackageID),
			TickEvery: packageTick,
		})
		exit := 1
		if job.ExitCode != nil {
			exit = *job.ExitCode
		}
		deployprogress.NoteResult("package:"+vsPkg.PackageID, time.Since(vsStarted), job.Status == "complete" && exit == 0)
		importGuestStepHistory(client)
		if job.Status == "complete" && exit == 0 {
			vsErr = ""
			vsRow["status"] = "ok"
			vsRow["message"] = task + " agent task (overlapped)"
			vsRow["returncode"] = 0
			captureApplyScreenshot(vmDir, "apply-ok-"+sanitizeShotLabel(vsPkg.PackageID))
			break
		}
		vsErr = strings.TrimSpace(job.Stderr)
		if vsErr == "" {
			vsErr = strings.TrimSpace(job.Error)
		}
		if vsErr == "" {
			vsErr = fmt.Sprintf("%s exit %d status=%s", task, exit, job.Status)
		}
		if failAttempt >= extraFails {
			vsRow["status"] = "error"
			vsRow["message"] = vsErr
			vsRow["returncode"] = exit
			captureApplyScreenshot(vmDir, "apply-fail-"+sanitizeShotLabel(vsPkg.PackageID))
		}
	}
	wg.Wait()

	steps = append(steps, vsRow)
	if vsErr != "" {
		return steps, j, vsErr, true
	}
	for _, o := range outcomes {
		steps = append(steps, o.step)
		if o.errMsg != "" {
			return steps, j, o.errMsg, true
		}
	}
	return steps, j, "", true
}
