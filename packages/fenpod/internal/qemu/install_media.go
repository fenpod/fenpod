package qemu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

const (
	installDriveID  = "install"
	installDeviceID = "fenpod-install-cd"
	ejectMarkerName = ".fenpod-install-media-ejected"
)

// InstallMediaEjectedMarkerPath is written after a successful soft eject / disk-only handoff.
func InstallMediaEjectedMarkerPath(vmDir string) string {
	return filepath.Join(vmDir, ejectMarkerName)
}

// InstallMediaEjected reports whether install USB/ISO was already removed from the running VM.
func InstallMediaEjected(vmDir string) bool {
	st, err := os.Stat(InstallMediaEjectedMarkerPath(vmDir))
	return err == nil && !st.IsDir()
}

// EjectInstallMedia removes the install USB CD via QMP so UEFI cannot re-enter setup
// ("Start boot option" / Automatic Repair loops). Safe once Windows is on disk.
func EjectInstallMedia(vmDir, reason string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	// Specialize may re-attach non-bootable USB while the eject marker remains.
	// If the device is back, clear the stale marker and eject for real.
	if InstallMediaEjected(vmDir) {
		present, probeErr := probeInstallMediaDevice(vmDir)
		if probeErr == nil && !present {
			if err := RestoreNormalRebootAction(vmDir); err != nil {
				return fmt.Errorf("install media already ejected but restore reboot action failed: %w", err)
			}
			return nil
		}
		if present {
			_ = os.Remove(InstallMediaEjectedMarkerPath(vmDir))
			WriteInstallBootLog(vmDir, "install-handoff: eject marker stale — install device present again; re-ejecting")
		}
		// probeErr (QMP down): fall through and try eject; verification below will fail closed.
	}
	ids := DiscoverInstallDriveIDs(vmDir)
	sock := CommandSocketPath(vmDir)
	mediumOK := false
	for _, driveID := range ids.DriveIDs {
		res := qmp.Execute(sock, "eject", map[string]any{"device": driveID, "force": true}, 10*time.Second)
		if res.OK {
			mediumOK = true
			break
		}
		res = qmp.Execute(sock, "eject", map[string]any{"id": driveID, "force": true}, 10*time.Second)
		if res.OK {
			mediumOK = true
			break
		}
	}
	del := qmp.Execute(sock, "device_del", map[string]any{"id": ids.DeviceID}, 10*time.Second)
	delOK := del.OK
	delNotFound := strings.Contains(strings.ToLower(del.Error), "not found")
	if !delOK && !delNotFound && !mediumOK {
		return fmt.Errorf("qmp eject install media failed: eject=%v device_del=%s", mediumOK, del.Error)
	}
	if !delOK && !delNotFound {
		return fmt.Errorf("qmp device_del %s failed after medium eject: %s", ids.DeviceID, del.Error)
	}
	// "not found" / device_del OK alone is not proof. Require a live probe that the
	// install medium is gone (QOM miss + no inserted ISO in query-block).
	present, probeErr := probeInstallMediaDevice(vmDir)
	if probeErr != nil {
		return fmt.Errorf("qmp eject install media: cannot verify device gone (%v); device_del=%s", probeErr, del.Error)
	}
	if present {
		return fmt.Errorf("qmp eject install media: device %s still present after eject/device_del", ids.DeviceID)
	}
	// Soft eject leaves the same QEMU process running; clear pause-on-reboot before
	// writing the eject marker so a restore failure cannot leave "ejected" + pause armed.
	if err := RestoreNormalRebootAction(vmDir); err != nil {
		return fmt.Errorf("install media removed but restore reboot action failed: %w", err)
	}
	body := fmt.Sprintf("reason=%s\nhandoff=qmp_eject\n", strings.TrimSpace(reason))
	if body == "reason=\nhandoff=qmp_eject\n" {
		body = "reason=unspecified\nhandoff=qmp_eject\n"
	}
	if err := os.WriteFile(InstallMediaEjectedMarkerPath(vmDir), []byte(body), 0o644); err != nil {
		return fmt.Errorf("write eject marker: %w", err)
	}
	WriteInstallBootLog(vmDir, "install-handoff: QMP eject ok ("+strings.TrimSpace(reason)+")")
	return nil
}

func probeInstallMediaDevice(vmDir string) (present bool, err error) {
	ids := DiscoverInstallDriveIDs(vmDir)
	res := qmp.Execute(CommandSocketPath(vmDir), "qom-get", map[string]any{
		"path": ids.QOMPath, "property": "bootindex",
	}, 5*time.Second)
	if res.OK {
		return true, nil
	}
	low := strings.ToLower(res.Error)
	if strings.Contains(low, "not reachable") || strings.Contains(low, "timed out") || strings.Contains(low, "connection refused") {
		return false, fmt.Errorf("%s", res.Error)
	}
	// QOM miss on the discovered path is not enough — query-block may still show the ISO
	// under a nested qdev while we probed the wrong peripheral id.
	inserted, err := InstallMediumInserted(vmDir)
	if err != nil {
		return false, err
	}
	return inserted, nil
}

// InstallMediumInserted reports whether query-block still shows the install ISO.
// Fail closed when query-block is unreachable (callers must not write handoff markers).
func InstallMediumInserted(vmDir string) (bool, error) {
	res := qmp.Execute(CommandSocketPath(vmDir), "query-block", nil, 5*time.Second)
	if !res.OK {
		return false, fmt.Errorf("query-block: %s", res.Error)
	}
	list, ok := res.ReturnValue.([]any)
	if !ok {
		return false, fmt.Errorf("query-block: unexpected reply %T", res.ReturnValue)
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		device, _ := m["device"].(string)
		qdev, _ := m["qdev"].(string)
		inserted, _ := m["inserted"].(map[string]any)
		if inserted == nil {
			continue
		}
		file, _ := inserted["file"].(string)
		if device == installDriveID || strings.Contains(qdev, installDeviceID) || isInstallISOPath(file) {
			return true, nil
		}
	}
	return false, nil
}

// SecureGuestBootAfterReady ejects install media, then marks the guest installed so later
// reboots (Windows Update, catalog) boot from disk only.
func SecureGuestBootAfterReady(vmName, vmDir, reason string) error {
	if vmDir == "" && vmName != "" {
		d, err := VMDir(vmName)
		if err != nil {
			return err
		}
		vmDir = d
	}
	ejectErr := EjectInstallMedia(vmDir, reason)
	if ejectErr != nil {
		WriteInstallBootLog(vmDir, "install-handoff: eject after ready: "+ejectErr.Error())
	}
	restoreErr := RestoreNormalRebootAction(vmDir)
	// Live verify before guest-installed.marker — markers alone are not enough.
	if verifyErr := AssertInstallMediaNotBootable(vmDir); verifyErr != nil {
		err := ejectErr
		if err == nil {
			err = verifyErr
		}
		if restoreErr != nil {
			return fmt.Errorf("secure guest boot: %v; restore reboot action: %w", err, restoreErr)
		}
		return fmt.Errorf("secure guest boot: install media may still be bootable: %w", err)
	}
	if restoreErr != nil {
		return fmt.Errorf("secure guest boot: media non-bootable but restore reboot action failed: %w", restoreErr)
	}
	if vmName != "" {
		if _, err := MarkGuestInstalled(vmName); err != nil {
			return err
		}
	}
	return MarkInstallBootHandedOff(vmDir, reason)
}
