package tasks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
)

// RegisterAllHandlers registers built-in task handlers on r.
func RegisterAllHandlers(r *Registry) {
	r.Register("artifact.fetch", TaskModeSync, handleArtifactFetch)
	r.Register("archive.extract", TaskModeSync, handleArchiveExtract)
	r.Register("windows.registry-set", TaskModeSync, handleRegistrySet)
	r.Register("windows.registry-import", TaskModeSync, handleRegistryImport)
	r.Register("windows.install-exe", TaskModeAsync, handleInstallExe)
	r.Register("windows.install-msi", TaskModeAsync, handleInstallMsi)
	r.Register("windows.winget-install", TaskModeAsync, handleWingetInstall)
	r.Register("fenpod.catalog-package", TaskModeAsync, handleCatalogPackage)
	r.Register("fenpod.catalog-plan", TaskModeAsync, handleCatalogPlan)
	r.Register("fenpod.guest-provision-check", TaskModeSync, handleGuestProvisionCheck)
	r.Register("fenpod.probe-plan", TaskModeSync, handleProbePlan)
	r.Register("fenpod.transfer-probe", TaskModeSync, handleTransferProbe)
	// Async: DISM optional-feature enable can take many minutes; sync POST would
	// hold the HTTP request for the whole budget (and previously hit a 90s host cap).
	r.Register("fenpod.optional-features-apply", TaskModeAsync, handleOptionalFeaturesApply)
	r.Register("fenpod.enable-rdp", TaskModeSync, handleEnableRDP)
	r.Register("fenpod.install-virtio-drivers", TaskModeSync, handleInstallVirtioDrivers)
	r.Register("windows.service-list", TaskModeSync, handleServiceList)
	r.Register("windows.service-status", TaskModeSync, handleServiceStatus)
	r.Register("windows.service-start", TaskModeSync, handleServiceStart)
	r.Register("windows.service-start-batch", TaskModeSync, handleServiceStartBatch)
	r.Register("windows.service-stop", TaskModeSync, handleServiceStop)
	r.Register("windows.service-fleet-recovery", TaskModeSync, handleServiceFleetRecovery)
	r.Register("fenpod.guest-url-catalog", TaskModeAsync, handleGuestURLCatalog)
	r.Register("fenpod.software-inventory", TaskModeSync, handleSoftwareInventory)
	r.Register("windows.service-uninstall", TaskModeAsync, handleServiceUninstall)
	r.Register("windows.service-install", TaskModeAsync, handleServiceInstall)
	r.Register("fenpod.guest-script", TaskModeAsync, handleGuestScript)
	r.Register("fenpod.agent-upgrade", TaskModeSync, handleAgentUpgrade)
	r.Register("fenpod.toolchain-install", TaskModeAsync, handleToolchainInstall)
	r.Register("fenpod.repo-sync", TaskModeAsync, handleRepoSync)
	r.Register("windows.update-policy", TaskModeSync, handleUpdatePolicy)
	r.Register("fenpod.guest-boot-diag", TaskModeSync, handleGuestBootDiag)
	r.Register("dotnet.publish", TaskModeAsync, handleDotnetPublish)
	r.Register("windows.iis-site", TaskModeAsync, handleIISSite)
}

type artifactFetchPayload struct {
	URL      string `json:"url"`
	DestPath string `json:"dest_path"`
	BaseURL  string `json:"base_url,omitempty"`
}

func handleArtifactFetch(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req artifactFetchPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return SyncFail(400, "url required"), nil
	}
	if !strings.HasPrefix(strings.ToLower(url), "http") {
		base := strings.TrimSpace(req.BaseURL)
		if base == "" {
			base = ctx.ArtifactHTTPBase
		}
		url = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(url, "/")
	}
	dest := req.DestPath
	if dest == "" {
		dest = filepath.Join("artifacts", filepath.Base(url))
	}
	base := strings.TrimSpace(req.BaseURL)
	if base == "" {
		base = ctx.ArtifactHTTPBase
	}
	if err := httputil.ValidateFetchURL(url, base); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	dest, err := resolveTaskPath(ctx, dest)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return SyncFail(500, err.Error()), nil
	}
	if err := httputil.DownloadToFile(ctx.Ctx, url, dest); err != nil {
		return SyncFail(500, err.Error()), nil
	}
	return SyncOK(map[string]string{"path": dest}), nil
}

type archiveExtractPayload struct {
	ArchivePath string `json:"archive_path"`
	DestDir     string `json:"dest_dir"`
}

func handleArchiveExtract(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req archiveExtractPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if req.ArchivePath == "" || req.DestDir == "" {
		return SyncFail(400, "archive_path and dest_dir required"), nil
	}
	archivePath, err := resolveTaskPath(ctx, req.ArchivePath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	destDir, err := resolveTaskPath(ctx, req.DestDir)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return SyncFail(500, err.Error()), nil
	}
	ext := strings.ToLower(filepath.Ext(archivePath))
	switch ext {
	case ".zip":
		if err := fsutil.ExtractZip(archivePath, destDir); err != nil {
			return SyncFail(500, err.Error()), nil
		}
	default:
		return SyncFail(400, "unsupported archive type: "+ext), nil
	}
	return SyncOK(map[string]string{"dest_dir": destDir}), nil
}

type installExePayload struct {
	ExePath    string   `json:"exe_path"`
	SilentArgs []string `json:"silent_args,omitempty"`
	LogPath    string   `json:"log_path,omitempty"`
}

func handleInstallExe(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req installExePayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	resolvedPath, err := resolveTaskPath(ctx, req.ExePath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	resolvedLog := req.LogPath
	if strings.TrimSpace(resolvedLog) != "" {
		resolvedLog, err = resolveTaskPath(ctx, req.LogPath)
		if err != nil {
			return SyncFail(400, err.Error()), nil
		}
	}
	result, err := catalogRunExe(ctx, resolvedPath, req.SilentArgs, resolvedLog)
	if err != nil {
		return SyncFail(result.ExitCode, err.Error()), nil
	}
	return SyncOK(result), nil
}

type installMsiPayload struct {
	MsiPath    string   `json:"msi_path"`
	SilentArgs []string `json:"silent_args,omitempty"`
	LogPath    string   `json:"log_path,omitempty"`
}

func handleInstallMsi(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req installMsiPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	resolvedPath, err := resolveTaskPath(ctx, req.MsiPath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	resolvedLog := req.LogPath
	if strings.TrimSpace(resolvedLog) != "" {
		resolvedLog, err = resolveTaskPath(ctx, req.LogPath)
		if err != nil {
			return SyncFail(400, err.Error()), nil
		}
	}
	result, err := catalogRunMsi(ctx, resolvedPath, req.SilentArgs, resolvedLog)
	if err != nil {
		return SyncFail(result.ExitCode, err.Error()), nil
	}
	return SyncOK(result), nil
}
