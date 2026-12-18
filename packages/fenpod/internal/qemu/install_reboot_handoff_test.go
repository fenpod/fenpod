package qemu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func TestInstallBootHandedOffIncludesGuestInstalled(t *testing.T) {
	dir := t.TempDir()
	if InstallBootHandedOff(dir) {
		t.Fatal("empty dir must not be handed off")
	}
	if err := os.WriteFile(GuestInstalledMarkerPath(dir), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !InstallBootHandedOff(dir) {
		t.Fatal("guest-installed.marker must count as handed off for ResetVM re-arm")
	}
	if InstallMediaNonBootable(dir) {
		t.Fatal("guest-installed alone must not count as media non-bootable")
	}
}

func TestInstallMediaNonBootableRequiresEjectOrHandoffMarker(t *testing.T) {
	dir := t.TempDir()
	if InstallMediaNonBootable(dir) {
		t.Fatal("empty")
	}
	MarkInstallBootHandedOff(dir, "unboot")
	if !InstallMediaNonBootable(dir) {
		t.Fatal("handoff marker must mean non-bootable")
	}
}

func TestMarkInstallBootHandedOffDoesNotFabricateEjectMarker(t *testing.T) {
	dir := t.TempDir()
	MarkInstallBootHandedOff(dir, "test")
	if InstallMediaEjected(dir) {
		t.Fatal("handoff mark must not write eject marker (would skip real eject)")
	}
	if !InstallBootHandedOff(dir) {
		t.Fatal("handoff marker must count as handed off")
	}
	MarkInstallBootHandedOff(dir, "again")
	if !InstallBootHandedOff(dir) {
		t.Fatal("second mark must keep handed off")
	}
}

func TestMarkInstallMediaGoneWritesEjectMarker(t *testing.T) {
	dir := t.TempDir()
	if err := MarkInstallMediaGone(dir, "disk-only"); err != nil {
		t.Fatal(err)
	}
	if !InstallMediaEjected(dir) || !InstallBootHandedOff(dir) {
		t.Fatal("disk-only mark must write eject + handoff markers")
	}
}

func TestConfirmDiskOnlyHandoffRefusesBootableCmdline(t *testing.T) {
	dir := t.TempDir()
	cmdline := "usb-storage,drive=install,id=fenpod-install-cd,bootindex=1\n"
	if err := os.WriteFile(filepath.Join(dir, "qemu-last-cmdline.txt"), []byte(cmdline), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ConfirmDiskOnlyHandoff(dir)
	if err == nil || !strings.Contains(err.Error(), "bootable install media") {
		t.Fatalf("err=%v", err)
	}
}

func TestAssertInstallMediaNotBootableRefusesBootableCmdlineWhenMediumMayExist(t *testing.T) {
	dir := t.TempDir()
	// No QMP — transport failure must fail closed (not marker faith).
	err := AssertInstallMediaNotBootable(dir)
	if err == nil || !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("err=%v want cannot verify without QMP", err)
	}
}

func TestCmdlineClearsInstallEjectMarkerOnlyWhenBootable(t *testing.T) {
	specialize := "usb-storage,drive=install,id=fenpod-install-cd"
	if cmdlineClearsInstallEjectMarker(specialize) {
		t.Fatal("specialize USB without bootindex must keep eject marker")
	}
	bootable := "usb-storage,drive=install,id=fenpod-install-cd,bootindex=1"
	if !cmdlineClearsInstallEjectMarker(bootable) {
		t.Fatal("bootable install media must clear eject marker")
	}
	scsi := "scsi-cd,drive=cdrom0,bus=scsi0.0,id=fenpod-install-cd,bootindex=1"
	if !cmdlineClearsInstallEjectMarker(scsi) {
		t.Fatal("bootable scsi-cd must clear eject marker")
	}
}

func TestBootableRelaunchClearsHandoffMarkers(t *testing.T) {
	dir := t.TempDir()
	if err := MarkInstallMediaGone(dir, "prior-disk-only"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(GuestInstalledMarkerPath(dir), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !InstallMediaNonBootable(dir) || !InstallBootHandedOff(dir) {
		t.Fatal("precondition")
	}
	// Mimic SpawnQEMU marker clearing for bootable install argv.
	cmdline := "usb-storage,drive=install,id=fenpod-install-cd,bootindex=1"
	if !cmdlineClearsInstallEjectMarker(cmdline) {
		t.Fatal("bootable argv must clear markers")
	}
	MarkWarmRebootDeferred(dir, 5<<30)
	jsonl := handoff.GuestHandoffJSONLPath(dir)
	if err := os.MkdirAll(filepath.Dir(jsonl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonl, []byte(`{"event":"handoff-safe","ts":"2020-01-01T00:00:00Z"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clearInstallHandoffMarkers(dir)
	if InstallMediaNonBootable(dir) {
		t.Fatal("after bootable relaunch, media must not look non-bootable")
	}
	if InstallBootHandedOff(dir) {
		t.Fatal("after bootable relaunch, guest-installed must not keep handoff true")
	}
	if WarmRebootDeferred(dir) {
		t.Fatal("after bootable relaunch, warm-defer marker must be cleared")
	}
	if _, err := os.Stat(jsonl); !os.IsNotExist(err) {
		t.Fatalf("guest handoff JSONL must be cleared on bootable relaunch, err=%v", err)
	}
}
