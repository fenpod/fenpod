//go:build windows

package setup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/guestprovision"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"
)

const (
	fenpodProgramData = paths.LegacyFenpodRoot
	catalogInitialLog = paths.LegacyCatalogInitialLog
)

// RunSetupComplete performs UAC, initial catalog, virtio, and RDP during first-boot provisioning.
func RunSetupComplete(opts SetupCompleteOptions) error {
	root := strings.TrimSpace(opts.ProvisioningRoot)
	if root == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve provisioning root: %w", err)
		}
		root = filepath.Dir(exe)
	}

	logPath := filepath.Join(root, "setupcomplete.log")
	okMarker := filepath.Join(root, "setupcomplete.ok")
	logger := newSetupCompleteLogger(root)

	if _, err := os.Stat(okMarker); err == nil {
		logger.Write("fenpod-setupcomplete skip (setupcomplete.ok present)")
		return nil
	}
	if logTailContainsOK(logPath) {
		logger.Write("fenpod-setupcomplete skip (log shows prior ok)")
		_ = os.WriteFile(okMarker, []byte(""), 0o644)
		return nil
	}

	logger.Write(paths.SetupCompleteStart)

	if err := importUACPolicy(root, logger); err != nil {
		return finishSetupCompleteError(logger, err)
	}
	// WU defer is best-effort: UsoSvc stop frequently fails during specialize.
	if err := deferWindowsUpdateEarly(logger); err != nil {
		logger.Write("WARN: defer Windows Update: " + err.Error() + " — continuing SetupComplete")
	}
	seedProgramData(root, logger)
	if err := runInitialCatalog(root, logger); err != nil {
		return finishSetupCompleteError(logger, err)
	}
	if err := guestprovision.InstallVirtioGuest(root, logPath); err != nil {
		logger.Write("WARN: virtio guest install: " + err.Error())
	}
	if err := guestprovision.SetQemuGuestAgentDefaults(logPath, true); err != nil {
		logger.Write("WARN: qemu-ga tune: " + err.Error())
	}
	if err := guestprovision.EnableRDP(logPath); err != nil {
		logger.Write("WARN: RDP enable: " + err.Error())
	}

	logger.Write(paths.SetupCompleteOK)
	_ = os.WriteFile(okMarker, []byte(""), 0o644)
	mirrorSetupCompleteLog(root)
	// Ensure /v1/ready can flip even when SetupComplete is re-run outside bootstrap.
	if err := WriteReadyMarker(paths.ProgramDataAgent); err != nil {
		logger.Write("WARN: write ready.json: " + err.Error())
	} else {
		logger.Write("ready.json written")
	}
	return nil
}

func finishSetupCompleteError(logger *setupCompleteLogger, err error) error {
	logger.Write("ERR " + err.Error())
	return err
}

func deferWindowsUpdateEarly(logger *setupCompleteLogger) error {
	result, err := wupolicy.Defer(wupolicy.DefaultPauseDays)
	if err != nil {
		return fmt.Errorf("defer Windows Update: %w", err)
	}
	status, _ := result["status"].(string)
	if status == "" {
		status = "deferred"
	}
	logger.Write("windows-update " + status + " (SetupComplete)")
	if warnings, ok := result["warnings"].([]string); ok {
		for _, w := range warnings {
			logger.Write("WARN: windows-update " + w)
		}
	}
	return nil
}

func importUACPolicy(root string, logger *setupCompleteLogger) error {
	uacReg := filepath.Join(root, "policy", "uac-dev-never-notify.reg")
	if _, err := os.Stat(uacReg); err != nil {
		logger.Write("WARN: no policy\\uac-dev-never-notify.reg on ISO")
		return nil
	}
	logger.Write("UAC dev policy (reg import from provisioning ISO)")
	cmd := exec.Command("reg.exe", "import", uacReg)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg import UAC policy: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func seedProgramData(root string, logger *setupCompleteLogger) {
	fenpodRoot := fenpodProgramData
	for _, pair := range []struct{ src, dst string }{
		{filepath.Join(root, "lib", "powershell"), filepath.Join(fenpodRoot, "lib", "powershell")},
		{filepath.Join(root, "scripts"), filepath.Join(fenpodRoot, "scripts")},
	} {
		if _, err := os.Stat(pair.src); err != nil {
			continue
		}
		if err := fsutil.CopyTree(pair.src, pair.dst); err != nil {
			logger.Write("WARN: seed " + pair.dst + ": " + err.Error())
			continue
		}
		logger.Write("seeded " + pair.dst + " from provisioning ISO")
	}
	manifestSrc := filepath.Join(root, "diagnostics.manifest.json")
	if _, err := os.Stat(manifestSrc); err != nil {
		manifestSrc = filepath.Join(root, "scripts", "diagnostics.manifest.json")
	}
	if _, err := os.Stat(manifestSrc); err == nil {
		dst := filepath.Join(fenpodRoot, "diagnostics.manifest.json")
		if err := fsutil.CopyFile(manifestSrc, dst); err != nil {
			logger.Write("WARN: seed diagnostics.manifest.json: " + err.Error())
		} else {
			logger.Write("seeded diagnostics.manifest.json to ProgramData fenpod root")
		}
	}
}

func runInitialCatalog(root string, logger *setupCompleteLogger) error {
	initialPlan := filepath.Join(root, "catalog", "catalog-plan-initial.json")
	if _, err := os.Stat(initialPlan); err != nil {
		logger.Write("no initial catalog plan (additional steps: fenpod project state apply --guest)")
		return nil
	}

	logger.Write("catalog-plan-initial (SYSTEM via fenpod-agent catalog)")
	planLog := catalogInitialLog
	if err := os.MkdirAll(filepath.Dir(planLog), 0o755); err != nil {
		return err
	}

	plan, err := catalog.LoadPlanFile(initialPlan)
	if err != nil {
		return err
	}

	result, err := catalog.RunPlan(context.Background(), plan, nil, planLog, paths.ProgramDataAgent, SetupCompleteStrictEnabled())
	if result.RebootRequested || result.ExitCode == catalog.CatalogRebootExit {
		logger.Write("catalog-plan-initial: reboot deferred until SetupComplete finishes (agent/RDP/virtio)")
	}
	if err != nil && result.ExitCode != catalog.CatalogRebootExit {
		msg := fmt.Sprintf("catalog-plan-initial exit %d (see %s)", result.ExitCode, planLog)
		if SetupCompleteStrictEnabled() {
			return fmt.Errorf("%s", msg)
		}
		logger.Write("WARN: " + msg + " - continuing agent/RDP/virtio (re-run catalog via fenpod apply --guest)")
	}

	recordHostPackages(root, plan, logger)
	return nil
}

func recordHostPackages(root string, plan catalog.Plan, logger *setupCompleteLogger) {
	b, err := HostPackageRecordJSON(plan)
	if err != nil {
		logger.Write("WARN: record host packages: " + err.Error())
		return
	}
	if b == nil {
		return
	}
	recordPath := filepath.Join(root, "setupcomplete-host-packages.json")
	if err := os.WriteFile(recordPath, b, 0o644); err != nil {
		logger.Write("WARN: record host packages: " + err.Error())
		return
	}
	logger.Write("recorded host ISO packages: " + strings.Join(HostPackageIDs(plan), ", "))
}

func mirrorSetupCompleteLog(root string) {
	src := filepath.Join(root, "setupcomplete.log")
	dst := filepath.Join(fenpodProgramData, "logs", "setupcomplete.log")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return
	}
	if err := fsutil.CopyFile(src, dst); err != nil {
		return
	}
}
