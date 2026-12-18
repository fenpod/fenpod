//go:build !windows

package tasks

import (
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

func handleRegistrySet(_ *Context, _ json.RawMessage) (TaskResult, error) {
	return SyncFail(1, ospolicy.ErrUnsupported.Error()), nil
}

func handleRegistryImport(_ *Context, _ json.RawMessage) (TaskResult, error) {
	return SyncFail(1, ospolicy.ErrUnsupported.Error()), nil
}

func catalogRunExe(_ *Context, _ string, _ []string, _ string) (catalog.StepResult, error) {
	return catalog.StepResult{}, ospolicy.ErrUnsupported
}

func catalogRunMsi(_ *Context, _ string, _ []string, _ string) (catalog.StepResult, error) {
	return catalog.StepResult{}, ospolicy.ErrUnsupported
}

func runGuestURLCatalog(_ *Context, _ guestURLCatalogPayload) (map[string]any, error) {
	return nil, ospolicy.ErrUnsupported
}

func runGuestProvisionCheck() (provisionCheckResult, error) {
	return provisionCheckResult{}, ospolicy.ErrUnsupported
}

func runEnableRDP(_ string) error { return ospolicy.ErrUnsupported }

func runInstallVirtioDrivers(_ string) (map[string]any, error) {
	return nil, ospolicy.ErrUnsupported
}

func platformServiceList() ([]map[string]string, error) {
	return nil, ospolicy.ErrUnsupported
}

func platformServiceStatus(_ string) (map[string]string, error) {
	return nil, ospolicy.ErrUnsupported
}

func platformServiceStart(_ string) error { return ospolicy.ErrUnsupported }

func platformServiceStop(_ string) error { return ospolicy.ErrUnsupported }

func platformRunGuestScript(_ *Context, _ string, _ []string, _ map[string]string) (int, string, string, error) {
	return 1, "", "", ospolicy.ErrUnsupported
}

func platformServiceInstall(_ string, _ []string, _ string) error {
	return ospolicy.ErrUnsupported
}

func platformServiceDelete(_ string) error { return ospolicy.ErrUnsupported }

func applyUpdatePolicy(_ string, _ int) (map[string]any, error) {
	return nil, ospolicy.ErrUnsupported
}
