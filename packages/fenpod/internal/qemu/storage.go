package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CreateQcow2Disk runs qemu-img create -f qcow2. Fails if path already exists.
func CreateQcow2Disk(path string, sizeGB int) error {
	if sizeGB <= 0 {
		sizeGB = 64
	}
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		return fmt.Errorf("qcow2 already exists (refusing overwrite): %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	qemuImg, err := LookPath("qemu-img")
	if err != nil {
		return fmt.Errorf("qemu-img not found on PATH (install QEMU)")
	}
	cmd := exec.Command(qemuImg, "create", "-f", "qcow2", path, fmt.Sprintf("%dG", sizeGB))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img create failed: %w: %s", err, string(out))
	}
	return nil
}
