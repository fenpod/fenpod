package qemu

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

func GuestInstalledMarkerPath(vmDir string) string {
	return filepath.Join(vmDir, "guest-installed.marker")
}

// MarkGuestInstalled writes guest-installed.marker so boot skips install ISO.
func MarkGuestInstalled(vmName string) (string, error) {
	vmDir, err := VMDir(vmName)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return "", err
	}
	path := GuestInstalledMarkerPath(vmDir)
	if err := os.WriteFile(path, []byte("1\n"), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// GuestInstallComplete is true when the host has marked the guest installed, install
// media was handed off, or the qcow2 has grown past FENPOD_QEMU_INSTALL_EJECT_GIB
// (default 4 GiB). A 100 MiB disk is still mid-Setup and must not count as complete.
func GuestInstallComplete(vmName string) (bool, error) {
	vmDir, err := VMDir(vmName)
	if err != nil {
		return false, err
	}
	if WindowsOnDisk(vmDir, vmName) {
		return true, nil
	}
	// Handoff/eject alone is enough for apply gates, but not for UEFI "Windows on disk".
	return InstallBootHandedOff(vmDir), nil
}

// WindowsOnDisk reports that specialize-or-later Windows is on the virtual disk.
// Handoff/eject markers alone do NOT count — a premature marker would steer UEFI stall
// recovery into disk-only relaunch instead of reinstalling with bootable media.
func WindowsOnDisk(vmDir, vmName string) bool {
	if st, err := os.Stat(GuestInstalledMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return true
	}
	if vmName == "" {
		return false
	}
	return DiskAllocatedBytes(DiskPath(vmDir, vmName)) >= handoff.EjectMinDiskBytes()
}

func RequireGuestInstallComplete(vmName string) error {
	ok, err := GuestInstallComplete(vmName)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf(
			"VM %q does not look install-complete (no guest-installed.marker / handoff and disk < %s) — run mark-install-complete or finish Windows setup",
			vmName, handoff.FmtDiskBytes(handoff.EjectMinDiskBytes()),
		)
	}
	return nil
}
