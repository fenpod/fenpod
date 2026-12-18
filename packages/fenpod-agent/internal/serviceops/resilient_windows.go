//go:build windows

package serviceops

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

func serviceRunning(name string) (bool, string) {
	st, err := queryServiceState(name)
	if err != nil {
		return false, err.Error()
	}
	upper := strings.ToUpper(st)
	return strings.Contains(upper, "RUNNING"), st
}

func queryServiceState(name string) (string, error) {
	st, err := platformServiceStatus(name)
	if err != nil {
		return "", err
	}
	state := strings.TrimSpace(st["state"])
	if state == "" {
		return "", fmt.Errorf("service %q state unknown", name)
	}
	return state, nil
}

func waitServiceRunning(ctx context.Context, name string, timeoutSec int) (bool, string) {
	if timeoutSec <= 0 {
		timeoutSec = 45
	}
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false, "cancelled"
		default:
		}
		if ok, state := serviceRunning(name); ok {
			return true, state
		}
		time.Sleep(750 * time.Millisecond)
	}
	_, state := serviceRunning(name)
	return false, state
}

func tryStartOnce(name string) error {
	return platformServiceStart(name)
}

func startWithImmediateRetry(ctx context.Context, name string, retryDelayMs, waitRunningSec int, on ProgressFn) (int, string, error) {
	attempts := 0
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		select {
		case <-ctx.Done():
			return attempts, "", ctx.Err()
		default:
		}
		attempts = attempt
		if ok, state := serviceRunning(name); ok {
			return attempts, state, nil
		}
		reportProgress(on, "running", fmt.Sprintf("sc start attempt %d/2", attempt))
		if err := tryStartOnce(name); err != nil {
			lastErr = err
			reportProgress(on, "running", fmt.Sprintf("sc start attempt %d failed: %v", attempt, err))
		}
		reportProgress(on, "running", fmt.Sprintf("waiting for %s to reach RUNNING", name))
		if ok, state := waitServiceRunning(ctx, name, waitRunningSec); ok {
			return attempts, state, nil
		}
		if attempt < 2 {
			delay := retryDelayMs
			if delay <= 0 {
				delay = 2000
			}
			reportProgress(on, "running", fmt.Sprintf("retrying start in %dms", delay))
			timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return attempts, "", ctx.Err()
			case <-timer.C:
			}
		}
	}
	if lastErr != nil {
		return attempts, "", lastErr
	}
	state, _ := queryServiceState(name)
	if state == "" {
		state = "not running"
	}
	return attempts, state, fmt.Errorf("service %q not running after %d start attempt(s) (state=%s)", name, attempts, state)
}

// StartResilient tries start twice and reports need_reboot without scheduling reboot.
func StartResilient(ctx context.Context, opts ResilientStartOptions) (ResilientStartOutcome, int, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return ResilientStartOutcome{}, 1, fmt.Errorf("service name required")
	}
	waitSec := opts.WaitRunningSec
	if waitSec <= 0 {
		waitSec = 45
	}

	if ok, state := serviceRunning(name); ok {
		reportProgress(opts.OnProgress, "ok", fmt.Sprintf("service %s already running", name))
		return ResilientStartOutcome{
			OK:       true,
			Attempts: 0,
			State:    state,
			Detail:   "already running",
		}, catalog.ExitSuccess, nil
	}

	attempts, state, err := startWithImmediateRetry(ctx, name, opts.RetryDelayMs, waitSec, opts.OnProgress)
	if err == nil {
		reportProgress(opts.OnProgress, "ok", fmt.Sprintf("service %s running (%s)", name, state))
		return ResilientStartOutcome{
			OK:       true,
			Attempts: attempts,
			State:    state,
			Detail:   "running after start",
		}, catalog.ExitSuccess, nil
	}

	return ResilientStartOutcome{
		OK:         false,
		Attempts:   attempts,
		NeedReboot: true,
		State:      state,
		Detail:     err.Error() + "; fleet reboot may help after all services are started",
	}, 1, err
}
