//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func runPostScript(ctx context.Context, install InstallSpec, packageID string, pctx ProviderContext) error {
	if !hasPostScript(install) {
		return nil
	}
	if err := validatePostScriptInstall(install); err != nil {
		return err
	}
	scope := pctx.pathScope()
	guestPath := strings.TrimSpace(stringFromInstall(install, "post_script_guest", ""))
	if guestPath == "" {
		if strings.TrimSpace(stringFromInstall(install, "post_script", "")) == "" {
			return nil
		}
		guestPath = filepath.Join(paths.GuestScriptsDir, safePostScriptGuestName(packageID))
	}
	resolved, err := scope.Resolve(guestPath)
	if err != nil {
		return fmt.Errorf("post_script path: %w", err)
	}
	if _, err := os.Stat(resolved); err != nil {
		return fmt.Errorf("post_script not found on guest: %s", resolved)
	}
	for _, rel := range parsePostCopyGuestPaths(install) {
		copyPath := filepath.Join(paths.GuestScriptsDir, filepath.FromSlash(rel))
		resolvedCopy, err := scope.Resolve(copyPath)
		if err != nil {
			return fmt.Errorf("post_copy path: %w", err)
		}
		if _, err := os.Stat(resolvedCopy); err != nil {
			return fmt.Errorf("post_copy file missing on guest: %s", resolvedCopy)
		}
	}
	argv := stringSliceFromInstall(install, "post_argv")
	args := append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", resolved}, argv...)
	log := func(msg string) { _ = AppendInstallLog(pctx.resolvedLogPath(), msg) }
	if pctx.OnProgress != nil {
		pctx.OnProgress("running", "post_script "+packageID)
	}
	log("post_script: powershell.exe " + strings.Join(args, " "))
	code, err := runCmd(ctx, "powershell.exe", args...)
	if code != 0 {
		return fmt.Errorf("post_script exit %d for %s: %w", code, packageID, err)
	}
	return nil
}
