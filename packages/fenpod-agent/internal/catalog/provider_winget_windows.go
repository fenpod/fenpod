//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func wingetInstall(ctx context.Context, install InstallSpec, log func(string), progress func(string, string), state *RunState) (StepResult, error) {
	pkg := stringFromInstall(install, "winget_id", "")
	if pkg == "" {
		return StepResult{}, fmt.Errorf("winget_id required")
	}

	if pkg == "Microsoft.AppInstaller" && appInstallerPresent() {
		log("App Installer already registered — skip winget install")
		progress("skipped", "App Installer already present")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}

	wingetExe := resolveWingetCommand()
	if wingetExe == "" {
		progress("running", "winget missing — bootstrapping App Installer")
		log("winget.exe not found — running App Installer bootstrap before " + pkg)
		if err := bootstrapAppInstaller(ctx, log, progress); err != nil {
			return StepResult{}, err
		}
		wingetExe = waitResolveWinget(ctx, log, progress)
	}

	if err := ensureWingetMsStoreTrust(ctx, wingetExe, log); err != nil {
		log("WARN: " + err.Error())
	}
	ensureWingetDirectDownloader(ctx, wingetExe, log)

	if wingetExe == "" {
		if pkg == "Microsoft.AppInstaller" && appInstallerPresent() {
			log("App Installer present after bootstrap — skip winget self-install")
			progress("skipped", "App Installer present — skip self-install")
			return StepResult{Status: "skipped", ExitCode: 0}, nil
		}
		hint := "check guest catalog log for Add-Appx / Add-AppxProvisionedPackage output"
		if appInstallerPresent() {
			hint = "App Installer package is registered but winget.exe is not resolvable yet (try guest reboot)"
		}
		return StepResult{}, fmt.Errorf("winget.exe not found after App Installer bootstrap — %s", hint)
	}

	loadWingetInstalled(ctx, wingetExe, state, log)
	if state.listedAsInstalled(pkg) {
		log("winget: " + pkg + " already installed - skip")
		progress("skipped", pkg+" already installed")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}

	// Without accepting the source agreements the very first winget call on a
	// new Windows answers with the agreement text, and nothing counts as installed.
	listOut, _ := exec.CommandContext(ctx, wingetExe, "list", "--id", pkg, "-e",
		"--disable-interactivity", "--accept-source-agreements").CombinedOutput()
	if strings.Contains(string(listOut), pkg) {
		log("winget: " + pkg + " already installed - skip")
		progress("skipped", pkg+" already installed")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}

	defaults := []string{
		"install", "--id", pkg,
		"--disable-interactivity", "--silent", "--exact",
		"--accept-package-agreements", "--accept-source-agreements",
		"--scope", "machine",
	}
	args := mergeArgs(defaults, stringSliceFromInstall(install, "winget_args"))
	progress("running", "winget install "+pkg)
	log(wingetExe + " " + strings.Join(args, " "))
	code, err := runCmd(ctx, wingetExe, args...)
	if !IsSuccess(code) && uint32(code) == WingetNoApplicableInstaller && wingetArgsHasScope(args) {
		// Every installer of this package is per-user. It has to run as the person
		// who will use it, not as the service account.
		log(fmt.Sprintf("winget: exit 0x%x for %s with --scope machine: the package only has a per-user installer", WingetNoApplicableInstaller, pkg))
		code, err = wingetInstallPerUser(ctx, pkg, wingetArgsWithoutScope(args), log, progress)
	}
	if !IsSuccess(code) {
		if uint32(code) == WingetPinnedCertMismatch {
			log(fmt.Sprintf("winget exit 0x%x (msstore cert pinning) for %s — enabling bypass and retrying", WingetPinnedCertMismatch, pkg))
			progress("running", "winget msstore trust workaround for "+pkg)
			if trustErr := ensureWingetMsStoreTrust(ctx, wingetExe, log); trustErr == nil {
				code, err = runCmd(ctx, wingetExe, args...)
			} else {
				log("WARN: msstore trust workaround failed: " + trustErr.Error())
			}
		}
	}
	if uint32(code) == WingetNoPackageFound {
		return StepResult{}, fmt.Errorf("winget has no package with the id %s (exit 0x%x): check the winget_id of this package; nothing was installed", pkg, WingetNoPackageFound)
	}
	if uint32(code) == ExitNeededFileNotFound {
		return StepResult{}, fmt.Errorf("winget could not start for %s: Windows did not find a file it needs (exit 0x%x). "+
			"%s", pkg, ExitNeededFileNotFound, missingRuntimeHint(wingetPackageArch(wingetExe)))
	}
	if !IsSuccess(code) {
		if IsWingetBenignExit(code) || (pkg == "Microsoft.AppInstaller" && appInstallerPresent()) {
			log(fmt.Sprintf("winget: treat exit %d for %s as already present", code, pkg))
			progress("skipped", pkg+" already present (winget exit "+fmt.Sprint(code)+")")
			return StepResult{Status: "skipped", ExitCode: 0}, nil
		}
		if IsWingetNetworkExit(code) {
			return StepResult{}, wingetNetworkError(code, pkg)
		}
		return StepResult{}, fmt.Errorf("winget exit %d for %s: %w", code, pkg, err)
	}
	noteReboot(state, code)
	log(fmt.Sprintf("winget ok: %s (exit %d)", pkg, code))
	progress("ok", fmt.Sprintf("winget ok: %s", pkg))
	return StepResult{Status: "ok", ExitCode: code, RebootRequested: IsRebootRequested(code)}, nil
}
