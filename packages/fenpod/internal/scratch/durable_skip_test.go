package scratch

import (
	"os"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestFilterPackagesSkipCompleted(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	t.Setenv("FENPOD_GUEST_CHECKPOINT_DISABLE", "")

	RecordDurablePackageOK(proj, "sumex-install", "guest_script")
	RecordDurablePackageOK(proj, "sumex-rest-run-services", "guest_script") // always-run; not stored
	RecordDurablePackageOK(proj, "demoapp-smoke-guest", "guest_script")     // always-run; not stored

	remaining, skipped := FilterPackagesSkipCompleted(proj, []string{
		"sumex-install",
		"sumex-rest-run-services",
		"demoapp-smoke-guest",
		"demoapp-dev-login",
		"winget-msstore-trust",
	})
	if len(skipped) != 1 || skipped[0] != "sumex-install" {
		t.Fatalf("skipped=%v", skipped)
	}
	wantRemain := map[string]bool{
		"sumex-rest-run-services": true,
		"demoapp-smoke-guest":     true,
		"demoapp-dev-login":       true,
		"winget-msstore-trust":    true,
	}
	if len(remaining) != 4 {
		t.Fatalf("remaining=%v", remaining)
	}
	for _, id := range remaining {
		if !wantRemain[id] {
			t.Fatalf("unexpected remaining %q", id)
		}
	}
}

func TestClearDurableSkipAll(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")

	RecordDurablePackageOK(proj, "sumex-install", "guest_script")
	path := DurableSkipPath(proj)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected durable skip file: %v", err)
	}
	ClearDurableSkipAll(proj)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected cleared skip file, got %v", err)
	}
	remaining, skipped := FilterPackagesSkipCompleted(proj, []string{"sumex-install"})
	if len(skipped) != 0 || len(remaining) != 1 {
		t.Fatalf("after clear remaining=%v skipped=%v", remaining, skipped)
	}
}

func TestSyncDurableGuestIdentityClearsOnGenChange(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	t.Setenv("FENPOD_GUEST_CHECKPOINT_DISABLE", "")
	ResetDurableRecordingBlock()

	RecordDurablePackageOK(proj, "demoapp-dotnet-devpack", "agent_task")
	if note := SyncDurableGuestIdentity(proj, "gen-a", ""); note == "" {
		// first bind with legacy OK rows should clear
		t.Fatalf("expected clear note for legacy unbound OK")
	}
	RecordDurablePackageOK(proj, "demoapp-dotnet-devpack", "agent_task")
	remaining, skipped := FilterPackagesSkipCompleted(proj, []string{"demoapp-dotnet-devpack"})
	if len(skipped) != 1 || len(remaining) != 0 {
		t.Fatalf("remaining=%v skipped=%v", remaining, skipped)
	}
	if note := SyncDurableGuestIdentity(proj, "gen-b", ""); note == "" {
		t.Fatal("expected clear on guestGen change")
	}
	remaining, skipped = FilterPackagesSkipCompleted(proj, []string{"demoapp-dotnet-devpack"})
	if len(skipped) != 0 || len(remaining) != 1 {
		t.Fatalf("after gen change remaining=%v skipped=%v", remaining, skipped)
	}
}

func TestSyncDurableGuestIdentityClearsOnDeployedAtChange(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	ResetDurableRecordingBlock()

	_ = SyncDurableGuestIdentity(proj, "gen-a", "2020-01-01T00:00:00Z")
	RecordDurablePackageOK(proj, "sumex-install", "guest_script")
	if note := SyncDurableGuestIdentity(proj, "gen-a", "2026-01-01T00:00:00Z"); note == "" {
		t.Fatal("expected clear on deployed_at change")
	}
	remaining, skipped := FilterPackagesSkipCompleted(proj, []string{"sumex-install"})
	if len(skipped) != 0 || len(remaining) != 1 {
		t.Fatalf("remaining=%v skipped=%v", remaining, skipped)
	}
}

func TestBlockDurableRecordingSkipsRecord(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	ResetDurableRecordingBlock()
	BlockDurableRecording("test")
	t.Cleanup(ResetDurableRecordingBlock)
	RecordDurablePackageOK(proj, "sumex-install", "guest_script")
	if _, err := os.Stat(DurableSkipPath(proj)); !os.IsNotExist(err) {
		t.Fatalf("durable should not be written while blocked: %v", err)
	}
}

func TestClearFromScratchApplyStateClearsDurableAndCheckpoint(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	t.Setenv("FENPOD_GUEST_CHECKPOINT_DISABLE", "")

	RecordDurablePackageOK(proj, "demoapp-dotnet-devpack", "agent_task")
	StartGuestApplyRun(proj, "run-old")
	if _, err := os.Stat(DurableSkipPath(proj)); err != nil {
		t.Fatalf("durable: %v", err)
	}
	if _, err := os.Stat(CheckpointPath(proj)); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	ClearFromScratchApplyState(proj)
	if _, err := os.Stat(DurableSkipPath(proj)); !os.IsNotExist(err) {
		t.Fatalf("durable should be gone: %v", err)
	}
	if _, err := os.Stat(CheckpointPath(proj)); !os.IsNotExist(err) {
		t.Fatalf("checkpoint should be gone: %v", err)
	}
	remaining, skipped := FilterPackagesSkipCompleted(proj, []string{"demoapp-dotnet-devpack"})
	if len(skipped) != 0 || len(remaining) != 1 {
		t.Fatalf("after from-scratch clear remaining=%v skipped=%v", remaining, skipped)
	}
}

func TestFilterPackageIDsForResumeKeepsSmoke(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	runID := "resume1"
	StartGuestApplyRun(proj, runID)
	RecordGuestPackageCheckpoint(proj, runID, "sumex-install", "guest_script", "ok", "")
	RecordGuestPackageCheckpoint(proj, runID, "demoapp-smoke-guest", "guest_script", "ok", "")

	remaining, skipped := FilterPackageIDsForResume(proj, []string{
		"sumex-install", "demoapp-smoke-guest", "next-pkg",
	}, true)
	if len(skipped) != 1 || skipped[0] != "sumex-install" {
		t.Fatalf("skipped=%v", skipped)
	}
	if len(remaining) != 2 {
		t.Fatalf("remaining=%v", remaining)
	}
}
