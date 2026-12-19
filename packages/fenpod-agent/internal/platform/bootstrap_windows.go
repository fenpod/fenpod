//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/config"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/deploymeta"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/logging"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func Bootstrap(opts BootstrapOptions) error {
	serviceName := opts.ServiceName
	if serviceName == "" {
		serviceName = paths.DefaultServiceName
	}

	// 1) Stage runtime files first so we can listen ASAP (before long SetupComplete).
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	destExe := filepath.Join(paths.ProgramFilesAgent, "fenpod-agent.exe")
	// A second start of the same bootstrap (see bootstrap_stamp.go) must not take
	// a working agent down.
	stamp, stampErr := bootstrapStampOf(exe, opts.ConfigPath, opts.TokenPath)
	if stampErr == nil && opts.InstallService &&
		bootstrapAlreadyDone(paths.ProgramDataAgent, destExe, stamp) && agentServiceRunning(serviceName) {
		if l, err := logging.New(filepath.Join(paths.ProgramDataAgent, "logs", "bootstrap.log"), "info"); err == nil {
			l.Info("bootstrap already complete: same agent, configuration and token, service running - nothing to do")
			l.Close()
		}
		return nil
	}
	if agentServiceExists(serviceName) {
		_ = stopAgentService(serviceName)
	}
	if err := fsutil.CopyFile(exe, destExe); err != nil {
		return fmt.Errorf("copy agent binary: %w", err)
	}
	if err := deploymeta.RecordBootstrap(paths.ProgramDataAgent, destExe); err != nil {
		return fmt.Errorf("record deploy metadata: %w", err)
	}
	if err := os.MkdirAll(paths.ProgramDataAgent, 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(paths.ProgramDataAgent, "logs", "bootstrap.log")
	var lg *logging.Logger
	if l, err := logging.New(logPath, "info"); err == nil {
		lg = l
		defer lg.Close()
		lg.Info("bootstrap start", "exe", destExe)
	}
	if opts.ConfigPath != "" {
		if err := fsutil.CopyFile(opts.ConfigPath, filepath.Join(paths.ProgramDataAgent, "config.json")); err != nil {
			return fmt.Errorf("copy config: %w", err)
		}
	}
	if opts.TokenPath != "" {
		if err := fsutil.CopyFile(opts.TokenPath, filepath.Join(paths.ProgramDataAgent, "token.txt")); err != nil {
			return fmt.Errorf("copy token: %w", err)
		}
	}
	if err := EnsureAgentFirewallRule(); err != nil {
		if os.Getenv("FENPOD_AGENT_FIREWALL_WARN_ONLY") == "1" {
			if lg != nil {
				lg.Warn("agent firewall rule", "err", err.Error())
			}
		} else {
			return fmt.Errorf("agent firewall rule: %w", err)
		}
	}
	configPath := filepath.Join(paths.ProgramDataAgent, "config.json")
	if err := finalizeRuntimeConfig(configPath); err != nil {
		if lg != nil {
			lg.Warn("finalize runtime config", "err", err.Error())
		}
	}

	// 2) Detached serve so host can /v1/health while SetupComplete runs.
	if err := StartEarlyServe(destExe, configPath, paths.ProgramDataAgent); err != nil {
		if lg != nil {
			lg.Warn("early serve", "err", err.Error())
		}
	} else if lg != nil {
		lg.Info("early serve started", "workdir", paths.ProgramDataAgent)
	}

	// 3) SetupComplete (WU defer, virtio, initial catalog, …) with agent already listening.
	if opts.ProvisioningRoot != "" && !opts.SkipSetupComplete {
		if err := setup.RunSetupComplete(setup.SetupCompleteOptions{
			ProvisioningRoot: opts.ProvisioningRoot,
		}); err != nil {
			return fmt.Errorf("setup complete: %w", err)
		}
	}

	// 4) Promote to Windows service (stops early serve first to free the listen port).
	_ = StopEarlyServe(paths.ProgramDataAgent)
	if opts.InstallService {
		if err := EnsureAgentService(serviceName, destExe, configPath); err != nil {
			// Keep communicating if SCM install fails.
			if earlyErr := StartEarlyServe(destExe, configPath, paths.ProgramDataAgent); earlyErr != nil && lg != nil {
				lg.Warn("early serve fallback after service failure", "err", earlyErr.Error())
			}
			return err
		}
		if err := ConfigureAgentServiceRecovery(serviceName); err != nil {
			if lg != nil {
				lg.Warn("service recovery actions", "err", err.Error())
			}
		} else if lg != nil {
			lg.Info("service recovery configured", "service", serviceName)
		}
	} else if !EarlyServeAlive(paths.ProgramDataAgent) {
		// No service requested: leave a detached serve running.
		if err := StartEarlyServe(destExe, configPath, paths.ProgramDataAgent); err != nil && lg != nil {
			lg.Warn("early serve (no service)", "err", err.Error())
		}
	}

	_ = setup.ClearRebootPending(paths.ProgramDataAgent)
	if stampErr == nil {
		_ = saveBootstrapStamp(paths.ProgramDataAgent, stamp)
	}
	return writeBootstrapOK(paths.ProgramDataAgent)
}

func writeBootstrapOK(programDataDir string) error {
	ready := filepath.Join(programDataDir, "ready.json")
	payload := fmt.Sprintf("{\"ready\":true,\"ts\":\"%s\"}\n", time.Now().UTC().Format(time.RFC3339Nano))
	return os.WriteFile(ready, []byte(payload), 0o644)
}

func Stage(sourceDir, destDir string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		src := filepath.Join(sourceDir, e.Name())
		dst := filepath.Join(destDir, e.Name())
		if e.IsDir() {
			if err := fsutil.CopyTree(src, dst); err != nil {
				return err
			}
			continue
		}
		if err := fsutil.CopyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func finalizeRuntimeConfig(configPath string) error {
	return config.FinalizeRuntime(configPath)
}
