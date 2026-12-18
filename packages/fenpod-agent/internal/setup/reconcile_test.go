package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReconcileTickResetClearsMarker(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 13, 9, 6, 0, 0, time.UTC)
	boot := now.Add(-30 * time.Minute) // LastBoot before request (skewed)
	requested := time.Date(2026, 10, 13, 10, 36, 0, 0, time.UTC)
	payload, _ := json.Marshal(map[string]any{
		"completed":       false,
		"reason":          "post-setupcomplete",
		"requestedAt":     requested.Format(time.RFC3339Nano),
		"requestedTickMs": uint64(1_800_000),
	})
	if err := os.MkdirAll(filepath.Join(dir, "reboot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reboot", "pending.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	// Post-reboot tick is lower than requestedTickMs.
	cleared, err := reconcileRebootMarkerAfterBoot(dir, boot, now, 120_000, false)
	if err != nil || !cleared {
		t.Fatalf("tick reset should clear: cleared=%v err=%v", cleared, err)
	}
}

func TestReconcileFutureRequestClearsSkewedClock(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 13, 9, 6, 0, 0, time.UTC)
	boot := time.Date(2026, 10, 13, 8, 37, 0, 0, time.UTC)
	requested := time.Date(2026, 10, 13, 10, 36, 0, 0, time.UTC)
	payload, _ := json.Marshal(map[string]any{
		"completed":   false,
		"reason":      "post-setupcomplete",
		"requestedAt": requested.Format(time.RFC3339Nano),
	})
	if err := os.MkdirAll(filepath.Join(dir, "reboot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reboot", "pending.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	cleared, err := reconcileRebootMarkerAfterBoot(dir, boot, now, 0, false)
	if err != nil || !cleared {
		t.Fatalf("future request skew should clear: cleared=%v err=%v", cleared, err)
	}
}

func TestReconcileSafeSkipsPreRebootYoungVM(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 13, 10, 36, 30, 0, time.UTC)
	boot := now.Add(-25 * time.Minute)
	requested := now.Add(-30 * time.Second) // just requested; reboot not yet
	payload, _ := json.Marshal(map[string]any{
		"completed":       false,
		"reason":          "post-setupcomplete",
		"requestedAt":     requested.Format(time.RFC3339Nano),
		"requestedTickMs": uint64(1_500_000),
	})
	if err := os.MkdirAll(filepath.Join(dir, "reboot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reboot", "pending.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	// Tick still advancing (no reset); request not in the future.
	cleared, err := reconcileRebootMarkerAfterBoot(dir, boot, now, 1_530_000, false)
	if err != nil || cleared {
		t.Fatalf("safe reconcile must not clear pre-reboot: cleared=%v err=%v", cleared, err)
	}
}

func TestReconcileYoungBootSkewOnlyWhenAllowed(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 13, 10, 40, 0, 0, time.UTC)
	boot := now.Add(-10 * time.Minute)
	requested := now.Add(-5 * time.Minute)
	payload, _ := json.Marshal(map[string]any{
		"completed":   false,
		"requestedAt": requested.Format(time.RFC3339Nano),
	})
	if err := os.MkdirAll(filepath.Join(dir, "reboot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reboot", "pending.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	clearedSafe, err := reconcileRebootMarkerAfterBoot(dir, boot, now, 0, false)
	if err != nil || clearedSafe {
		t.Fatalf("safe must skip young-boot skew: cleared=%v err=%v", clearedSafe, err)
	}
	clearedAgg, err := reconcileRebootMarkerAfterBoot(dir, boot, now, 0, true)
	if err != nil || !clearedAgg {
		t.Fatalf("startup skew should clear: cleared=%v err=%v", clearedAgg, err)
	}
}
