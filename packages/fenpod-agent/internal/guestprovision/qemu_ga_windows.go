//go:build windows

package guestprovision

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installlog"
)

// SetQemuGuestAgentDefaults ensures qemu-ga is auto-start and running.
func SetQemuGuestAgentDefaults(logPath string, continueOnError bool) error {
	log := func(msg string) {
		if logPath != "" {
			_ = installlog.Append(logPath, msg)
		}
	}
	name, err := findQemuGuestAgentService()
	if err != nil {
		log("qemu-ga service not found (optional)")
		return nil
	}
	if out, err := exec.Command("sc.exe", "config", name, "start=", "auto").CombinedOutput(); err != nil {
		msg := fmt.Sprintf("WARN: sc config %s: %v: %s", name, err, strings.TrimSpace(string(out)))
		if continueOnError {
			log(msg)
			return nil
		}
		return fmt.Errorf("%s", msg)
	}
	status, err := serviceStatus(name)
	if err != nil {
		if continueOnError {
			log("WARN: qemu-ga status: " + err.Error())
			return nil
		}
		return err
	}
	if !strings.Contains(strings.ToLower(status), "running") {
		if out, err := exec.Command("sc.exe", "start", name).CombinedOutput(); err != nil {
			msg := fmt.Sprintf("WARN: start %s: %v: %s", name, err, strings.TrimSpace(string(out)))
			if continueOnError {
				log(msg)
				return nil
			}
			return fmt.Errorf("%s", msg)
		}
		log("Started " + name)
	} else {
		log(name + " already running")
	}
	return nil
}

func findQemuGuestAgentService() (string, error) {
	if _, err := serviceStatus("qemu-ga"); err == nil {
		return "qemu-ga", nil
	}
	out, err := exec.Command("sc.exe", "query", "type=", "service", "state=", "all").Output()
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "SERVICE_NAME:") {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(line, "SERVICE_NAME:"))
		displayOut, err := exec.Command("sc.exe", "qc", name).CombinedOutput()
		if err != nil {
			continue
		}
		text := strings.ToLower(string(displayOut))
		if strings.Contains(text, "qemu") && strings.Contains(text, "guest") {
			return name, nil
		}
	}
	return "", fmt.Errorf("qemu-ga service not found")
}

func serviceStatus(name string) (string, error) {
	out, err := exec.Command("sc.exe", "query", name).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "STATE") {
			return strings.TrimSpace(strings.TrimPrefix(line, "STATE              :")), nil
		}
	}
	return "", fmt.Errorf("state not found for %s", name)
}
