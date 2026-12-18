package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// startPausingQEMU boots a firmware-less aarch64 virt VM with the install reboot action
// and a USB install CD, so the QMP handoff runs against real QEMU semantics.
func startPausingQEMU(t *testing.T) (vmDir, diskPath string) {
	t.Helper()
	bin, err := exec.LookPath("qemu-system-aarch64")
	if err != nil {
		t.Skip("qemu-system-aarch64 not installed")
	}
	// UNIX socket paths are limited to ~104 bytes; t.TempDir is too long on macOS.
	vmDir, err = os.MkdirTemp("/tmp", "wbir")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(vmDir) })
	iso := filepath.Join(vmDir, "install.iso")
	diskPath = filepath.Join(vmDir, "disk.qcow2")
	if err := os.WriteFile(iso, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	argv := []string{
		"-machine", "virt", "-cpu", "cortex-a57", "-m", "128", "-display", "none", "-nodefaults",
		"-device", "qemu-xhci,id=usb",
	}
	mediaBoot := 2
	argv = append(argv, armVirtUSBCdrom(iso, installDriveID, installDeviceID, &mediaBoot)...)
	argv = append(argv, qmpMonitorArgs(vmDir)...)
	argv = append(argv, installRebootActionArgs()...)
	cmd := exec.Command(bin, argv...)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if st, err := QueryRunState(vmDir); err == nil && st == "running" {
			return vmDir, diskPath
		}
		if time.Now().After(deadline) {
			t.Skip("QMP monitor did not come up (sandboxed?)")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func guestReboot(t *testing.T, vmDir string) {
	t.Helper()
	if res := qmp.Execute(MonitorSocketPath(vmDir), "system_reset", nil, 5*time.Second); !res.OK {
		t.Fatal(res.Error)
	}
	st, err := QueryRunState(vmDir)
	if err != nil || st != RunStateInstallReboot {
		t.Fatalf("reboot must freeze the install VM: state=%q err=%v", st, err)
	}
}

func TestResumeAfterInstallRebootRealQEMU(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_EJECT_GIB", "2")
	vmDir, disk := startPausingQEMU(t)

	if r, err := ResumeAfterInstallReboot(vmDir, disk); err != nil || r.Paused {
		t.Fatalf("running VM must be left alone: %+v %v", r, err)
	}

	// Early reboot (disk below threshold): media kept, pause re-armed.
	guestReboot(t, vmDir)
	r, err := ResumeAfterInstallReboot(vmDir, disk)
	if err != nil || !r.Paused || r.HandedOff || !strings.Contains(r.Detail, "install media still bootable") {
		t.Fatalf("early reboot: %+v %v", r, err)
	}
	if got := qomBootindex(t, vmDir); got != 2 {
		t.Fatalf("early reboot must keep install media bootindex 2, got %v", got)
	}
	if st, _ := QueryRunState(vmDir); st != "running" {
		t.Fatalf("state after early resume=%q", st)
	}
	guestReboot(t, vmDir)

	// Windows on disk: media stays readable (specialize stages provisioning from it)
	// but is no longer a boot option; normal reboots restored.
	if err := os.WriteFile(disk, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(disk, 3<<30); err != nil {
		t.Fatal(err)
	}
	r, err = ResumeAfterInstallReboot(vmDir, disk)
	if err != nil || !r.HandedOff || !strings.Contains(r.Detail, "install media no longer bootable") {
		t.Fatalf("handoff: %+v %v", r, err)
	}
	if !InstallBootHandedOff(vmDir) {
		t.Fatal("handoff must write the handoff marker")
	}
	if got := qomBootindex(t, vmDir); got != -1 {
		t.Fatalf("install media must lose its bootindex, got %v", got)
	}
	res := qmp.Execute(MonitorSocketPath(vmDir), "query-block", nil, 5*time.Second)
	if !res.OK || !strings.Contains(fmt.Sprint(res.ReturnValue), installDriveID) {
		t.Fatalf("install media must stay attached for specialize staging: %v %s", res.ReturnValue, res.Error)
	}
	if res := qmp.Execute(MonitorSocketPath(vmDir), "system_reset", nil, 5*time.Second); !res.OK {
		t.Fatal(res.Error)
	}
	if st, _ := QueryRunState(vmDir); st != "running" {
		t.Fatalf("reboots after handoff must not pause: state=%q", st)
	}
}

func qomBootindex(t *testing.T, vmDir string) any {
	t.Helper()
	res := qmp.Execute(MonitorSocketPath(vmDir), "qom-get", map[string]any{
		"path": "/machine/peripheral/" + installDeviceID, "property": "bootindex",
	}, 5*time.Second)
	if !res.OK {
		t.Fatal(res.Error)
	}
	if f, ok := res.ReturnValue.(float64); ok {
		return int(f)
	}
	return res.ReturnValue
}
