//go:build windows

package reboot

import (
	"fmt"
	"os/exec"
	"strconv"
)

func Schedule(delaySec int) error {
	if delaySec < 0 {
		delaySec = 0
	}
	args := []string{"/c", "shutdown", "/r", "/t", strconv.Itoa(delaySec), "/f"}
	cmd := exec.Command("cmd.exe", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("shutdown /r: %w: %s", err, string(out))
	}
	return nil
}

// Shutdown turns Windows off completely after delaySec. "shutdown /s" without
// /hybrid is a full shutdown: no fast-startup hibernation file is written, so the
// disk is left clean for the host to copy or to start from again.
func Shutdown(delaySec int) error {
	if delaySec < 0 {
		delaySec = 0
	}
	args := []string{"/c", "shutdown", "/s", "/t", strconv.Itoa(delaySec), "/f"}
	cmd := exec.Command("cmd.exe", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("shutdown /s: %w: %s", err, string(out))
	}
	return nil
}
