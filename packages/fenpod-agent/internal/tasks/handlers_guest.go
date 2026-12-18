package tasks

import (
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

type guestURLCatalogPayload struct {
	ManifestPath string              `json:"manifest_path"`
	StagingDir   string              `json:"staging_dir,omitempty"`
	LogPath      string              `json:"log_path,omitempty"`
	Progress     catalog.ProgressEnv `json:"progress,omitempty"`
}

func handleGuestURLCatalog(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req guestURLCatalogPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	result, err := runGuestURLCatalog(ctx, req)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}

func handleGuestProvisionCheck(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	result, err := runGuestProvisionCheck()
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	if !result.OK {
		return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(result)}, nil
	}
	return SyncOK(result), nil
}

type enableRdpPayload struct {
	LogPath string `json:"log_path,omitempty"`
}

func handleEnableRDP(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req enableRdpPayload
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	if err := runEnableRDP(req.LogPath); err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(map[string]bool{"ok": true}), nil
}

type virtioDriversPayload struct {
	DriverPath string `json:"driver_path,omitempty"`
}

func handleInstallVirtioDrivers(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req virtioDriversPayload
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	result, err := runInstallVirtioDrivers(req.DriverPath)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}
