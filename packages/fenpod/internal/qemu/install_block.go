package qemu

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// InstallDriveIDs are QMP names for the install medium (block frontend + USB/SCSI device).
type InstallDriveIDs struct {
	DriveIDs []string // for eject (device=/id=)
	DeviceID string   // for device_del / qom-set bootindex
	QOMPath  string   // /machine/peripheral/<id>
}

// DiscoverInstallDriveIDs finds the install CD via query-block (all QEMU profiles).
// Falls back to the well-known fenpod ids when QMP is unreachable.
func DiscoverInstallDriveIDs(vmDir string) InstallDriveIDs {
	fallback := InstallDriveIDs{
		DriveIDs: []string{installDriveID, "cdrom0"},
		DeviceID: installDeviceID,
		QOMPath:  "/machine/peripheral/" + installDeviceID,
	}
	res := qmp.Execute(CommandSocketPath(vmDir), "query-block", nil, 5*time.Second)
	if !res.OK {
		return fallback
	}
	list, ok := res.ReturnValue.([]any)
	if !ok {
		return fallback
	}
	out := InstallDriveIDs{DeviceID: installDeviceID, QOMPath: fallback.QOMPath}
	seen := map[string]bool{}
	addDrive := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out.DriveIDs = append(out.DriveIDs, id)
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		device, _ := m["device"].(string)
		qdev, _ := m["qdev"].(string)
		inserted, _ := m["inserted"].(map[string]any)
		file, _ := inserted["file"].(string)
		isInstall := device == installDriveID ||
			strings.Contains(qdev, installDeviceID) ||
			isInstallISOPath(file)
		if !isInstall {
			continue
		}
		addDrive(device)
		if id := peripheralIDFromQDev(qdev); id != "" {
			out.DeviceID = id
			out.QOMPath = "/machine/peripheral/" + id
		}
	}
	if len(out.DriveIDs) == 0 {
		return fallback
	}
	return out
}

// peripheralIDFromQDev extracts the QOM peripheral id from a query-block qdev path.
// USB storage often reports nested paths like:
//
//	/machine/peripheral/fenpod-install-cd/fenpod-install-cd.0/legacy[0]
//
// The device_del / bootindex target is the first segment after /machine/peripheral/.
func peripheralIDFromQDev(qdev string) string {
	qdev = strings.TrimSpace(qdev)
	if qdev == "" {
		return ""
	}
	const prefix = "/machine/peripheral/"
	if strings.HasPrefix(qdev, prefix) {
		rest := qdev[len(prefix):]
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			rest = rest[:i]
		}
		return strings.TrimSpace(rest)
	}
	if strings.Contains(qdev, "/") {
		return ""
	}
	return qdev
}

func isInstallISOPath(file string) bool {
	base := strings.ToLower(filepath.Base(file))
	if !strings.HasSuffix(base, ".iso") {
		return false
	}
	return strings.Contains(base, "install") ||
		strings.Contains(base, "fenpod-arm") ||
		strings.Contains(base, "fenpod-x64") ||
		strings.Contains(base, "win11") ||
		strings.Contains(base, "windows")
}

// InstallMediaBootindex returns the current bootindex of the install USB/CD device.
// -1 means non-bootable; missing device returns an error.
func InstallMediaBootindex(vmDir string) (int, error) {
	ids := DiscoverInstallDriveIDs(vmDir)
	res := qmp.Execute(CommandSocketPath(vmDir), "qom-get", map[string]any{
		"path": ids.QOMPath, "property": "bootindex",
	}, 5*time.Second)
	if !res.OK {
		return 0, fmt.Errorf("qom-get bootindex %s: %s", ids.QOMPath, res.Error)
	}
	return int(anyInt64(res.ReturnValue)), nil
}

// UnbootInstallMedia sets install media bootindex to -1 and verifies the property.
// fw_cfg is rebuilt on the next system_reset (EDK2 SetBootOrderFromQemu).
func UnbootInstallMedia(vmDir string) error {
	ids := DiscoverInstallDriveIDs(vmDir)
	sock := CommandSocketPath(vmDir)
	res := qmp.Execute(sock, "qom-set", map[string]any{
		"path": ids.QOMPath, "property": "bootindex", "value": -1,
	}, 10*time.Second)
	if !res.OK {
		return fmt.Errorf("qom-set bootindex=-1: %s", res.Error)
	}
	got, err := InstallMediaBootindex(vmDir)
	if err != nil {
		return fmt.Errorf("verify bootindex after un-boot: %w", err)
	}
	if got != -1 {
		return fmt.Errorf("install media still bootable after qom-set (bootindex=%d)", got)
	}
	return nil
}
