//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"strings"
)

// ConfigureAgentServiceRecovery sets fast SCM failure actions:
// restart after 1s, restart after 5s, reboot after 30s; reset period 60s.
func ConfigureAgentServiceRecovery(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("service name required")
	}
	// actions= type/delay_ms — restart/1000, restart/5000, reboot/30000
	cmd := exec.Command("sc.exe", "failure", name,
		"reset=", "60",
		"actions=", "restart/1000/restart/5000/reboot/30000",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sc failure: %w: %s", err, strings.TrimSpace(string(out)))
	}
	flag := exec.Command("sc.exe", "failureflag", name, "1")
	out, err = flag.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sc failureflag: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
