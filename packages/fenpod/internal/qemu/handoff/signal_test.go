package handoff

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLatestGuestHandoffEventReadsJSONL(t *testing.T) {
	vmDir := t.TempDir()
	dest := GuestHandoffJSONLPath(vmDir)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"schema":1,"event":"starting","setupPhase":"specialize"}
{"schema":1,"event":"handoff-safe","setupPhase":"ready","hint":"bootstrap complete","ts":"2026-01-01T00:00:00Z"}
`
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ev := LatestGuestHandoffEvent(vmDir)
	if ev == nil {
		t.Fatal("expected event")
	}
	if ev.Event != "handoff-safe" || ev.SetupPhase != "ready" {
		t.Fatalf("%+v", ev)
	}
	if !GuestHandoffSafePushed(vmDir) {
		t.Fatal("expected handoff-safe")
	}
}

func TestLatestGuestHandoffEventSkipsStaleFile(t *testing.T) {
	vmDir := t.TempDir()
	dest := GuestHandoffJSONLPath(vmDir)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte(`{"event":"handoff-safe","setupPhase":"ready","ts":"2020-01-01T00:00:00Z"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1, 0)
	if err := os.Chtimes(dest, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "launch-spec.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	ev := LatestGuestHandoffEvent(vmDir)
	if ev != nil {
		t.Fatalf("stale file should be ignored, got %+v", ev)
	}
}

func TestLatestGuestHandoffEventIgnoresPriorBootWhenPidNewerThanLaunchSpec(t *testing.T) {
	vmDir := t.TempDir()
	dest := GuestHandoffJSONLPath(vmDir)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	// Prior boot wrote handoff-safe; launch-spec stays old across Stop+Start.
	if err := os.WriteFile(filepath.Join(vmDir, "launch-spec.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(vmDir, "launch-spec.json"), old, old); err != nil {
		t.Fatal(err)
	}
	priorTS := time.Now().Add(-90 * time.Minute).UTC().Format(time.RFC3339Nano)
	body := fmt.Sprintf(`{"event":"handoff-safe","setupPhase":"ready","ts":%q}`+"\n", priorTS)
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// Fresh QEMU pid after relaunch — session must follow pid, not create-era launch-spec.
	if err := os.WriteFile(filepath.Join(vmDir, "qemu.pid"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ev := LatestGuestHandoffEvent(vmDir)
	if ev != nil {
		t.Fatalf("prior-boot handoff-safe must be ignored after new qemu.pid, got %+v", ev)
	}
	if GuestHandoffSafePushed(vmDir) {
		t.Fatal("GuestHandoffSafePushed must be false for prior-boot signal")
	}
}

func TestLatestGuestHandoffEventSkipsMissingTSWhenSessionBound(t *testing.T) {
	vmDir := t.TempDir()
	dest := GuestHandoffJSONLPath(vmDir)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "qemu.pid"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte(`{"event":"handoff-safe","setupPhase":"ready"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ev := LatestGuestHandoffEvent(vmDir)
	if ev != nil {
		t.Fatalf("ts-less handoff-safe must be ignored when session bound, got %+v", ev)
	}
}
