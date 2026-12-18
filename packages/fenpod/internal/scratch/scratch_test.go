package scratch

import (
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/hardening"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestHealthGateWarnOnlyEnv(t *testing.T) {
	t.Setenv("FENPOD_APPLY_HEALTH_GATE_WARN_ONLY", "1")
	if !HealthGateWarnOnly() {
		t.Fatal("expected warn only")
	}
}

func TestRunPreApplyHealthGatePass(t *testing.T) {
	current := true
	ping := true
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(strict bool) (bool, string) { return true, "ok" },
		Snapshot: func() hardening.DeploymentSnapshot {
			return hardening.DeploymentSnapshot{
				ProvisioningISOReady:   true,
				ProvisioningISOCurrent: &current,
				GuestPingOK:            &ping,
			}
		},
	}, func(time.Duration) {}, time.Now)
	if !ok || len(errs) != 0 {
		t.Fatalf("%v %v", ok, errs)
	}
}

func TestRunPreApplyHealthGateFailClosed(t *testing.T) {
	t.Setenv("FENPOD_SETUPCOMPLETE_WAIT_SEC", "0")
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(strict bool) (bool, string) {
			return false, "SetupComplete failed"
		},
	}, func(time.Duration) {}, time.Now)
	if ok || len(errs) == 0 {
		t.Fatalf("%v %v", ok, errs)
	}
	if !strings.Contains(errs[0], "SetupComplete") {
		t.Fatalf("%v", errs)
	}
}

// A repacked install ISO embeds the provisioning payload, so no standalone
// provisioning ISO exists on the host. With SetupComplete verified in the guest the
// gate must pass: this is the state right after `project up --from-scratch`.
func TestRunPreApplyHealthGatePassesWithoutStandaloneISOWhenGuestVerified(t *testing.T) {
	ping := true
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(bool) (bool, string) { return true, "ok" },
		Snapshot: func() hardening.DeploymentSnapshot {
			return hardening.DeploymentSnapshot{ProvisioningISOReady: false, GuestPingOK: &ping}
		},
	}, func(time.Duration) {}, time.Now)
	if !ok || len(errs) != 0 {
		t.Fatalf("gate must pass when the guest is verified: ok=%v errs=%v", ok, errs)
	}
}

func TestRunPreApplyHealthGateMissingISOIsAHintWhenGuestNotVerified(t *testing.T) {
	t.Setenv("FENPOD_SETUPCOMPLETE_WAIT_SEC", "0")
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(bool) (bool, string) { return false, "SetupComplete marker missing" },
		Snapshot: func() hardening.DeploymentSnapshot {
			return hardening.DeploymentSnapshot{ProvisioningISOReady: false}
		},
	}, func(time.Duration) {}, time.Now)
	if ok || len(errs) != 2 {
		t.Fatalf("ok=%v errs=%v", ok, errs)
	}
	if !strings.Contains(errs[0], "SetupComplete marker missing") || !strings.Contains(errs[1], "build-provisioning-iso") {
		t.Fatalf("%v", errs)
	}
}

func TestRunPreApplyHealthGateGuestPingStillChecked(t *testing.T) {
	ping := false
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(bool) (bool, string) { return true, "ok" },
		Snapshot: func() hardening.DeploymentSnapshot {
			return hardening.DeploymentSnapshot{ProvisioningISOReady: false, GuestPingOK: &ping}
		},
	}, func(time.Duration) {}, time.Now)
	if ok || len(errs) != 1 || !strings.Contains(errs[0], "ping") {
		t.Fatalf("ok=%v errs=%v", ok, errs)
	}
}

func TestRunPreApplyHealthGateStaleISO(t *testing.T) {
	stale := false
	ping := true
	ok, errs := RunPreApplyHealthGate(HealthChecks{
		VerifySetupComplete: func(bool) (bool, string) { return true, "ok" },
		Snapshot: func() hardening.DeploymentSnapshot {
			return hardening.DeploymentSnapshot{
				ProvisioningISOReady:   true,
				ProvisioningISOCurrent: &stale,
				GuestPingOK:            &ping,
			}
		},
		RebuildISO: func() (bool, error) { return false, nil },
	}, func(time.Duration) {}, time.Now)
	if ok || len(errs) == 0 || !strings.Contains(errs[0], "stale") {
		t.Fatalf("%v %v", ok, errs)
	}
}

func TestResolveApplyRunIDStable(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	rid := ResolveApplyRunID(proj, false)
	TouchApplyRunPhase(proj, rid, "test", "")
	ctx := LoadRunContext(proj)
	if ctx["run_id"] != rid {
		t.Fatalf("%v", ctx)
	}
	if ResolveApplyRunID(proj, false) != rid {
		t.Fatal("expected stable run id")
	}
}

func TestGuestApplyCheckpointResumeFilter(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	runID := "abc123"
	StartGuestApplyRun(proj, runID)
	RecordGuestPackageCheckpoint(proj, runID, "pkg-a", "guest_script", "ok", "")
	remaining, skipped := FilterPackageIDsForResume(proj, []string{"pkg-a", "pkg-b"}, true)
	if len(remaining) != 1 || remaining[0] != "pkg-b" {
		t.Fatalf("%v", remaining)
	}
	if len(skipped) != 1 || skipped[0] != "pkg-a" {
		t.Fatalf("%v", skipped)
	}
}
