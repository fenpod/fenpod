package qemu

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

func startActionPausingQEMU(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("qemu-system-aarch64")
	if err != nil {
		t.Skip("qemu-system-aarch64 not installed")
	}
	vmDir, err := os.MkdirTemp("/tmp", "wbrv")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(vmDir) })
	iso := filepath.Join(vmDir, "install.iso")
	if err := os.WriteFile(iso, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	argv := []string{
		"-machine", "virt", "-cpu", "cortex-a57", "-m", "128", "-display", "none", "-nodefaults",
		"-device", "qemu-xhci,id=usb",
	}
	mediaBoot := 1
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
			return vmDir
		}
		if time.Now().After(deadline) {
			t.Skip("QMP monitor did not come up")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestBareSystemResetFreezesUnderInstallAction(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF", "1")
	vmDir := startActionPausingQEMU(t)
	if res := qmp.Execute(CommandSocketPath(vmDir), "system_reset", nil, 5*time.Second); !res.OK {
		t.Fatal(res.Error)
	}
	time.Sleep(200 * time.Millisecond)
	if st, _ := QueryRunState(vmDir); st != RunStateInstallReboot {
		t.Fatalf("bare system_reset with install action must freeze to shutdown, got %q", st)
	}
}

func TestResetVMDoesNotFreezeUnderInstallAction(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF", "1")
	vmDir := startActionPausingQEMU(t)
	if err := ResetVM(vmDir); err != nil {
		t.Fatal(err)
	}
	st, err := QueryRunState(vmDir)
	if err != nil || st != "running" {
		t.Fatalf("ResetVM must leave VM running under install action, got state=%q err=%v", st, err)
	}
}

func TestRestoreNormalRebootActionAfterSoftEject(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF", "1")
	vmDir := startActionPausingQEMU(t)
	if err := EjectInstallMedia(vmDir, "test-soft-eject"); err != nil {
		t.Fatal(err)
	}
	if res := qmp.Execute(CommandSocketPath(vmDir), "system_reset", nil, 5*time.Second); !res.OK {
		t.Fatal(res.Error)
	}
	time.Sleep(200 * time.Millisecond)
	st, _ := QueryRunState(vmDir)
	if st == RunStateInstallReboot {
		t.Fatal("after soft eject, system_reset must not freeze to shutdown")
	}
	if st != "running" {
		_ = qmp.Execute(CommandSocketPath(vmDir), "cont", nil, 5*time.Second)
		st, _ = QueryRunState(vmDir)
	}
	if st != "running" {
		t.Fatalf("want running after eject+reset, got %q", st)
	}
}
