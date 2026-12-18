package catalog

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

func TestValidatePlanMissingSteps(t *testing.T) {
	err := ValidatePlan(Plan{Version: 1, Steps: nil})
	if err == nil || !strings.Contains(err.Error(), "steps") {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestRunPlanContinueOnError(t *testing.T) {
	dir := t.TempDir()
	plan := Plan{
		Version: 1,
		Steps: []Step{
			{PackageID: "bad", Provider: "not-a-real-provider"},
			{PackageID: "also-bad", Provider: "nope"},
		},
	}
	result, err := RunPlan(context.Background(), plan, nil, "plan.log", dir, true)
	if err == nil {
		t.Fatal("expected aggregate error")
	}
	if result.Failures != 2 {
		t.Fatalf("failures=%d", result.Failures)
	}
	raw, readErr := os.ReadFile(filepath.Join(dir, "plan.log"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(raw), "ERROR bad") {
		t.Fatalf("log missing failure: %s", raw)
	}
}

func TestRunPlanFailFast(t *testing.T) {
	plan := Plan{
		Version: 1,
		Steps: []Step{
			{PackageID: "bad", Provider: "unknown-provider"},
			{PackageID: "never-runs", Provider: "exe", ArtifactPath: "missing.exe"},
		},
	}
	dir := t.TempDir()
	result, err := RunPlan(context.Background(), plan, nil, "", dir, false)
	if err == nil {
		t.Fatal("expected error")
	}
	if result.StepsRun != 1 {
		t.Fatalf("stepsRun=%d want 1", result.StepsRun)
	}
}

func TestRunPlanSetsStepTotal(t *testing.T) {
	dir := t.TempDir()
	plan := Plan{
		Version: 1,
		Steps: []Step{
			{PackageID: "pkg-a", Provider: "unknown-provider"},
			{PackageID: "pkg-b", Provider: "also-unknown"},
		},
	}
	rep := progress.NewReporter(progress.Config{Workdir: dir}, map[string]string{
		"FENPOD_PROGRESS_RUN_ID": "run-step",
	})
	_, _ = RunPlan(context.Background(), plan, rep, "plan.log", dir, true)
	raw, err := os.ReadFile(filepath.Join(dir, "progress", "guest-to-host.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	sawStep := false
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var ev progress.Event
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev.Total != 2 {
			t.Fatalf("total=%d want 2 in %q", ev.Total, line)
		}
		if ev.Step >= 1 {
			sawStep = true
		}
	}
	if !sawStep {
		t.Fatalf("expected step>=1 in events:\n%s", raw)
	}
}

func TestIsRebootRequested(t *testing.T) {
	if !IsRebootRequested(3010) || !IsRebootRequested(1641) {
		t.Fatal("expected reboot codes")
	}
	if IsRebootRequested(0) {
		t.Fatal("exit 0 is not reboot")
	}
}

func TestRunStateTracksRebootFromStepResult(t *testing.T) {
	state := &RunState{}
	noteReboot(state, 3010)
	if !state.RebootRequested {
		t.Fatal("expected reboot flagged on state")
	}
	noteReboot(nil, 3010) // must not panic
}
