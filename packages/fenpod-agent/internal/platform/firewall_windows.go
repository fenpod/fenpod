//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"strings"
)

const agentFirewallRuleName = "Fenpod Agent HTTP"

// EnsureAgentFirewallRule allows inbound TCP 8080 for QEMU NAT (host :18080 -> guest :8080).
func EnsureAgentFirewallRule() error {
	cmd := exec.Command(
		"netsh", "advfirewall", "firewall", "add", "rule",
		"name="+agentFirewallRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=8080",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	text := strings.ToLower(string(out))
	if strings.Contains(text, "already exists") || strings.Contains(text, "duplicate") {
		return nil
	}
	return fmt.Errorf("netsh firewall add rule: %w: %s", err, strings.TrimSpace(string(out)))
}
