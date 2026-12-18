//go:build windows

package catalog

import (
	"context"
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

func runProviderStepPlatform(ctx context.Context, provider string, install InstallSpec, artifactPath string, pctx ProviderContext) (StepResult, error) {
	progress := pctx.OnProgress
	if progress == nil {
		progress = func(string, string) {}
	}
	logPath, err := resolveProviderLog(pctx)
	if err != nil {
		return StepResult{}, fmt.Errorf("invalid log_path: %w", err)
	}
	log := func(msg string) { _ = AppendInstallLog(logPath, msg) }
	state := pctx.State
	scope := pctx.pathScope()

	switch provider {
	case "choco_bootstrap":
		return chocoBootstrap(ctx, install, log, progress)
	case "choco":
		return chocoInstall(ctx, install, log, progress)
	case "scoop_bootstrap":
		return scoopBootstrap(ctx, install, log, progress)
	case "scoop":
		return scoopInstall(ctx, install, log, progress)
	case "winget":
		return wingetInstall(ctx, install, log, progress, state)
	case "exe":
		if artifactPath == "" {
			return StepResult{}, errArtifactRequired("exe")
		}
		path, err := resolveArtifactLogged(scope, artifactPath, "exe", pctx.ArtifactHTTPBase, log)
		if err != nil {
			return StepResult{}, err
		}
		return exeInstall(ctx, path, stringSliceFromInstall(install, "silent_args"), log, progress, state)
	case "msi":
		if artifactPath == "" {
			return StepResult{}, errArtifactRequired("msi")
		}
		path, err := resolveArtifactLogged(scope, artifactPath, "msi", pctx.ArtifactHTTPBase, log)
		if err != nil {
			return StepResult{}, err
		}
		return msiInstall(ctx, path, stringSliceFromInstall(install, "silent_args"), log, progress, state)
	case "portable_zip":
		fallthrough
	case "zip":
		if artifactPath == "" {
			return StepResult{}, errArtifactRequired("zip")
		}
		path, err := resolveArtifactLogged(scope, artifactPath, "zip", pctx.ArtifactHTTPBase, log)
		if err != nil {
			return StepResult{}, err
		}
		glob := stringFromInstall(install, "archive_inner_glob", "*.exe")
		subdir := stringFromInstall(install, "extract_subdir", "")
		if provider == "portable_zip" {
			dest := stringFromInstall(install, "install_dir", "C:\\ProgramData\\fenpod\\apps\\portable")
			launcher := stringFromInstall(install, "launcher_glob", "")
			shim := stringFromInstall(install, "shim_name", "")
			strip := boolFromInstall(install, "strip_single_root", true)
			return portableZipInstall(ctx, path, dest, launcher, shim, strip, log, progress)
		}
		return zipInstall(ctx, path, glob, subdir, stringSliceFromInstall(install, "silent_args"), log, progress, state)
	default:
		return StepResult{}, errUnknownProvider(provider)
	}
}

func errArtifactRequired(kind string) error {
	return fmt.Errorf("artifact_path required for %s", kind)
}

func errUnknownProvider(provider string) error {
	return fmt.Errorf("provider %q is not handled by catalog provider step", provider)
}

// resolveArtifactLogged records resolution failures (missing file, disallowed path or
// URL) in the step install log so guest diagnostics show why the step failed.
func resolveArtifactLogged(scope fsutil.PathScope, artifactPath, kind, artifactHTTPBase string, log func(string)) (string, error) {
	path, err := ResolveArtifactPath(scope, artifactPath, kind, artifactHTTPBase)
	if err != nil {
		log("ERROR: " + err.Error())
	}
	return path, err
}
