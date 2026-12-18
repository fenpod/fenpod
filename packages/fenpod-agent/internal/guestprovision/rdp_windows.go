//go:build windows

package guestprovision

import (
	"os/exec"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installlog"
	"golang.org/x/sys/windows/registry"
)

// EnableRDP opens RDP for dev NAT access and writes progress to logPath when set.
func EnableRDP(logPath string) error {
	log := func(msg string) {
		if logPath != "" {
			_ = installlog.Append(logPath, msg)
		}
	}
	log("fenpod-rdp start")

	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `System\CurrentControlSet\Control\Terminal Server`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	_ = k.SetDWordValue("fDenyTSConnections", 0)
	_ = k.SetDWordValue("DisableWallpaper", 1)
	_ = k.SetDWordValue("DisableThemes", 1)
	k.Close()

	rdp, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `System\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp`, registry.SET_VALUE)
	if err == nil {
		_ = rdp.SetDWordValue("UserAuthentication", 0)
		rdp.Close()
	}

	pol, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Policies\Microsoft\Windows NT\Terminal Services`, registry.SET_VALUE)
	if err == nil {
		_ = pol.SetDWordValue("fTurnOffNetworkDetect", 1)
		_ = pol.SetDWordValue("fEnablePerf", 1)
		pol.Close()
	}

	fw := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name=Fenpod RDP", "dir=in", "action=allow", "protocol=TCP", "localport=3389")
	if out, err := fw.CombinedOutput(); err != nil {
		text := strings.ToLower(string(out))
		if !strings.Contains(text, "already exists") && !strings.Contains(text, "duplicate") {
			log("WARN firewall: " + strings.TrimSpace(string(out)))
		}
	}
	log("fenpod-rdp ok")
	return nil
}
