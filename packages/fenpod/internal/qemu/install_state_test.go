package qemu

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func TestMarkGuestInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "mark-me"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path, err := MarkGuestInstalled(vmName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	ok, err := GuestInstallComplete(vmName)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestGuestInstallCompleteByDiskSize(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "big-disk"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	disk := DiskPath(vmDir, vmName)
	f, err := os.Create(disk)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(handoff.EjectMinDiskBytes()); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	ok, err := GuestInstallComplete(vmName)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestWindowsOnDiskIgnoresHandoffMarkerAlone(t *testing.T) {
	dir := t.TempDir()
	MarkInstallBootHandedOff(dir, "premature")
	if WindowsOnDisk(dir, "any") {
		t.Fatal("handoff marker alone must not count as Windows on disk")
	}
	if err := os.WriteFile(GuestInstalledMarkerPath(dir), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !WindowsOnDisk(dir, "any") {
		t.Fatal("guest-installed must count as Windows on disk")
	}
}

func TestGuestInstallCompleteRejectsWinPESizedDisk(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "tiny-disk"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	disk := DiskPath(vmDir, vmName)
	f, err := os.Create(disk)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(200 << 20); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	ok, err := GuestInstallComplete(vmName)
	if err != nil || ok {
		t.Fatalf("200 MiB must still be mid-Setup: ok=%v err=%v", ok, err)
	}
}
