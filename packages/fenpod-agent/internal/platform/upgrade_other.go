//go:build !windows

package platform

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func Upgrade(_ UpgradeOptions) error {
	return ospolicy.ErrUnsupported
}

func SpawnDetachedUpgrade(_ UpgradeSpawnOptions) error {
	return ospolicy.ErrUnsupported
}

func ProgramFilesAgentPath() string {
	return ""
}
