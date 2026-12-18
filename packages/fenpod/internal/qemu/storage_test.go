package qemu

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCreateQcow2Disk(t *testing.T) {
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("qemu-img not installed")
	}
	path := filepath.Join(t.TempDir(), "disk.qcow2")
	if err := CreateQcow2Disk(path, 1); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Size() == 0 {
		t.Fatalf("%v %v", st, err)
	}
	if err := CreateQcow2Disk(path, 1); err == nil {
		t.Fatal("expected refuse overwrite")
	}
}

func TestWriteLaunchSpecRoundTrip(t *testing.T) {
	dir := t.TempDir()
	spec := CreateVmSpec{
		VMName:             "demo",
		WindowsISO:         "/tmp/win.iso",
		InstallISORepacked: true,
		MemoryMB:           8192,
		CPUs:               4,
		DiskGB:             80,
		RepoRoot:           "/repo",
	}
	if err := WriteLaunchSpec(dir, spec); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCreateVmSpec(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.VMName != "demo" || !got.InstallISORepacked || got.MemoryMB != 8192 {
		t.Fatalf("%+v", got)
	}
}

func TestValidateCreateSpecRequiresRepacked(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "win.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ValidateCreateSpec(CreateVmSpec{VMName: "x", WindowsISO: iso})
	if err == nil || err.Error() == "" {
		t.Fatal("expected repack required")
	}
}

func TestCreateAndLaunchVMRefusesExisting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "exists"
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
	iso := filepath.Join(t.TempDir(), "win.iso")
	_ = os.WriteFile(iso, []byte("iso"), 0o644)
	_, err := CreateAndLaunchVM(CreateVmSpec{
		VMName: vmName, WindowsISO: iso, InstallISORepacked: true,
	}, false)
	if err == nil {
		t.Fatal("expected refuse existing")
	}
}
