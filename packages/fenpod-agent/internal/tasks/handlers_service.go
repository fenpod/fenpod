package tasks

import (
	"encoding/json"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/inventory"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/serviceops"
)

type serviceNamePayload struct {
	Name string `json:"name"`
}

type serviceStartPayload struct {
	Name           string              `json:"name"`
	Resilient      bool                `json:"resilient,omitempty"`
	RetryDelayMs   int                 `json:"retry_delay_ms,omitempty"`
	WaitRunningSec int                 `json:"wait_running_sec,omitempty"`
	Progress       catalog.ProgressEnv `json:"progress,omitempty"`
}

func handleServiceList(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	services, err := platformServiceList()
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]any{"services": services}), nil
}

func handleServiceStatus(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceNamePayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	st, err := platformServiceStatus(req.Name)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(st), nil
}

func handleServiceStart(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceStartPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.Name) == "" {
		return SyncFail(400, "name required"), nil
	}
	if req.Resilient {
		rep := serviceReporter(ctx, req.Progress)
		if rep.Enabled() {
			_ = rep.Send(progress.StatusRunning, "starting service "+req.Name)
		}
		outcome, exitCode, err := serviceops.StartResilient(ctx.Ctx, serviceops.ResilientStartOptions{
			Name:           req.Name,
			RetryDelayMs:   req.RetryDelayMs,
			WaitRunningSec: req.WaitRunningSec,
			OnProgress:     serviceProgressCallback(rep),
		})
		if rep.Enabled() {
			if err == nil && outcome.OK {
				_ = rep.Send(progress.StatusOK, "service "+req.Name+" running")
			} else if err != nil {
				_ = rep.Send(progress.StatusError, err.Error())
			}
		}
		return taskResultFromOutcome(outcome, exitCode, err), nil
	}
	if err := platformServiceStart(req.Name); err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]bool{"ok": true}), nil
}

func handleServiceStop(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceNamePayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if err := platformServiceStop(req.Name); err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]bool{"ok": true}), nil
}

type softwareInventoryPayload struct {
	MaxPrograms     int   `json:"max_programs,omitempty"`
	IncludeAppx     bool  `json:"include_appx,omitempty"`
	IncludeFeatures *bool `json:"include_features,omitempty"`
	IncludeWinget   *bool `json:"include_winget,omitempty"`
	IncludeChoco    *bool `json:"include_choco,omitempty"`
}

func handleSoftwareInventory(_ *Context, payload json.RawMessage) (TaskResult, error) {
	var req softwareInventoryPayload
	if len(payload) > 0 {
		if err := decodePayload(payload, &req); err != nil {
			return SyncFail(400, err.Error()), nil
		}
	}
	opts := inventory.DefaultOptions()
	if req.MaxPrograms > 0 {
		opts.MaxPrograms = req.MaxPrograms
	}
	opts.IncludeAppx = req.IncludeAppx
	if req.IncludeFeatures != nil {
		opts.IncludeFeatures = *req.IncludeFeatures
	}
	if req.IncludeWinget != nil {
		opts.IncludeWinget = *req.IncludeWinget
	}
	if req.IncludeChoco != nil {
		opts.IncludeChoco = *req.IncludeChoco
	}
	doc, err := inventory.Collect(opts)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(doc), nil
}

type serviceInstallPayload struct {
	ExePath          string   `json:"exe_path"`
	ExeArgs          []string `json:"exe_args,omitempty"`
	WorkingDirectory string   `json:"working_directory,omitempty"`
}

func handleServiceInstall(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceInstallPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.ExePath) == "" {
		return SyncFail(400, "exe_path required"), nil
	}
	exePath, err := resolveTaskPath(ctx, req.ExePath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	args := req.ExeArgs
	if len(args) == 0 {
		args = []string{"-install"}
	}
	wd := strings.TrimSpace(req.WorkingDirectory)
	if wd != "" {
		wd, err = resolveTaskPath(ctx, wd)
		if err != nil {
			return SyncFail(400, err.Error()), nil
		}
	}
	if err := platformServiceInstall(exePath, args, wd); err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]any{"ok": true, "exe": exePath, "exe_args": args}), nil
}

type serviceUninstallPayload struct {
	ExePath          string   `json:"exe_path,omitempty"`
	Name             string   `json:"name,omitempty"`
	ExeArgs          []string `json:"exe_args,omitempty"`
	WorkingDirectory string   `json:"working_directory,omitempty"`
	RemoveScm        bool     `json:"remove_scm,omitempty"`
}

func handleServiceUninstall(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceUninstallPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	exePath := strings.TrimSpace(req.ExePath)
	name := strings.TrimSpace(req.Name)
	if exePath == "" && name == "" {
		return SyncFail(400, "exe_path and/or name required"), nil
	}
	args := req.ExeArgs
	wd := strings.TrimSpace(req.WorkingDirectory)
	if exePath != "" {
		var err error
		exePath, err = resolveTaskPath(ctx, exePath)
		if err != nil {
			return SyncFail(400, err.Error()), nil
		}
		if len(args) == 0 {
			args = []string{"-uninstall"}
		}
		if wd != "" {
			wd, err = resolveTaskPath(ctx, wd)
			if err != nil {
				return SyncFail(400, err.Error()), nil
			}
		}
		if err := platformServiceInstall(exePath, args, wd); err != nil {
			return SyncFail(1, err.Error()), nil
		}
	}
	if name != "" && (req.RemoveScm || exePath == "") {
		if err := platformServiceDelete(name); err != nil {
			return SyncFail(1, err.Error()), nil
		}
	}
	out := map[string]any{"ok": true}
	if exePath != "" {
		out["exe"] = exePath
		out["exe_args"] = args
	}
	if name != "" {
		out["name"] = name
	}
	return SyncOK(out), nil
}
