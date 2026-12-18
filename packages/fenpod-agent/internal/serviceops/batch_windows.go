//go:build windows

package serviceops

import (
	"context"
	"errors"
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

func reportProgress(on ProgressFn, status, message string) {
	if on == nil {
		return
	}
	on(status, message)
}

// RunBatchStartPass starts each service (with immediate retry) and optionally schedules one fleet reboot.
func RunBatchStartPass(ctx context.Context, opts BatchStartOptions) (BatchStartOutcome, int, error) {
	names := dedupeServiceNames(opts.Names)
	out := BatchStartOutcome{
		Pass:  opts.Pass,
		Total: len(names),
	}
	if len(names) == 0 {
		return out, 1, fmt.Errorf("at least one service name required")
	}
	if out.Pass <= 0 {
		out.Pass = 1
	}

	reportProgress(opts.OnProgress, "running", fmt.Sprintf("service batch pass %d: starting %d service(s)", out.Pass, len(names)))

	for i, name := range names {
		select {
		case <-ctx.Done():
			return out, 1, ctx.Err()
		default:
		}

		idx := i + 1
		reportProgress(opts.OnProgress, "running", fmt.Sprintf("[%d/%d] starting service %s", idx, len(names), name))

		resilientOpts := ResilientStartOptions{
			Name:           name,
			RetryDelayMs:   opts.RetryDelayMs,
			WaitRunningSec: opts.WaitRunningSec,
			OnProgress: func(status, message string) {
				reportProgress(opts.OnProgress, status, fmt.Sprintf("[%d/%d] %s: %s", idx, len(names), name, message))
			},
		}
		item, exitCode, err := StartResilient(ctx, resilientOpts)
		row := ServiceStartResult{
			Name:       name,
			OK:         item.OK,
			Attempts:   item.Attempts,
			NeedReboot: item.NeedReboot,
			State:      item.State,
			Detail:     item.Detail,
		}
		out.Results = append(out.Results, row)
		if item.OK && err == nil && exitCode == catalog.ExitSuccess {
			out.Succeeded = append(out.Succeeded, name)
			reportProgress(opts.OnProgress, "ok", fmt.Sprintf("[%d/%d] service %s running (%s)", idx, len(names), name, item.State))
			continue
		}
		out.Failed = append(out.Failed, name)
		msg := item.Detail
		if err != nil && msg == "" {
			msg = err.Error()
		}
		reportProgress(opts.OnProgress, "error", fmt.Sprintf("[%d/%d] service %s failed: %s", idx, len(names), name, msg))
	}

	if len(out.Failed) == 0 {
		out.OK = true
		if err := ClearFleetRecoveryMarker(opts.FleetMarkerPath); err != nil {
			return out, 1, fmt.Errorf("clear fleet recovery marker: %w", err)
		}
		reportProgress(opts.OnProgress, "ok", fmt.Sprintf("service batch pass %d complete: %d/%d running", out.Pass, len(out.Succeeded), len(names)))
		return out, catalog.ExitSuccess, nil
	}

	detail := fmt.Sprintf("%d/%d service(s) failed after pass %d", len(out.Failed), len(names), out.Pass)
	out.Detail = detail
	reportProgress(opts.OnProgress, "error", detail)

	if !opts.ScheduleRebootOnFailure {
		return out, 1, errors.New(detail)
	}

	fleetOutcome, exitCode, err := ScheduleFleetRecoveryReboot(ctx, FleetRecoveryOptions{
		MarkerPath:     opts.FleetMarkerPath,
		RebootDelaySec: opts.RebootDelaySec,
		OnProgress:     opts.OnProgress,
	})
	out.RebootScheduled = fleetOutcome.Scheduled
	out.RebootExhausted = fleetOutcome.RebootExhausted
	if fleetOutcome.Detail != "" {
		out.Detail = fleetOutcome.Detail
	}
	if err != nil && exitCode != catalog.CatalogRebootExit {
		return out, exitCode, err
	}
	if exitCode == catalog.CatalogRebootExit {
		return out, catalog.CatalogRebootExit, nil
	}
	return out, 1, errors.New(detail)
}
