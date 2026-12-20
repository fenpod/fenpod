package catalog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"
)

// stubNetwork answers the connection checks in order; the last answer repeats.
func stubNetwork(t *testing.T, answers ...bool) (sleeps *int) {
	t.Helper()
	oldProbe, oldSleep := internetReachable, networkSleep
	t.Cleanup(func() { internetReachable, networkSleep = oldProbe, oldSleep })
	sleeps = new(int)
	internetReachable = func(context.Context) bool {
		a := answers[0]
		if len(answers) > 1 {
			answers = answers[1:]
		}
		return a
	}
	networkSleep = func(ctx context.Context, _ time.Duration) error { *sleeps++; return ctx.Err() }
	return sleeps
}

// failing returns a step that fails with errs in turn and then succeeds.
func failing(runs *int, errs ...error) func() (StepResult, error) {
	return func() (StepResult, error) {
		*runs++
		if *runs <= len(errs) {
			return StepResult{}, errs[*runs-1]
		}
		return StepResult{Status: "ok"}, nil
	}
}

var errOffline = wingetFailure(0x8A15004B, "Git.Git", errors.New("exit status"))

func TestNetworkFailureWaitsAndRunsTheStepAgain(t *testing.T) {
	sleeps := stubNetwork(t, false, false, false, true)
	var said []string
	pctx := ProviderContext{State: &RunState{}, OnProgress: func(_, m string) { said = append(said, m) }}
	runs := 0
	res, err := retryOnNetworkFailure(context.Background(), "git", pctx, failing(&runs, errOffline))
	if err != nil || res.Status != "ok" || runs != 2 || *sleeps != 3 {
		t.Fatalf("res=%+v err=%v runs=%d sleeps=%d", res, err, runs, *sleeps)
	}
	if len(said) != 2 || !strings.Contains(said[0], "waiting") || !strings.Contains(said[1], "back") {
		t.Fatalf("progress %q", said)
	}
}

func TestOtherFailuresAreNotRetried(t *testing.T) {
	sleeps := stubNetwork(t, false)
	runs := 0
	want := errors.New("winget has no package with the id Nope")
	_, err := retryOnNetworkFailure(context.Background(), "nope", ProviderContext{}, failing(&runs, want))
	if !errors.Is(err, want) || runs != 1 || *sleeps != 0 {
		t.Fatalf("err=%v runs=%d sleeps=%d", err, runs, *sleeps)
	}
}

func TestNetworkFailureWhileOnlineIsRetriedOnce(t *testing.T) {
	sleeps := stubNetwork(t, true)
	runs := 0
	_, err := retryOnNetworkFailure(context.Background(), "git", ProviderContext{}, failing(&runs, errOffline, errOffline, errOffline))
	if err == nil || runs != 2 || *sleeps != 0 {
		t.Fatalf("err=%v runs=%d sleeps=%d", err, runs, *sleeps)
	}
	// The connection works: the host must not tell the user to wait for it.
	if strings.Contains(err.Error(), corecatalog.NetworkFailureText) || !strings.Contains(err.Error(), "0x8a15004b") {
		t.Fatalf("misleading error: %v", err)
	}
	if m := progressWingetErrRe.FindStringSubmatch(err.Error()); m == nil || m[1] != "Git.Git" {
		t.Fatalf("the status page no longer recognises %q", err)
	}
}

func TestWingetFailureMarksOnlyConnectionCodes(t *testing.T) {
	cause := errors.New("exit status")
	var netErr *networkError
	if err := wingetFailure(0x8A150008, "Git.Git", cause); !errors.As(err, &netErr) {
		t.Fatalf("a failed download is not retried: %v", err)
	}
	if err := wingetFailure(1, "Git.Git", cause); errors.As(err, &netErr) || !errors.Is(err, cause) {
		t.Fatalf("another failure: %v", err)
	}
}

func TestRunPlanRetriesAfterALostConnection(t *testing.T) {
	sleeps := stubNetwork(t, false, true)
	old := runProviderStep
	t.Cleanup(func() { runProviderStep = old })
	runs := 0
	step := failing(&runs, errOffline)
	runProviderStep = func(context.Context, Step, ProviderContext) (StepResult, error) { return step() }
	dir := t.TempDir()
	plan := Plan{Version: 1, Steps: []Step{{PackageID: "git", Provider: "winget"}}}
	res, err := RunPlan(context.Background(), plan, nil, "plan.log", dir, false)
	if err != nil || res.Failures != 0 || runs != 2 || *sleeps != 1 {
		t.Fatalf("res=%+v err=%v runs=%d sleeps=%d", res, err, runs, *sleeps)
	}
	log, err := os.ReadFile(filepath.Join(dir, "plan.log"))
	if err != nil || !strings.Contains(string(log), "waiting for it to come back") {
		t.Fatalf("log %q err=%v", log, err)
	}
}

func TestNetworkWaitIsLimitedForTheWholePlan(t *testing.T) {
	sleeps := stubNetwork(t, false)
	pctx := ProviderContext{State: &RunState{}}
	runs := 0
	_, err := retryOnNetworkFailure(context.Background(), "git", pctx, failing(&runs, errOffline, errOffline))
	limit := int(corecatalog.NetworkWaitSec * time.Second / networkPoll)
	if err == nil || runs != 1 || *sleeps != limit {
		t.Fatalf("err=%v runs=%d sleeps=%d want %d", err, runs, *sleeps, limit)
	}
	if !strings.Contains(err.Error(), corecatalog.NetworkFailureText) || !strings.Contains(err.Error(), "30m0s") {
		t.Fatalf("unclear error: %v", err)
	}
	if m := progressWingetErrRe.FindStringSubmatch(err.Error()); m == nil || m[1] != "Git.Git" {
		t.Fatalf("the status page no longer recognises %q", err)
	}
	// The next package of the plan does not wait all over again.
	_, _ = retryOnNetworkFailure(context.Background(), "chrome", pctx, failing(&runs, nil, errOffline))
	if *sleeps != limit {
		t.Fatalf("waited again: %d", *sleeps)
	}
}

func TestNetworkWaitStopsWhenCancelled(t *testing.T) {
	stubNetwork(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	networkSleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	runs := 0
	if _, err := retryOnNetworkFailure(ctx, "git", ProviderContext{}, failing(&runs, errOffline)); err == nil || runs != 1 {
		t.Fatalf("err=%v runs=%d", err, runs)
	}
}

func TestIsWingetNetworkExit(t *testing.T) {
	// The exit code as a process reports it, and as a signed number.
	for _, code := range []int{2316632139, -1978335157, 0x80072EFD} {
		if !IsWingetNetworkExit(code) {
			t.Errorf("%d is a connection failure", code)
		}
	}
	for _, code := range []int{0, 1, WingetNoPackageFound, WingetPackageAlreadyInstalled} {
		if IsWingetNetworkExit(code) {
			t.Errorf("%d is not a connection failure", code)
		}
	}
}
