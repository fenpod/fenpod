//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/config"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/deploymeta"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/logging"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

func Upgrade(opts UpgradeOptions) error {
	source := strings.TrimSpace(opts.SourcePath)
	if source == "" {
		var err error
		source, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
	}
	configPath := strings.TrimSpace(opts.ConfigPath)
	if configPath == "" {
		configPath = ServiceConfigPath()
	}
	serviceName := strings.TrimSpace(opts.ServiceName)
	if serviceName == "" {
		serviceName = paths.DefaultServiceName
	}
	dest := filepath.Join(paths.ProgramFilesAgent, "fenpod-agent.exe")

	logPath := filepath.Join(paths.ProgramDataAgent, "logs", "upgrade.log")
	lg, logErr := logging.New(logPath, "info")
	if logErr == nil {
		lg.Info("upgrade start", "source", source, "dest", dest, "service", serviceName)
		defer lg.Close()
	}

	_ = stopAgentService(serviceName)
	// Early-serve holds :8080 and locks Program Files\...\fenpod-agent.exe. Stop by PID
	// file, then force-kill any remaining fenpod-agent.exe so the copy can succeed.
	if err := StopEarlyServe(paths.ProgramDataAgent); err != nil && lg != nil {
		lg.Warn("stop early serve before upgrade", "err", err.Error())
	}
	if err := forceKillAgentExe(lg); err != nil && lg != nil {
		lg.Warn("force-kill fenpod-agent before upgrade copy", "err", err.Error())
	}
	time.Sleep(500 * time.Millisecond)
	if err := installUpgradeBinary(source, dest); err != nil {
		if lg != nil {
			lg.Error("install upgrade binary failed", "err", err.Error())
		}
		_ = startAgentService(serviceName)
		_ = StartEarlyServe(dest, configPath, paths.ProgramDataAgent)
		return err
	}
	if err := deploymeta.RecordUpgrade(paths.ProgramDataAgent, dest, source); err != nil {
		_ = startAgentService(serviceName)
		return fmt.Errorf("record upgrade metadata: %w", err)
	}
	if err := config.FinalizeRuntime(configPath); err != nil {
		return fmt.Errorf("finalize runtime config: %w", err)
	}
	if err := EnsureAgentService(serviceName, dest, configPath); err != nil {
		return err
	}
	if lg != nil {
		lg.Info("upgrade ok", "dest", dest)
	}
	return nil
}

func resolveUpgradeRunner(sourcePath string) (string, error) {
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return "", fmt.Errorf("source_path required")
	}
	if _, err := os.Stat(sourcePath); err != nil {
		return "", fmt.Errorf("source binary: %w", err)
	}
	// Run upgrade from the staged binary so the installed exe is not locked during copy.
	return sourcePath, nil
}

func SpawnDetachedUpgrade(opts UpgradeSpawnOptions) error {
	runner, err := resolveUpgradeRunner(opts.SourcePath)
	if err != nil {
		return err
	}
	args, err := BuildUpgradeArgv(opts)
	if err != nil {
		return err
	}
	cmd := exec.Command(runner, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("spawn detached upgrade: %w", err)
	}
	return nil
}

func ProgramFilesAgentPath() string {
	return filepath.Join(paths.ProgramFilesAgent, "fenpod-agent.exe")
}

// forceKillAgentExe terminates running fenpod-agent.exe processes (early-serve or
// service host) so Program Files copy is not sharing-violation blocked. The upgrade
// runner itself is the staged catalog-staging binary, not Program Files.
func forceKillAgentExe(lg *logging.Logger) error {
	cmd := exec.Command("taskkill.exe", "/F", "/IM", "fenpod-agent.exe", "/T")
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if lg != nil && msg != "" {
		lg.Info("taskkill fenpod-agent.exe", "out", msg)
	}
	if err != nil {
		// "not found" is fine — nothing to kill.
		if strings.Contains(strings.ToLower(msg), "not found") ||
			strings.Contains(strings.ToLower(msg), "no instance") {
			return nil
		}
		return fmt.Errorf("taskkill: %v: %s", err, msg)
	}
	return nil
}
