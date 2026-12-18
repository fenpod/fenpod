package qemu

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func TestEnsureWarmRebootDeferWritesOnce(t *testing.T) {
	dir := t.TempDir()
	EnsureWarmRebootDefer(dir, 200<<20)
	if WarmRebootDeferred(dir) {
		t.Fatal("below eject min must not defer")
	}
	EnsureWarmRebootDefer(dir, 5<<30)
	if !WarmRebootDeferred(dir) {
		t.Fatal("expected defer")
	}
	first, err := os.Stat(WarmRebootDeferMarkerPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	EnsureWarmRebootDefer(dir, 6<<30)
	second, err := os.Stat(WarmRebootDeferMarkerPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !first.ModTime().Equal(second.ModTime()) {
		t.Fatal("repeat Ensure must keep original defer mtime")
	}
	if ReadPeakDiskAtDefer(dir) != 6<<30 {
		t.Fatalf("peak=%d", ReadPeakDiskAtDefer(dir))
	}
}

func TestBasicRecoverDisabled(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF_HOST_RECOVERY", "0")
	dir := t.TempDir()
	detail, err := NewInstallStallRecovery().Recover(dir, filepath.Join(dir, "missing.qcow2"), RecoverOpts{})
	if err != nil || detail != "" {
		t.Fatalf("detail=%q err=%v", detail, err)
	}
}

func TestBasicRecoverWaitsWhileGuestRunningOrBeforeForceCap(t *testing.T) {
	dir := t.TempDir()
	disk := filepath.Join(dir, "disk.qcow2")
	if err := os.WriteFile(disk, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(disk, 12<<30); err != nil {
		t.Fatal(err)
	}
	r := BasicStallRecovery{}
	// Fresh defer: below force cap, nothing happens.
	if d, err := r.Recover(dir, disk, RecoverOpts{}); err != nil || d != "" {
		t.Fatalf("fresh defer: detail=%q err=%v", d, err)
	}
	old := time.Now().Add(-time.Duration(handoff.WarmForceCapSec()+60) * time.Second)
	for _, p := range []string{WarmRebootDeferMarkerPath(dir), PeakDiskMarkerPath(dir)} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	// Reachable guest: never act.
	if d, err := r.Recover(dir, disk, RecoverOpts{GuestLikelyRunning: true}); err != nil || d != "" {
		t.Fatalf("guest running: detail=%q err=%v", d, err)
	}
}

type fakeRecovery struct{}

func (fakeRecovery) Recover(string, string, RecoverOpts) (string, error) { return "fake", nil }

func TestRegisterInstallStallRecovery(t *testing.T) {
	t.Cleanup(func() { RegisterInstallStallRecovery(nil) })
	if _, ok := NewInstallStallRecovery().(BasicStallRecovery); !ok {
		t.Fatal("default must be basic")
	}
	RegisterInstallStallRecovery(func() InstallStallRecovery { return fakeRecovery{} })
	if d, _ := NewInstallStallRecovery().Recover("", "", RecoverOpts{}); d != "fake" {
		t.Fatalf("registered strategy not used: %q", d)
	}
}
