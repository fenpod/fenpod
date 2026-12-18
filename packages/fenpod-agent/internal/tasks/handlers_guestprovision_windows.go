//go:build windows

package tasks

import (
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/guestprovision"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func runEnableRDP(logPath string) error {
	return guestprovision.EnableRDP(logPath)
}

func runInstallVirtioDrivers(driverPath string) (map[string]any, error) {
	root := driverPath
	if root == "" {
		root = paths.ProvisioningRoot
	}
	logPath := filepath.Join(root, "setupcomplete.log")
	if err := guestprovision.InstallVirtioGuest(root, logPath); err != nil {
		return map[string]any{"ok": false, "driver_path": root, "present": false}, err
	}
	return map[string]any{"ok": true, "driver_path": root, "present": true}, nil
}
