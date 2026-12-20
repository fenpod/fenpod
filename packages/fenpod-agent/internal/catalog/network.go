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

// networkError marks a winget step that looks like it failed because of the connection.
type networkError struct {
	code int
	pkg  string
}

func (e *networkError) Error() string {
	return fmt.Sprintf("winget exit %d for %s: Windows %s (0x%x); check the internet connection",
		e.code, e.pkg, corecatalog.NetworkFailureText, uint32(e.code))
}

// onlineError is the error once the connection turned out to work. It leaves out
// NetworkFailureText, so the host does not tell the user to wait for the connection.
func (e *networkError) onlineError() error {
	return fmt.Errorf("winget exit %d for %s: the download failed twice although the internet connection works (0x%x); "+
		"the package's download link, winget's package source or a proxy may be the cause", e.code, e.pkg, uint32(e.code))
}

// wingetFailure is the error for a winget run that ended with a failure code.
func wingetFailure(code int, pkg string, err error) error {
	if IsWingetNetworkExit(code) {
		return &networkError{code: code, pkg: pkg}
	}
	return fmt.Errorf("winget exit %d for %s: %w", code, pkg, err)
}

const (
	networkPoll     = 10 * time.Second
	networkMaxWaits = 5
)

// Replaced by tests.
var (
	internetReachable = probeInternet
	networkSleep      = sleepCtx
	runProviderStep   = RunProviderStep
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

// RunProviderStepWithNetworkRetry runs a step and, when it failed because of the
// connection, waits for the internet to come back and runs it again. Each run gets
// the step's whole time limit; the waiting is limited per plan. Any other failure
// is returned at once.
func RunProviderStepWithNetworkRetry(ctx context.Context, step Step, pctx ProviderContext) (StepResult, error) {
	return retryOnNetworkFailure(ctx, step.PackageID, pctx, func() (StepResult, error) {
		return runProviderStep(ctx, step, pctx)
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
				return result, netErr.onlineError()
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
