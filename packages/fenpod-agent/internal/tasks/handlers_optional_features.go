package tasks

import (
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/probe"
)

type optionalFeaturesApplyPayload struct {
	Features         []string `json:"features"`
	StampPath        string   `json:"stamp_path,omitempty"`
	StampValue       string   `json:"stamp_value,omitempty"`
	RebootMarkerPath string   `json:"reboot_marker_path,omitempty"`
	StartServices    []string `json:"start_services,omitempty"`
	WaitModule       string   `json:"wait_powershell_module,omitempty"`
	WaitModuleSec    int      `json:"wait_module_sec,omitempty"`
	RebootDelaySec   int      `json:"reboot_delay_sec,omitempty"`
}

func handleOptionalFeaturesApply(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req optionalFeaturesApplyPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if len(req.Features) == 0 {
		return SyncFail(400, "features required"), nil
	}
	opts := probe.OptionalFeaturesOptions{
		StampPath:        req.StampPath,
		StampValue:       req.StampValue,
		RebootMarkerPath: req.RebootMarkerPath,
		StartServices:    req.StartServices,
		WaitModule:       req.WaitModule,
		WaitModuleSec:    req.WaitModuleSec,
		RebootDelaySec:   req.RebootDelaySec,
	}
	outcome, exitCode, err := probe.RunOptionalFeaturesApply(ctx.Ctx, req.Features, opts)
	if err != nil && exitCode != catalog.CatalogRebootExit {
		return SyncFail(exitCode, err.Error()), nil
	}
	res := SyncOK(outcome)
	res.ExitCode = exitCode
	if exitCode == catalog.CatalogRebootExit {
		res.OK = true
		if err != nil {
			res.Error = err.Error()
		}
	}
	return res, nil
}
