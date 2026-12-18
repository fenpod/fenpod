//go:build !windows

package platform

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func InstallService(_, _, _ string) error       { return ospolicy.ErrUnsupported }
func UninstallService(_ string) error           { return ospolicy.ErrUnsupported }
func RunService(_ string, _ func() error) error { return ospolicy.ErrUnsupported }
func ServiceConfigPath() string                 { return "config.json" }
