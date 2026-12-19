package deployprogress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

func TestLearnedPhaseETA(t *testing.T) {
	root := t.TempDir()
	progressDir := filepath.Join(root, "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := New("run-eta", progress.OperationApplyGuest, progressDir, "")
	p.history.Add("phase:"+PhaseGuestPackages, 10*time.Minute)
	p.history.Add("phase:"+PhaseVerify, 2*time.Minute)
	p.BeginPhase(PhaseGuestPackages, "packages")
	p.mu.Lock()
	p.phaseStart = time.Now().Add(-3 * time.Minute)
	p.mu.Unlock()
	snap := p.Snapshot()
	if snap.ETASeconds < 8*60 || snap.ETASeconds > 10*60 {
		t.Fatalf("eta=%d elapsed=%d", snap.ETASeconds, snap.ElapsedSeconds)
	}
	if snap.ElapsedSeconds < 170 {
		t.Fatalf("elapsed=%d", snap.ElapsedSeconds)
	}
}

func TestFailDoesNotLearnThePhase(t *testing.T) {
	root := t.TempDir()
	progressDir := filepath.Join(root, "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := New("run-fail", progress.OperationApplyGuest, progressDir, "")
	p.BeginPhase(PhaseGuestPackages, "packages")
	p.mu.Lock()
	p.phaseStart = time.Now().Add(-10 * time.Minute)
	p.mu.Unlock()
	p.Fail("installer failed")
	saved := p.history.Steps["phase:"+PhaseGuestPackages]
	if len(saved.FailedMS) != 1 || len(saved.MS) != 0 {
		t.Fatalf("failed phase success=%d failed=%d", len(saved.MS), len(saved.FailedMS))
	}
	p.history.Add("phase:"+PhaseGuestPackages, 30*time.Minute)
	med, ok := p.history.Median("phase:" + PhaseGuestPackages)
	if !ok || med != 30*time.Minute {
		t.Fatalf("median=%s ok=%v", med, ok)
	}
}

func TestBeginPhaseKeepsClock(t *testing.T) {
	p := New("run-clock", progress.OperationApplyGuest, "", "")
	p.BeginPhase(PhaseGuestPackages, "packages")
	p.mu.Lock()
	p.phaseStart = time.Now().Add(-5 * time.Minute)
	p.taskPct = 40
	p.mu.Unlock()
	p.BeginPhase(PhaseGuestPackages, "still packages")
	snap := p.Snapshot()
	if snap.ElapsedSeconds < 290 || snap.TaskPct != 40 {
		t.Fatalf("elapsed=%d pct=%d", snap.ElapsedSeconds, snap.TaskPct)
	}
}

func TestOverallPctWeights(t *testing.T) {
	phases := FromScratchPhases()
	// Mid wait-guest (index 1, weight 25) at 40% task => 5 + 10 = 15
	got := overallPct(phases, 1, 40)
	if got != 15 {
		t.Fatalf("got %d want 15", got)
	}
	if overallPct(phases, 0, 0) != 0 {
		t.Fatal("start")
	}
	if overallPct(phases, len(phases)-1, 100) != 100 {
		t.Fatalf("end=%d", overallPct(phases, len(phases)-1, 100))
	}
}

func TestPublisherWritesProgressDir(t *testing.T) {
	dir := t.TempDir()
	p := New("run-1", progress.OperationFromScratch, dir, "")
	p.BeginPhase(PhaseWaitGuest, "waiting for agent")
	// 15m of 45m budget => ~33% task; overall = 5 (create-vm) + ~8 = ~13
	p.TickWait(15*time.Minute, 45*time.Minute, "still waiting")
	raw, err := os.ReadFile(filepath.Join(dir, "host-to-guest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var dp progress.DeployProgress
	if err := json.Unmarshal(raw, &dp); err != nil {
		t.Fatal(err)
	}
	if dp.Operation != progress.OperationFromScratch || dp.Phase != PhaseWaitGuest {
		t.Fatalf("%+v", dp)
	}
	if dp.TaskStatus != progress.TaskStatusWaiting {
		t.Fatalf("status=%s", dp.TaskStatus)
	}
	if dp.OverallPct <= 5 || dp.OverallPct >= 30 {
		t.Fatalf("overall=%d", dp.OverallPct)
	}
	if dp.TaskPct < 30 || dp.TaskPct > 40 {
		t.Fatalf("taskPct=%d", dp.TaskPct)
	}
}

func TestApplyGuestPhases(t *testing.T) {
	phases := ApplyGuestPhases()
	sum := 0
	for _, p := range phases {
		sum += p.Weight
	}
	if sum != 100 {
		t.Fatalf("sum=%d", sum)
	}
	if overallPct(phases, 0, 50) != 37 { // catalog 75 * 50% = 37
		t.Fatalf("got %d", overallPct(phases, 0, 50))
	}
}

func TestActivePublisher(t *testing.T) {
	ClearActive()
	if Active() != nil {
		t.Fatal("expected nil")
	}
	p := New("r", progress.OperationApplyGuest, t.TempDir(), "")
	SetActive(p)
	defer ClearActive()
	if Active() != p {
		t.Fatal("active mismatch")
	}
	p.BeginPhase(PhaseCatalogPlan, "plan")
	p.Complete("done")
	snap := p.Snapshot()
	if snap.OverallPct != 100 || snap.TaskStatus != progress.TaskStatusOK {
		t.Fatalf("%+v", snap)
	}
	if !snap.Succeeded() || !snap.Terminal() {
		t.Fatalf("complete must be succeeded+terminal: %+v", snap)
	}
	if snap.ETASeconds != 0 {
		t.Fatalf("complete ETA must be 0, got %d", snap.ETASeconds)
	}
}

func TestHoldKeepsProgressWhereItIs(t *testing.T) {
	p := New("run-hold", progress.OperationFromScratch, "", "")
	p.BeginPhase(PhaseCatalogPlan, "installing")
	p.SetTask("git", "git", 80, progress.TaskStatusRunning, "git")
	before := p.Snapshot()

	p.Hold("save for rebuilds", "saving the VM with its software")
	p.TickWait(30*time.Second, 30*time.Minute, "Windows is restarting")
	held := p.Snapshot()
	if held.Phase != PhaseCatalogPlan || held.OverallPct != before.OverallPct || held.TaskPct != 80 {
		t.Fatalf("a hold moved the progress: before %+v, held %+v", before, held)
	}
	if held.TaskLabel != "save for rebuilds" || held.TaskStatus != progress.TaskStatusWaiting || held.Message != "Windows is restarting" {
		t.Fatalf("held snapshot: %+v", held)
	}

	p.BeginPhase(PhaseVerify, "deploy finished")
	p.Complete("done")
	if end := p.Snapshot(); end.OverallPct != 100 || end.TaskStatus != progress.TaskStatusOK {
		t.Fatalf("end: %+v", end)
	}
}

func TestBeginPhaseNeverGoesBack(t *testing.T) {
	p := New("run-back", progress.OperationFromScratch, "", "")
	p.BeginPhase(PhaseCatalogPlan, "installing")
	p.SetTaskPct(100, "installed")
	before := p.Snapshot()

	// A restart after the software install names the earlier restart phase.
	p.BeginPhase(PhasePostSetupReboot, "restarting")
	p.TickWait(time.Minute, 30*time.Minute, "Windows is restarting")
	after := p.Snapshot()
	if after.Phase != PhaseCatalogPlan || after.PhaseIndex != before.PhaseIndex || after.OverallPct < before.OverallPct {
		t.Fatalf("progress went back: before %+v, after %+v", before, after)
	}
	if after.TaskStatus != progress.TaskStatusWaiting {
		t.Fatalf("status: %+v", after)
	}
}

func TestUnknownPhaseDoesNotResetTheTask(t *testing.T) {
	// A guest-only run has no restart phase.
	p := New("run-unknown", progress.OperationApplyGuest, "", "")
	p.BeginPhase(PhaseCatalogPlan, "installing")
	p.SetTaskPct(40, "working")
	p.BeginPhase(PhasePostSetupReboot, "restarting")
	if snap := p.Snapshot(); snap.Phase != PhaseCatalogPlan || snap.TaskPct != 40 {
		t.Fatalf("unknown phase reset the task: %+v", snap)
	}
	// The same phase named again goes on where it was.
	p.BeginPhase(PhaseCatalogPlan, "installing")
	if snap := p.Snapshot(); snap.TaskPct != 40 || snap.TaskStatus != progress.TaskStatusWaiting && snap.TaskStatus != progress.TaskStatusRunning {
		t.Fatalf("after the hold: %+v", snap)
	}
}

func TestHeldTimeIsNotTimeOfThePhase(t *testing.T) {
	p := New("run-held-time", progress.OperationApplyGuest, "", "")
	p.BeginPhase(PhaseCatalogPlan, "installing")
	p.mu.Lock()
	p.phaseStart = time.Now().Add(-2 * time.Minute)
	p.mu.Unlock()
	p.Hold("save for rebuilds", "saving")
	p.mu.Lock()
	p.heldSince = time.Now().Add(-90 * time.Second) // the hold began 90 s ago
	elapsed := p.phaseElapsedLocked()
	p.mu.Unlock()
	if elapsed < 25*time.Second || elapsed > 35*time.Second {
		t.Fatalf("phase time while held = %s, want about 30s", elapsed)
	}
	p.BeginPhase(PhaseCatalogPlan, "installing")
	p.mu.Lock()
	elapsed = p.phaseElapsedLocked()
	p.mu.Unlock()
	if elapsed < 25*time.Second || elapsed > 40*time.Second {
		t.Fatalf("phase time after the hold = %s, want about 30s", elapsed)
	}
}
