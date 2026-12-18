package tasks

import (
	"encoding/json"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/platform"
)

type agentUpgradePayload struct {
	SourcePath  string `json:"source_path"`
	ConfigPath  string `json:"config_path,omitempty"`
	ServiceName string `json:"service_name,omitempty"`
}

func handleAgentUpgrade(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req agentUpgradePayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.SourcePath) == "" {
		return SyncFail(400, "source_path required"), nil
	}
	sourcePath, err := resolveTaskPath(ctx, req.SourcePath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	configPath := strings.TrimSpace(req.ConfigPath)
	if configPath != "" {
		configPath, err = resolveTaskPath(ctx, configPath)
		if err != nil {
			return SyncFail(400, err.Error()), nil
		}
	} else {
		configPath = platform.ServiceConfigPath()
	}
	serviceName := strings.TrimSpace(req.ServiceName)
	if serviceName == "" {
		serviceName = paths.DefaultServiceName
	}
	if err := platform.SpawnDetachedUpgrade(platform.UpgradeSpawnOptions{
		SourcePath:  sourcePath,
		ConfigPath:  configPath,
		ServiceName: serviceName,
	}); err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]any{
		"status":      "started",
		"source_path": sourcePath,
		"service":     serviceName,
	}), nil
}
