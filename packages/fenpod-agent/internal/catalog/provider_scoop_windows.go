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

func scoopBootstrap(ctx context.Context, install InstallSpec, log func(string), progress func(string, string)) (StepResult, error) {
	if commandExists("scoop.cmd") {
		log("Scoop already installed - skip bootstrap")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}
	url := stringFromInstall(install, "bootstrap_script_url", "https://get.scoop.sh")
	if err := validateBootstrapURL(url); err != nil {
		return StepResult{}, err
	}
	progress("running", "scoop bootstrap "+url)
	log("Scoop bootstrap: " + url)
	tmp := filepath.Join(os.TempDir(), "fenpod-scoop-install.ps1")
	if err := downloadFile(ctx, url, tmp); err != nil {
		return StepResult{}, err
	}
	code, err := runCmd(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", tmp, "-RunAsAdmin")
	if err != nil && !commandExists("scoop.cmd") {
		return StepResult{}, fmt.Errorf("scoop bootstrap failed (exit %d): %w", code, err)
	}
	if !commandExists("scoop.cmd") {
		return StepResult{}, fmt.Errorf("scoop bootstrap finished but scoop.cmd not found")
	}
	return StepResult{Status: "ok", ExitCode: 0}, nil
}

func ensureScoopBuckets(ctx context.Context, install InstallSpec, log func(string)) error {
	buckets := stringSliceFromInstall(install, "scoop_buckets")
	if len(buckets) == 0 {
		return nil
	}
	if !commandExists("scoop.cmd") {
		return fmt.Errorf("scoop.cmd not found - install scoop (scoop_bootstrap) first")
	}
	for _, bucket := range buckets {
		bucket = strings.TrimSpace(bucket)
		if bucket == "" {
			continue
		}
		list, _ := exec.CommandContext(ctx, "scoop.cmd", "bucket", "list").CombinedOutput()
		if strings.Contains(string(list), bucket) {
			log("scoop bucket already present: " + bucket)
			continue
		}
		log("scoop bucket add " + bucket)
		code, err := runCmd(ctx, "scoop.cmd", "bucket", "add", bucket)
		if code != 0 {
			return fmt.Errorf("scoop bucket add failed for %s: %w", bucket, err)
		}
	}
	return nil
}

func scoopInstall(ctx context.Context, install InstallSpec, log func(string), progress func(string, string)) (StepResult, error) {
	if !commandExists("scoop.cmd") {
		return StepResult{}, fmt.Errorf("scoop.cmd not found - install scoop (scoop_bootstrap) first")
	}
	pkg := stringFromInstall(install, "scoop_package", "")
	if pkg == "" {
		pkg = stringFromInstall(install, "package", "")
	}
	if pkg == "" {
		return StepResult{}, fmt.Errorf("scoop_package required")
	}
	ver := stringFromInstall(install, "scoop_version", "")
	if ver == "" {
		ver = stringFromInstall(install, "package_version", "")
	}
	if err := ensureScoopBuckets(ctx, install, log); err != nil {
		return StepResult{}, err
	}
	list, _ := exec.CommandContext(ctx, "scoop.cmd", "list", pkg).CombinedOutput()
	if strings.Contains(string(list), pkg) {
		log("scoop: " + pkg + " already installed - skip")
		return StepResult{Status: "skipped", ExitCode: 0}, nil
	}
	args := append([]string{"install", pkg, "--global"}, stringSliceFromInstall(install, "scoop_args")...)
	if ver != "" {
		args = append(args, "--version", ver)
	}
	progress("running", "scoop install "+pkg)
	log("scoop.cmd " + strings.Join(args, " "))
	code, err := runCmd(ctx, "scoop.cmd", args...)
	if code != 0 {
		return StepResult{}, fmt.Errorf("scoop exit %d for %s: %w", code, pkg, err)
	}
	return StepResult{Status: "ok", ExitCode: code}, nil
}
