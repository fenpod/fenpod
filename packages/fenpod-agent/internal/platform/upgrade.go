package platform

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

// UpgradeOptions configures an in-process agent binary swap.
type UpgradeOptions struct {
	SourcePath  string
	ConfigPath  string
	ServiceName string
}

// UpgradeSpawnOptions configures a detached child that runs `upgrade`.
type UpgradeSpawnOptions struct {
	SourcePath  string
	ConfigPath  string
	ServiceName string
}

// BuildUpgradeArgv returns argv for `fenpod-agent upgrade` (testable, no OS calls).
func BuildUpgradeArgv(opts UpgradeSpawnOptions) ([]string, error) {
	source := strings.TrimSpace(opts.SourcePath)
	if source == "" {
		return nil, fmt.Errorf("source path required")
	}
	cfg := strings.TrimSpace(opts.ConfigPath)
	if cfg == "" {
		cfg = ServiceConfigPath()
	}
	name := strings.TrimSpace(opts.ServiceName)
	if name == "" {
		name = paths.DefaultServiceName
	}
	return []string{
		"upgrade",
		"--source", source,
		"--config", cfg,
		"--service-name", name,
	}, nil
}
