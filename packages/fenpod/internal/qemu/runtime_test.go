package qemu

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInspectVMAbsent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if runtime.GOOS == "windows" {
		t.Skip("unix paths")
	}
	dir, state, err := InspectVM("no-such-vm-xyz")
	if err != nil {
		t.Fatal(err)
	}
	if state != VMAbsent {
		t.Fatalf("%s %s", dir, state)
	}
}

func TestInspectVMRunningAndPoweroff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "inspect-demo"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(DiskPath(vmDir, vmName), []byte("qcow"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, state, err := InspectVM(vmName)
	if err != nil || state != VMPoweroff {
		t.Fatalf("%s %v", state, err)
	}
	// Write our own PID as "running"
	if err := os.WriteFile(PidFilePath(vmDir), []byte("$$\n"), 0o644); err != nil {
		// use current process pid
	}
	pid := os.Getpid()
	if err := os.WriteFile(PidFilePath(vmDir), []byte(itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, state, err = InspectVM(vmName)
	if err != nil || state != VMRunning {
		t.Fatalf("%s %v", state, err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestLoadCreateVmSpec(t *testing.T) {
	dir := t.TempDir()
	raw := `{
  "vm_name": "demo",
  "windows_iso": "/tmp/win.iso",
  "vm_user": "User",
  "vm_password": "pass",
  "memory_mb": 8192,
  "cpus": 4,
  "nat_rules": [{"name":"fenpod-agent","host_port":18080,"guest_port":8080,"protocol":"tcp"}]
}`
	if err := os.WriteFile(LaunchSpecPath(dir), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := LoadCreateVmSpec(dir)
	if err != nil {
		t.Fatal(err)
	}
	if spec.VMName != "demo" || spec.MemoryMB != 8192 || len(spec.NATRules) != 1 {
		t.Fatalf("%+v", spec)
	}
}
