package tasks

import (
	"encoding/json"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/serviceops"
)

type serviceFleetRecoveryPayload struct {
	Action         string              `json:"action"`
	MarkerPath     string              `json:"marker_path,omitempty"`
	RebootDelaySec int                 `json:"reboot_delay_sec,omitempty"`
	Progress       catalog.ProgressEnv `json:"progress,omitempty"`
}

func handleServiceFleetRecovery(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceFleetRecoveryPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	rep := serviceReporter(ctx, req.Progress)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "schedule_reboot":
		if rep.Enabled() {
			_ = rep.Send(progress.StatusRunning, "scheduling fleet service recovery reboot")
		}
		outcome, exitCode, err := serviceops.ScheduleFleetRecoveryReboot(ctx.Ctx, serviceops.FleetRecoveryOptions{
			MarkerPath:     req.MarkerPath,
			RebootDelaySec: req.RebootDelaySec,
			OnProgress:     serviceProgressCallback(rep),
		})
		return taskResultFromOutcome(outcome, exitCode, err), nil
	case "clear_marker":
		if rep.Enabled() {
			_ = rep.Send(progress.StatusRunning, "clearing fleet service recovery marker")
		}
		if err := serviceops.ClearFleetRecoveryMarker(req.MarkerPath); err != nil {
			if rep.Enabled() {
				_ = rep.Send(progress.StatusError, err.Error())
			}
			return SyncFail(1, err.Error()), nil
		}
		if rep.Enabled() {
			_ = rep.Send(progress.StatusOK, "fleet service recovery marker cleared")
		}
		return SyncOK(map[string]bool{"ok": true}), nil
	default:
		return SyncFail(400, "action must be schedule_reboot or clear_marker"), nil
	}
}
