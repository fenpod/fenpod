//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func InstallService(name, exePath, configPath string) error {
	return withServiceManager(func(m *mgr.Mgr) error {
		existing, err := m.OpenService(name)
		if err == nil {
			existing.Close()
			return fmt.Errorf("service %q already exists", name)
		}

		cfg := mgr.Config{
			DisplayName: name,
			StartType:   mgr.StartAutomatic,
		}
		args := []string{"run-service", "--config", configPath}
		s, err := m.CreateService(name, exePath, cfg, args...)
		if err != nil {
			return installServiceViaSC(name, exePath, configPath)
		}
		defer s.Close()
		return s.Start()
	})
}

func installServiceViaSC(name, exePath, configPath string) error {
	binPath := fmt.Sprintf(`"%s" run-service --config "%s"`, exePath, configPath)
	cmd := exec.Command("sc.exe", "create", name, "binPath=", binPath, "start=", "auto", "DisplayName=", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sc create: %w: %s", err, string(out))
	}
	start := exec.Command("sc.exe", "start", name)
	out, err = start.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sc start: %w: %s", err, string(out))
	}
	return nil
}

// EnsureAgentService installs the service or restarts it when already present (idempotent bootstrap).
func EnsureAgentService(name, exePath, configPath string) error {
	err := InstallService(name, exePath, configPath)
	if err == nil {
		_ = ConfigureAgentServiceRecovery(name)
		return nil
	}
	if strings.Contains(err.Error(), "already exists") || agentServiceExists(name) {
		if restartErr := restartAgentService(name); restartErr != nil {
			return restartErr
		}
		_ = ConfigureAgentServiceRecovery(name)
		return nil
	}
	if err2 := installServiceViaSC(name, exePath, configPath); err2 == nil {
		_ = ConfigureAgentServiceRecovery(name)
		return nil
	} else if agentServiceExists(name) {
		if restartErr := restartAgentService(name); restartErr != nil {
			return restartErr
		}
		_ = ConfigureAgentServiceRecovery(name)
		return nil
	}
	return err
}

func agentServiceExists(name string) bool {
	ok := false
	_ = withServiceManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(name)
		if err != nil {
			return err
		}
		_ = s.Close()
		ok = true
		return nil
	})
	return ok
}

// agentServiceRunning reports whether the service exists and is running.
func agentServiceRunning(name string) bool {
	running := false
	_ = withServiceManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(name)
		if err != nil {
			return err
		}
		defer s.Close()
		status, err := s.Query()
		if err != nil {
			return err
		}
		running = status.State == svc.Running
		return nil
	})
	return running
}

func restartAgentService(name string) error {
	_ = stopAgentService(name)
	return startAgentService(name)
}

func stopAgentService(name string) error {
	err := withServiceManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(name)
		if err != nil {
			return nil
		}
		defer s.Close()
		_, _ = s.Control(svc.Stop)
		time.Sleep(2 * time.Second)
		return nil
	})
	if err != nil {
		stop := exec.Command("sc.exe", "stop", name)
		_, _ = stop.CombinedOutput()
	}
	return nil
}

func startAgentService(name string) error {
	err := withServiceManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(name)
		if err != nil {
			return fmt.Errorf("open service %q: %w", name, err)
		}
		defer s.Close()
		if err := s.Start(); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "already running") {
				return nil
			}
			return err
		}
		return nil
	})
	if err != nil {
		start := exec.Command("sc.exe", "start", name)
		out, startErr := start.CombinedOutput()
		if startErr != nil {
			return fmt.Errorf("sc start: %w: %s", startErr, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return nil
}

func UninstallService(name string) error {
	err := withServiceManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(name)
		if err != nil {
			return err
		}
		defer s.Close()
		_, _ = s.Control(svc.Stop)
		time.Sleep(2 * time.Second)
		return s.Delete()
	})
	if err != nil {
		return uninstallServiceViaSC(name)
	}
	return nil
}

func uninstallServiceViaSC(name string) error {
	stop := exec.Command("sc.exe", "stop", name)
	_, _ = stop.CombinedOutput()
	del := exec.Command("sc.exe", "delete", name)
	out, err := del.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sc delete: %w: %s", err, string(out))
	}
	return nil
}

type agentService struct {
	serve func() error
}

func (s *agentService) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	done := make(chan error, 1)
	go func() { done <- s.serve() }()
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				return false, 0
			default:
			}
		case err := <-done:
			if err != nil {
				return true, 1
			}
			return false, 0
		}
	}
}

func RunService(name string, serve func() error) error {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !isService {
		return serve()
	}
	return svc.Run(name, &agentService{serve: serve})
}

func ServiceConfigPath() string {
	return filepath.Join(paths.ProgramDataAgent, "config.json")
}

func EnsureWorkdirLogs(workdir string) error {
	return os.MkdirAll(filepath.Join(workdir, "logs"), 0o755)
}
