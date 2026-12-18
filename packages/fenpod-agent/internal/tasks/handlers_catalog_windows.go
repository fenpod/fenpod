//go:build windows

package tasks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/urlcatalog"
)

func catalogRunExe(ctx *Context, exePath string, args []string, logPath string) (catalog.StepResult, error) {
	install, err := encodeJSON(catalog.InstallSpec{"silent_args": args})
	if err != nil {
		return catalog.StepResult{}, err
	}
	step := catalog.Step{Provider: "exe", ArtifactPath: exePath, Install: install}
	pctx, err := buildProviderContext(ctx, logPath)
	if err != nil {
		return catalog.StepResult{}, err
	}
	return catalog.RunProviderStep(ctx.Ctx, step, pctx)
}

func catalogRunMsi(ctx *Context, msiPath string, args []string, logPath string) (catalog.StepResult, error) {
	install, err := encodeJSON(catalog.InstallSpec{"silent_args": args})
	if err != nil {
		return catalog.StepResult{}, err
	}
	step := catalog.Step{Provider: "msi", ArtifactPath: msiPath, Install: install}
	pctx, err := buildProviderContext(ctx, logPath)
	if err != nil {
		return catalog.StepResult{}, err
	}
	return catalog.RunProviderStep(ctx.Ctx, step, pctx)
}

func runGuestURLCatalog(ctx *Context, req guestURLCatalogPayload) (map[string]any, error) {
	type manifest struct {
		Version int `json:"version"`
		Items   []struct {
			ID         string   `json:"id"`
			URL        string   `json:"url"`
			Filename   string   `json:"filename"`
			Installer  string   `json:"installer"`
			SilentArgs []string `json:"silent_args"`
		} `json:"items"`
	}
	manifestPath, err := resolveTaskPath(ctx, req.ManifestPath)
	if err != nil {
		return nil, fmt.Errorf("manifest_path: %w", err)
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	needsPS, err := guestURLCatalogNeedsPowerShell(raw)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if needsPS {
		// Normal case: the host mirror already holds every file, so copy them natively.
		// PowerShell remains for manifests the mirror cannot fully serve (URL discovery).
		out, mirrorErr := runGuestURLCatalogFromMirror(ctx, req, raw)
		if mirrorErr == nil {
			return out, nil
		}
		if errors.Is(mirrorErr, errMirrorInstallFailed) {
			return nil, mirrorErr
		}
		out, err = runGuestURLCatalogPowerShell(ctx, req, manifestPath)
		if out != nil {
			// Say why the fast path was not taken, so a slow run is explainable.
			out["mirror_skipped"] = mirrorErr.Error()
		}
		return out, err
	}
	var doc manifest
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	staging := req.StagingDir
	if staging == "" {
		staging = paths.LegacyCatalogStaging
	}
	staging, err = resolveTaskPath(ctx, staging)
	if err != nil {
		return nil, fmt.Errorf("staging_dir: %w", err)
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, err
	}
	installed := 0
	for _, item := range doc.Items {
		if item.URL == "" {
			continue
		}
		name := item.Filename
		if name == "" {
			name = filepath.Base(item.URL)
		}
		dest := filepath.Join(staging, name)
		path, err := catalog.ResolveArtifactPath(pathScope(ctx), item.URL, item.ID, ctx.ArtifactHTTPBase)
		if err != nil {
			return nil, err
		}
		if path != dest {
			_ = os.Remove(dest)
			if err := fsutil.CopyFile(path, dest); err != nil {
				return nil, err
			}
		}
		inst := item.Installer
		if inst == "" {
			ext := strings.ToLower(filepath.Ext(dest))
			if ext == ".msi" {
				inst = "msi"
			} else {
				inst = "exe"
			}
		}
		install := catalog.InstallSpec{}
		if len(item.SilentArgs) > 0 {
			install["silent_args"] = item.SilentArgs
		}
		payload, err := encodeJSON(install)
		if err != nil {
			return nil, err
		}
		pctx, perr := buildProviderContext(ctx, req.LogPath)
		if perr != nil {
			return nil, perr
		}
		_, err = catalog.RunProviderStep(ctx.Ctx, catalog.Step{
			PackageID:    item.ID,
			Provider:     inst,
			ArtifactPath: dest,
			Install:      payload,
		}, pctx)
		if err != nil {
			return nil, fmt.Errorf("item %s: %w", item.ID, err)
		}
		installed++
	}
	return map[string]any{"installed": installed, "items": len(doc.Items)}, nil
}

func runGuestURLCatalogPowerShell(ctx *Context, req guestURLCatalogPayload, manifestPath string) (map[string]any, error) {
	scriptPath := filepath.Join(paths.GuestScriptsDir, "Install-GuestUrlCatalog.ps1")
	if _, err := os.Stat(scriptPath); err != nil {
		return nil, fmt.Errorf("Install-GuestUrlCatalog.ps1 missing at %s: %w", scriptPath, err)
	}
	argv := []string{"-ManifestPath", manifestPath}
	if strings.TrimSpace(req.StagingDir) != "" {
		staging, err := resolveTaskPath(ctx, req.StagingDir)
		if err != nil {
			return nil, fmt.Errorf("staging_dir: %w", err)
		}
		argv = append(argv, "-StagingDir", staging)
	}
	if req.Progress.RunID != "" {
		argv = append(argv, "-RunId", req.Progress.RunID)
	}
	if req.Progress.ProgressDir != "" {
		argv = append(argv, "-ProgressDir", req.Progress.ProgressDir)
	}
	if req.Progress.Step > 0 {
		argv = append(argv, "-Step", strconv.Itoa(req.Progress.Step))
	}
	if req.Progress.Total > 0 {
		argv = append(argv, "-Total", strconv.Itoa(req.Progress.Total))
	}
	if req.Progress.PackageID != "" {
		argv = append(argv, "-PackageId", req.Progress.PackageID)
	}
	code, stdout, stderr, err := platformRunGuestScript(ctx, scriptPath, argv, nil)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(stdout)
		}
		if msg == "" {
			msg = "Install-GuestUrlCatalog.ps1 failed"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return map[string]any{"ok": true, "engine": "powershell", "stdout": stdout}, nil
}

var errMirrorInstallFailed = errors.New("url catalog install failed")

// runGuestURLCatalogFromMirror stages all items from the host mirror (sha256-verified)
// and silently installs those that are not install_only. Any error before an installer
// runs means "mirror path not usable" and the caller falls back to PowerShell.
func runGuestURLCatalogFromMirror(ctx *Context, req guestURLCatalogPayload, manifest []byte) (map[string]any, error) {
	if strings.EqualFold(os.Getenv("FENPOD_HOST_MIRROR"), "0") {
		return nil, fmt.Errorf("host mirror disabled")
	}
	items, err := urlcatalog.ParseManifest(manifest)
	if err != nil {
		return nil, err
	}
	index, err := urlcatalog.FetchMirrorIndex(ctx.Ctx, ctx.ArtifactHTTPBase)
	if err != nil {
		return nil, err
	}
	staging := req.StagingDir
	if staging == "" {
		staging = paths.LegacyCatalogStaging
	}
	if staging, err = resolveTaskPath(ctx, staging); err != nil {
		return nil, fmt.Errorf("staging_dir: %w", err)
	}
	staged, err := urlcatalog.StageFromMirror(ctx.Ctx, ctx.ArtifactHTTPBase, items, index, staging)
	if err != nil {
		return nil, err
	}
	downloaded, installed := 0, 0
	for _, st := range staged {
		if st.Status == "downloaded" {
			downloaded++
		}
		if st.Item.InstallOnly {
			continue
		}
		provider := st.Item.Installer
		if provider == "" {
			provider = "exe"
			if strings.EqualFold(filepath.Ext(st.Path), ".msi") {
				provider = "msi"
			}
		}
		install := catalog.InstallSpec{}
		if len(st.Item.SilentArgs) > 0 {
			install["silent_args"] = st.Item.SilentArgs
		}
		payload, err := encodeJSON(install)
		if err != nil {
			return nil, err
		}
		pctx, err := buildProviderContext(ctx, req.LogPath)
		if err != nil {
			return nil, err
		}
		if _, err := catalog.RunProviderStep(ctx.Ctx, catalog.Step{
			PackageID: st.Item.ID, Provider: provider, ArtifactPath: st.Path, Install: payload,
		}, pctx); err != nil {
			return nil, fmt.Errorf("%w: item %s: %v", errMirrorInstallFailed, st.Item.ID, err)
		}
		installed++
	}
	return map[string]any{
		"ok": true, "engine": "agent-mirror", "items": len(staged),
		"downloaded": downloaded, "installed": installed,
	}, nil
}
