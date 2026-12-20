package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func formatArgv(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if strings.ContainsAny(a, " \t\"'\\") {
			parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			parts[i] = a
		}
	}
	return strings.Join(parts, " ")
}

func recordCmdline(pidFile, cmdline string) {
	vmDir := filepath.Dir(pidFile)
	_ = os.MkdirAll(vmDir, 0o755)
	_ = os.WriteFile(filepath.Join(vmDir, "qemu-last-cmdline.txt"), []byte(cmdline+"\n"), 0o644)
}

func qemuSubprocessEnv() []string {
	env := os.Environ()
	if runtime.GOOS == "darwin" {
		for _, e := range env {
			if strings.HasPrefix(e, "OBJC_DISABLE_INITIALIZE_FORK_SAFETY=") {
				return env
			}
		}
		return append(env, "OBJC_DISABLE_INITIALIZE_FORK_SAFETY=YES")
	}
	return env
}

func argvHasDaemonize(argv []string) bool {
	for _, a := range argv {
		if a == "-daemonize" {
			return true
		}
	}
	return false
}

// cmdlineClearsInstallEjectMarker is true when argv re-attaches bootable install media.
// Specialize USB uses the same device id without bootindex and must keep handoff markers.
func cmdlineClearsInstallEjectMarker(cmdline string) bool {
	if !strings.Contains(cmdline, "id="+installDeviceID) {
		return false
	}
	return strings.Contains(cmdline, installDeviceID+",bootindex=") ||
		strings.Contains(cmdline, "id="+installDeviceID+",bootindex=")
}

// SpawnQEMU launches QEMU and waits until qemu.pid exists (or daemonize returns).
func SpawnQEMU(argv []string, pidFile string, timeout time.Duration) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty qemu argv")
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	cmdline := formatArgv(argv)
	recordCmdline(pidFile, cmdline)
	vmDir := filepath.Dir(pidFile)
	WriteInstallBootLog(vmDir, "qemu-launch: "+cmdline)
	rotateFirmwareSerialLog(vmDir)
	if cmdlineClearsInstallEjectMarker(cmdline) {
		// Bootable install media is back — clear all handoff signals so stall recovery,
		// ResetVM re-arm, and SecureGuestBoot do not trust a prior install's markers.
		clearInstallHandoffMarkers(vmDir)
	}
	env := qemuSubprocessEnv()
	keepWindowAwake(argv)

	if argvHasDaemonize(argv) && qemuUsesDaemonize() {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			detail := strings.TrimSpace(string(out))
			if detail != "" {
				return fmt.Errorf("QEMU failed: %s\nCommand: %s", detail, cmdline)
			}
			return fmt.Errorf("QEMU failed: %w\nCommand: %s", err, cmdline)
		}
		return nil
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	cmd.Stdout = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if st, err := os.Stat(pidFile); err == nil && !st.IsDir() {
			applyHostZoom(argv)
			return nil
		}
		select {
		case err := <-waitErr:
			buf := make([]byte, 8192)
			n, _ := stderrPipe.Read(buf)
			detail := strings.TrimSpace(string(buf[:n]))
			if err != nil && detail != "" {
				return fmt.Errorf("QEMU exited early: %s\nCommand: %s", detail, cmdline)
			}
			if detail != "" {
				return fmt.Errorf("QEMU exited early: %s\nCommand: %s", detail, cmdline)
			}
			return fmt.Errorf("QEMU exited early\nCommand: %s", cmdline)
		default:
			time.Sleep(100 * time.Millisecond)
		}
	}
	if st, err := os.Stat(pidFile); err != nil || st.IsDir() {
		if cmd.Process != nil {
			_ = os.WriteFile(pidFile, []byte(fmt.Sprintf("%d\n", cmd.Process.Pid)), 0o644)
		}
	}
	applyHostZoom(argv)
	return nil
}
