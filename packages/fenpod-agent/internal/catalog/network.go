package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"
)

// wingetNetworkExits are the winget exit codes of a lost or missing connection.
// The two winget codes can have other causes, so the connection is checked too.
var wingetNetworkExits = map[uint32]bool{
	0x8A15004B: true, // none of the package sources could be opened
	0x8A150008: true, // the installer download failed
	0x80072EE2: true, // timed out
	0x80072EE7: true, // server name not resolved
	0x80072EFD: true, // could not connect
	0x80072EFE: true, // connection aborted
	0x80072EFF: true, // connection reset
}

// IsWingetNetworkExit reports winget exit codes that point to the connection.
func IsWingetNetworkExit(code int) bool { return wingetNetworkExits[uint32(code)] }

// networkError marks a step that failed because of the connection.
type networkError struct{ msg string }

func (e *networkError) Error() string { return e.msg }

func wingetNetworkError(code int, pkg string) error {
	return &networkError{fmt.Sprintf("winget exit %d for %s: Windows %s (0x%x); check the internet connection",
		code, pkg, corecatalog.NetworkFailureText, uint32(code))}
}

const (
	networkPoll     = 10 * time.Second
	networkMaxWaits = 5
)

// Replaced by tests.
var (
	internetReachable = probeInternet
	networkSleep      = sleepContext
)

// probeInternet reports whether one of the servers winget needs answers at all.
func probeInternet(ctx context.Context) bool {
	client := &http.Client{Timeout: 8 * time.Second}
	for _, url := range []string{"https://cdn.winget.microsoft.com/", "http://www.msftconnecttest.com/connecttest.txt"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
		if err != nil {
			continue
		}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			return true
		}
	}
	return false
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// RunProviderStepWithNetworkRetry runs a step and, when it failed because of the
// connection, waits for the internet to come back and runs it again. Each run gets
// the step's whole time limit; the waiting is limited per plan. Any other failure
// is returned at once.
func RunProviderStepWithNetworkRetry(ctx context.Context, step Step, pctx ProviderContext) (StepResult, error) {
	return retryOnNetworkFailure(ctx, step.PackageID, pctx, func() (StepResult, error) {
		return RunProviderStep(ctx, step, pctx)
	})
}

func retryOnNetworkFailure(ctx context.Context, pkgID string, pctx ProviderContext, run func() (StepResult, error)) (StepResult, error) {
	state := pctx.State
	if state == nil {
		state = &RunState{}
	}
	note := func(msg string) {
		if logPath, err := resolveProviderLog(pctx); err == nil && logPath != "" {
			_ = AppendInstallLog(logPath, msg)
		}
		if pctx.OnProgress != nil {
			pctx.OnProgress("running", msg)
		}
	}
	retriedOnline := false
	for waits := 0; ; {
		result, err := run()
		var netErr *networkError
		if err == nil || !errors.As(err, &netErr) || ctx.Err() != nil {
			return result, err
		}
		if internetReachable(ctx) {
			// Back already, or not the connection after all: one more try tells.
			if retriedOnline {
				return result, err
			}
			retriedOnline = true
			note(pkgID + ": the download servers answer again - trying once more")
			continue
		}
		if waits >= networkMaxWaits {
			return result, err
		}
		waits++
		note("no internet connection - waiting for it to come back before installing " + pkgID)
		if !waitForInternet(ctx, state) {
			return result, fmt.Errorf("%w (waited %s in total for it to come back)", err, state.networkWaited.Round(time.Second))
		}
		note("internet connection is back - installing " + pkgID + " again")
	}
}

// waitForInternet polls until the internet answers, the plan's waiting time is used
// up or ctx ends.
func waitForInternet(ctx context.Context, state *RunState) bool {
	for state.networkWaited < corecatalog.NetworkWaitSec*time.Second {
		started := time.Now()
		if err := networkSleep(ctx, networkPoll); err != nil {
			return false
		}
		online := internetReachable(ctx)
		// Count the check too: without a connection it can take longer than the sleep.
		state.networkWaited += max(time.Since(started), networkPoll)
		if online {
			return true
		}
	}
	return false
}
