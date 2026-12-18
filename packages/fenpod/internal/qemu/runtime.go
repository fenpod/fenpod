package qemu

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

type VMState string

const (
	VMAbsent   VMState = "absent"
	VMPoweroff VMState = "poweroff"
	VMRunning  VMState = "running"
)

func VMDir(vmName string) (string, error) {
	return paths.QemuVMDir(vmName)
}

func DiskPath(vmDir, vmName string) string {
	return filepath.Join(vmDir, vmName+".qcow2")
}

func PidFilePath(vmDir string) string {
	return filepath.Join(vmDir, "qemu.pid")
}

func LaunchSpecPath(vmDir string) string {
	return filepath.Join(vmDir, "launch-spec.json")
}

// ImageManifestID names the Windows image (visual phase templates) from launch-spec.json.
func ImageManifestID(vmDir string) string {
	if raw, err := os.ReadFile(LaunchSpecPath(vmDir)); err == nil {
		var data map[string]any
		if json.Unmarshal(raw, &data) == nil {
			for _, key := range []string{"iso_manifest_id", "image_manifest_id"} {
				if id, ok := data[key].(string); ok {
					if id = strings.TrimSpace(id); id != "" {
						return id
					}
				}
			}
		}
	}
	return defaultImageManifestID(vmDir)
}

// defaultImageManifestID is used when the launch spec names no image (a local
// --windows-iso). It must follow the VM architecture: phase templates are captured
// per image, and an x64 guest matched against ARM64 references misread a normal
// Setup window as a setup error dialog and aborted the install.
func defaultImageManifestID(vmDir string) string {
	base := strings.ToLower(filepath.Base(vmDir))
	if strings.HasSuffix(base, "-amd64") || strings.HasSuffix(base, "-x64") {
		return "win11-client-amd64"
	}
	if strings.HasSuffix(base, "-arm64") {
		return "win11-client-arm64"
	}
	if runtime.GOARCH == "amd64" {
		return "win11-client-amd64"
	}
	return "win11-client-arm64"
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Signal 0 checks existence without killing (Unix).
	err = proc.Signal(syscall.Signal(0))
	if err != nil {
		return false
	}
	// Zombies still accept signal 0; StopVM/InspectVM must not treat them as running
	// (SIGKILL leaves a zombie until the parent reaps).
	return !processZombie(pid)
}

func processZombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return false
	}
	state := strings.TrimSpace(string(out))
	return state != "" && (state[0] == 'Z' || state[0] == 'z')
}

// qmpSocketLive reports that a UNIX QMP socket accepts a short dial (file may exist
// as a stale leftover after QEMU exit).
func qmpSocketLive(socketPath string) bool {
	if strings.TrimSpace(socketPath) == "" {
		return false
	}
	conn, err := net.DialTimeout("unix", socketPath, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func ReadPID(pidFile string) (int, error) {
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, fmt.Errorf("invalid qemu.pid: %w", err)
	}
	return pid, nil
}

// InspectVM returns disk/pid-based state for ~/.fenpod/qemu/<name>.
func InspectVM(vmName string) (vmDir string, state VMState, err error) {
	vmDir, err = VMDir(vmName)
	if err != nil {
		return "", "", err
	}
	disk := DiskPath(vmDir, vmName)
	if st, e := os.Stat(disk); e != nil || st.IsDir() {
		return vmDir, VMAbsent, nil
	}
	pidFile := PidFilePath(vmDir)
	pid, e := ReadPID(pidFile)
	if e != nil {
		// No pidfile: still "running" if QMP answers so StartExistingVM will not twin.
		if qmpSocketLive(ControlSocketPath(vmDir)) || qmpSocketLive(MonitorSocketPath(vmDir)) {
			return vmDir, VMRunning, nil
		}
		return vmDir, VMPoweroff, nil
	}
	if !processAlive(pid) {
		if qmpSocketLive(ControlSocketPath(vmDir)) || qmpSocketLive(MonitorSocketPath(vmDir)) {
			// Stale pidfile; orphan QEMU still owns the sockets.
			return vmDir, VMRunning, nil
		}
		_ = os.Remove(pidFile)
		return vmDir, VMPoweroff, nil
	}
	return vmDir, VMRunning, nil
}
