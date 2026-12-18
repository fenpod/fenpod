package tasks

import (
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/serviceops"
)

type serviceStartBatchPayload struct {
	Names                   []string            `json:"names"`
	Pass                    int                 `json:"pass,omitempty"`
	ScheduleRebootOnFailure bool                `json:"schedule_reboot_on_failure,omitempty"`
	FleetMarkerPath         string              `json:"fleet_marker_path,omitempty"`
	RebootDelaySec          int                 `json:"reboot_delay_sec,omitempty"`
	RetryDelayMs            int                 `json:"retry_delay_ms,omitempty"`
	WaitRunningSec          int                 `json:"wait_running_sec,omitempty"`
	Progress                catalog.ProgressEnv `json:"progress,omitempty"`
}

func handleServiceStartBatch(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req serviceStartBatchPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if len(req.Names) == 0 {
		return SyncFail(400, "names required"), nil
	}
	rep := serviceReporter(ctx, req.Progress)
	if rep.Enabled() {
		_ = rep.Send(progress.StatusRunning, "starting service batch")
	}
	outcome, exitCode, err := serviceops.RunBatchStartPass(ctx.Ctx, serviceops.BatchStartOptions{
		Names:                   req.Names,
		Pass:                    req.Pass,
		ScheduleRebootOnFailure: req.ScheduleRebootOnFailure,
		FleetMarkerPath:         req.FleetMarkerPath,
		RebootDelaySec:          req.RebootDelaySec,
		RetryDelayMs:            req.RetryDelayMs,
		WaitRunningSec:          req.WaitRunningSec,
		OnProgress:              serviceProgressCallback(rep),
	})
	if rep.Enabled() {
		if err == nil && outcome.OK {
			_ = rep.Send(progress.StatusOK, outcome.Detail)
		} else if exitCode == catalog.CatalogRebootExit {
			_ = rep.Send(progress.StatusRunning, outcome.Detail)
		} else if err != nil {
			_ = rep.Send(progress.StatusError, err.Error())
		}
	}
	return taskResultFromOutcome(outcome, exitCode, err), nil
}
