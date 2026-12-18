//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func chocoBootstrap(ctx context.Context, install InstallSpec, log func(string), progress func(string, string)) (StepResult, error) {
	if commandExists("choco.exe") {
		log("Chocolatey already installed - skip bootstrap")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}
	url := stringFromInstall(install, "bootstrap_script_url", "https://community.chocolatey.org/install.ps1")
	if err := validateBootstrapURL(url); err != nil {
		return StepResult{}, err
	}
	progress("running", "choco bootstrap "+url)
	log("Chocolatey bootstrap: " + url)
	tmp := filepath.Join(os.TempDir(), "fenpod-choco-install.ps1")
	if err := downloadFile(ctx, url, tmp); err != nil {
		return StepResult{}, err
	}
	code, err := runCmd(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", tmp)
	if err != nil && !commandExists("choco.exe") {
		return StepResult{}, fmt.Errorf("choco bootstrap failed (exit %d): %w", code, err)
	}
	if !commandExists("choco.exe") {
		return StepResult{}, fmt.Errorf("choco bootstrap finished but choco.exe not found")
	}
	return StepResult{Status: "ok", ExitCode: 0}, nil
}

func chocoInstall(ctx context.Context, install InstallSpec, log func(string), progress func(string, string)) (StepResult, error) {
	if !commandExists("choco.exe") {
		return StepResult{}, fmt.Errorf("choco.exe not found - install chocolatey (choco_bootstrap) first")
	}
	pkg := stringFromInstall(install, "choco_package", "")
	if pkg == "" {
		pkg = stringFromInstall(install, "package", "")
	}
	if pkg == "" {
		return StepResult{}, fmt.Errorf("choco_package required")
	}
	ver := stringFromInstall(install, "choco_version", "")
	if ver == "" {
		ver = stringFromInstall(install, "package_version", "")
	}
	list, _ := exec.CommandContext(ctx, "choco.exe", "list", "--local-only", "--exact", pkg, "-r").CombinedOutput()
	if strings.Contains(string(list), pkg) {
		log("choco: " + pkg + " already installed - skip")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}
	args := append([]string{"install", pkg, "-y", "--no-progress", "--limit-output"}, stringSliceFromInstall(install, "choco_args")...)
	if ver != "" {
		args = append(args, "--version", ver)
	}
	progress("running", "choco install "+pkg)
	log("choco.exe " + strings.Join(args, " "))
	code, err := runCmd(ctx, "choco.exe", args...)
	if code != 0 {
		return StepResult{}, fmt.Errorf("choco exit %d for %s: %w", code, pkg, err)
	}
	return StepResult{Status: "ok", ExitCode: code}, nil
}
