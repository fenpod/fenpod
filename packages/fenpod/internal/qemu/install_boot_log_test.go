package qemu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInstallBootLogRoundTripAndDeferSync(t *testing.T) {
	dir := t.TempDir()
	WriteInstallBootLog(dir, "qemu-launch: qemu-system-aarch64")
	WriteInstallBootLog(dir, "install-handoff: deferring install handoff (early reboot)")
	tail := ReadInstallBootLogTail(dir, 1)
	if len(tail) != 1 || !strings.Contains(tail[0], "deferring install handoff") {
		t.Fatalf("%v", tail)
	}
	if !WarmRebootDeferred(dir) {
		t.Fatal("defer line must promote the warm-reboot marker")
	}
	if _, err := os.Stat(WarmRebootDeferMarkerPath(dir)); err != nil {
		t.Fatal(err)
	}
}

func TestPeakDiskAndDeferAge(t *testing.T) {
	dir := t.TempDir()
	MarkWarmRebootDeferred(dir, 12<<30)
	if got := ReadPeakDiskAtDefer(dir); got != 12<<30 {
		t.Fatalf("peak=%d", got)
	}
	age, ok := WarmRebootDeferAge(dir, time.Now().Add(time.Minute))
	if !ok || age < time.Minute {
		t.Fatalf("age=%s ok=%v", age, ok)
	}
}

func TestHandoffLockExclusive(t *testing.T) {
	dir := t.TempDir()
	if !tryAcquireHandoffLock(dir) {
		t.Fatal("first lock")
	}
	if tryAcquireHandoffLock(dir) {
		t.Fatal("second lock must fail")
	}
	releaseHandoffLock(dir)
	if !tryAcquireHandoffLock(dir) {
		t.Fatal("after release")
	}
	if _, err := os.Stat(filepath.Join(dir, handoffLockName)); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffLockReclaimsDeadPID(t *testing.T) {
	dir := t.TempDir()
	path := HandoffLockPath(dir)
	if err := os.WriteFile(path, []byte("99999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !tryAcquireHandoffLock(dir) {
		t.Fatal("stale dead-PID lock must be reclaimable")
	}
	releaseHandoffLock(dir)
}
