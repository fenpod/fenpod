//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const earlyServePIDFile = "early-serve.pid"

// StartEarlyServe launches a detached `serve` process so the host can reach the agent
// before the Windows service is installed (SetupComplete may still be running).
func StartEarlyServe(exePath, configPath, workdir string) error {
	exePath = strings.TrimSpace(exePath)
	configPath = strings.TrimSpace(configPath)
	workdir = strings.TrimSpace(workdir)
	if exePath == "" || configPath == "" || workdir == "" {
		return fmt.Errorf("early serve: exe, config, and workdir required")
	}
	if err := os.MkdirAll(filepath.Join(workdir, "logs"), 0o755); err != nil {
		return err
	}
	_ = StopEarlyServe(workdir)

	logPath := filepath.Join(workdir, "logs", "early-serve.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("early serve log: %w", err)
	}

	cmd := exec.Command(exePath, "serve", "--config", configPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
	}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("early serve start: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	_ = logFile.Close()

	pidPath := filepath.Join(workdir, earlyServePIDFile)
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		_ = killPID(pid)
		return fmt.Errorf("early serve pid file: %w", err)
	}
	// Brief wait so ListenAndServe binds before SetupComplete continues.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if EarlyServeAlive(workdir) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// StopEarlyServe terminates a previously started early serve process (best effort).
func StopEarlyServe(workdir string) error {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		return nil
	}
	pidPath := filepath.Join(workdir, earlyServePIDFile)
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return nil
	}
	_ = os.Remove(pidPath)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return nil
	}
	return killPID(pid)
}

// EarlyServeAlive reports whether the early-serve PID file points at a live process.
func EarlyServeAlive(workdir string) bool {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(workdir, earlyServePIDFile))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return false
	}
	return pidAlive(pid)
}

func killPID(pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(handle)
	_ = windows.TerminateProcess(handle, 1)
	time.Sleep(200 * time.Millisecond)
	return nil
}

func pidAlive(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
