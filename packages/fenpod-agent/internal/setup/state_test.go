package setup_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func TestInspectReadyWhenMarkersPresent(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready.json")
	if err := os.WriteFile(ready, []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete start\nfenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := setup.Inspect(setup.Options{Workdir: dir, Profile: "setup"})
	if st.ReadyJSONPresent != true {
		t.Fatalf("expected ready.json present")
	}
	if st.SetupPhase != setup.PhaseBootstrap {
		t.Fatalf("phase=%q want bootstrap without setupcomplete log path", st.SetupPhase)
	}
}

func TestInspectRebootPending(t *testing.T) {
	dir := t.TempDir()
	rebootDir := filepath.Join(dir, "reboot")
	if err := os.MkdirAll(rebootDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rebootDir, "pending.json"), []byte(`{"completed":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := setup.Inspect(setup.Options{Workdir: dir})
	if !st.RebootPending || st.SetupPhase != setup.PhaseRebootPending {
		t.Fatalf("unexpected: %+v", st)
	}
}

func TestReconcileRebootMarkerAfterBoot(t *testing.T) {
	dir := t.TempDir()
	if err := setup.MarkRebootPending(dir, "post-setupcomplete", 5); err != nil {
		t.Fatal(err)
	}
	requested := time.Now().UTC().Add(-2 * time.Minute)
	boot := requested.Add(30 * time.Second)
	// Rewrite marker with known requestedAt.
	payload := []byte(`{"completed":false,"reason":"post-setupcomplete","requestedAt":"` + requested.Format(time.RFC3339Nano) + `"}`)
	if err := os.WriteFile(filepath.Join(dir, "reboot", "pending.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	cleared, err := setup.ReconcileRebootMarkerAfterBoot(dir, boot)
	if err != nil || !cleared {
		t.Fatalf("cleared=%v err=%v", cleared, err)
	}
	st := setup.Inspect(setup.Options{Workdir: dir})
	if st.RebootPending {
		t.Fatalf("still pending: %+v", st)
	}
}

func TestReconcileRebootMarkerSkipsWhenStillPreReboot(t *testing.T) {
	dir := t.TempDir()
	if err := setup.MarkRebootPending(dir, "soon", 5); err != nil {
		t.Fatal(err)
	}
	// Boot time long before request and outside young-boot skew window.
	boot := time.Now().UTC().Add(-3 * time.Hour)
	cleared, err := setup.ReconcileRebootMarkerAfterBoot(dir, boot)
	if err != nil || cleared {
		t.Fatalf("cleared=%v err=%v", cleared, err)
	}
	if !setup.Inspect(setup.Options{Workdir: dir}).RebootPending {
		t.Fatal("expected still pending before reboot")
	}
	// Ready-poll safe path must also leave it pending.
	cleared, err = setup.ReconcileRebootMarkerSafe(dir, boot)
	if err != nil || cleared {
		t.Fatalf("safe cleared=%v err=%v", cleared, err)
	}
}

func TestInspectReadyWithSetupCompleteEnv(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)
	if err := os.WriteFile(filepath.Join(work, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := setup.Inspect(setup.Options{Workdir: work, Profile: "setup"})
	if st.SetupPhase != setup.PhaseReady || !st.Ready || !st.HandoffSafe {
		t.Fatalf("unexpected: %+v", st)
	}
}

func TestInspectSetupProfileInstalling(t *testing.T) {
	dir := t.TempDir()
	st := setup.Inspect(setup.Options{Workdir: dir, Profile: "setup"})
	if st.SetupPhase != setup.PhaseInstalling {
		t.Fatalf("phase=%q", st.SetupPhase)
	}
	if st.Ready {
		t.Fatal("should not be ready during install profile")
	}
}

func TestInspectSetupCompleteFailed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "setup.log")
	body := "2026-10-11T19:36:18Z fenpod-setupcomplete start\n" +
		"2026-10-11T19:36:19Z ERR defer Windows Update: service UsoSvc: bad control\n"
	if err := os.WriteFile(logPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", logPath)
	st := setup.Inspect(setup.Options{Workdir: dir, Profile: "runtime"})
	if st.SetupPhase != setup.PhaseSetupComplete {
		t.Fatalf("phase=%q", st.SetupPhase)
	}
	if len(st.Reasons) == 0 || st.Reasons[0] != "SetupComplete failed" {
		t.Fatalf("reasons=%v", st.Reasons)
	}
	if st.Ready {
		t.Fatal("failed SetupComplete must not be ready")
	}
}

func TestInspectSetupCompleteInProgress(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "setup.log")
	if err := os.WriteFile(logPath, []byte("fenpod-setupcomplete start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", logPath)
	st := setup.Inspect(setup.Options{Workdir: dir, Profile: "setup"})
	if st.SetupPhase != setup.PhaseSetupComplete {
		t.Fatalf("phase=%q want setupcomplete", st.SetupPhase)
	}
}
func TestInspectRuntimeProfileRequiresService(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)
	st := setup.Inspect(setup.Options{Workdir: work, Profile: "runtime"})
	if st.Ready {
		t.Fatalf("runtime profile must not be ready without service: %+v", st)
	}
	if st.SetupPhase != setup.PhaseReady {
		t.Fatalf("phase=%q", st.SetupPhase)
	}
}
