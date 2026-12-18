package qemu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListVMs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "listed"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(DiskPath(vmDir, vmName), []byte("qcow"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteLaunchSpec(vmDir, CreateVmSpec{VMName: vmName, WindowsISO: "/x.iso", InstallISORepacked: true}); err != nil {
		t.Fatal(err)
	}
	vms, err := ListVMs()
	if err != nil {
		t.Fatal(err)
	}
	if len(vms) != 1 || vms[0].Name != vmName || vms[0].State != VMPoweroff {
		t.Fatalf("%+v", vms)
	}
}
