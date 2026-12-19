package tasks

import (
	"encoding/json"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"strings"
	"time"
)

// exitPlanAlreadyRunning is the exit code of a catalog plan refused because
// another one is running (EX_TEMPFAIL: try again later).
const exitPlanAlreadyRunning = 75

type wingetInstallPayload struct {
	PackageID  string   `json:"package_id"`
	WingetArgs []string `json:"winget_args,omitempty"`
	LogPath    string   `json:"log_path,omitempty"`
}

func handleWingetInstall(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req wingetInstallPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	install := catalog.InstallSpec{"winget_id": req.PackageID}
	if len(req.WingetArgs) > 0 {
		install["winget_args"] = req.WingetArgs
	}
	pctx, err := buildProviderContext(ctx, req.LogPath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	result, err := catalog.RunProviderStep(ctx.Ctx, catalog.Step{
		Provider: "winget",
		Install:  encodeJSONMust(install),
	}, pctx)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}

func handleCatalogPackage(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req catalog.PackageStepPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if req.Provider == "" {
		return SyncFail(400, "provider required"), nil
	}
	rep := reporterFromEnv(ctx.ProgressCfg, req.Progress)
	if rep.Enabled() {
		_ = rep.Send(progress.StatusRunning, "starting install")
	}
	install := req.Install
	if install == nil {
		install = catalog.InstallSpec{}
	}
	if strings.TrimSpace(req.ArtifactPath) != "" {
		resolvedArtifact, aerr := resolveTaskPath(ctx, req.ArtifactPath)
		if aerr != nil {
			return SyncFail(400, aerr.Error()), nil
		}
		req.ArtifactPath = resolvedArtifact
	}
	step := catalog.Step{
		PackageID:    req.PackageID,
		Provider:     req.Provider,
		Install:      encodeJSONMust(install),
		ArtifactPath: req.ArtifactPath,
	}
	pctx, err := buildProviderContext(ctx, req.LogPath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	pctx.OnProgress = func(st, msg string) {
		if !rep.Enabled() {
			return
		}
		_ = rep.Send(progress.StatusFromProvider(st), msg)
	}
	result, err := catalog.RunProviderStep(ctx.Ctx, step, pctx)
	if err != nil {
		if rep.Enabled() {
			_ = rep.Send(progress.StatusError, err.Error())
		}
		return SyncFail(1, err.Error()), nil
	}
	if rep.Enabled() {
		_ = rep.Send(progress.StatusOK, "finished")
	}
	return SyncOK(result), nil
}

func handleCatalogPlan(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req catalog.PlanPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	release, attach, busy := catalogPlanGuard.begin(req.RunID, time.Now())
	if busy != "" {
		return SyncFail(exitPlanAlreadyRunning, busy), nil
	}
	if attach != nil {
		// The host re-posted its own run: follow the plan already running.
		if res, ok := attach.wait(ctx.Ctx); ok {
			return res, nil
		}
		return SyncFail(1, "stopped while waiting for the running plan of the same run"), nil
	}
	return runCatalogPlanGuarded(ctx, req, release), nil
}

// runCatalogPlanGuarded runs the plan and hands its result to the guard, so a
// re-post of the same run gets the same answer.
func runCatalogPlanGuarded(ctx *Context, req catalog.PlanPayload, release func(TaskResult)) (res TaskResult) {
	res = SyncFail(1, "catalog plan stopped unexpectedly")
	defer func() { release(res) }()
	res = runCatalogPlan(ctx, req)
	return res
}

func runCatalogPlan(ctx *Context, req catalog.PlanPayload) TaskResult {
	plannedPath := filepath.Join(paths.LegacyFenpodRoot, "catalog-plan.json")
	_ = catalog.SavePlanFile(plannedPath, req.Plan)
	rep := reporterFromPlan(ctx.ProgressCfg, req.RunID, req.ProgressDir)
	result, err := catalog.RunPlan(ctx.Ctx, req.Plan, rep, req.LogPath, ctx.Workdir, req.ContinueOnError)
	if err != nil && result.ExitCode != catalog.CatalogRebootExit {
		return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: result.ExitCode, Error: err.Error(), Data: encodeJSONMust(result)}
	}
	res := SyncOK(result)
	res.ExitCode = result.ExitCode
	if result.ExitCode == catalog.CatalogRebootExit {
		res.OK = true
	}
	return res
}
