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
