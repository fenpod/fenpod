//go:build windows

package proctree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// exitNotFound is taskkill's exit code when the process is already gone.
const exitNotFound = 128

// Kill ends pid and every process it started. A process that already exited is
// not an error.
func Kill(pid int) error {
	if pid <= 0 {
		return nil
	}
	out, err := exec.Command(taskkillPath(), "/T", "/F", "/PID", strconv.Itoa(pid)).CombinedOutput()
	if err == nil {
		return nil
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == exitNotFound {
		return nil
	}
	return fmt.Errorf("taskkill /T /F /PID %d: %v: %s", pid, err, strings.TrimSpace(string(out)))
}

func taskkillPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "taskkill.exe")
}
