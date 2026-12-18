//go:build windows

package tasks

import (
	"fmt"
	"os/exec"
	"strings"
)

func platformServiceList() ([]map[string]string, error) {
	cmd := exec.Command("sc.exe", "query", "type=", "service", "state=", "all")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	services := []map[string]string{}
	var current map[string]string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SERVICE_NAME:") {
			if current != nil {
				services = append(services, current)
			}
			current = map[string]string{"name": strings.TrimSpace(strings.TrimPrefix(line, "SERVICE_NAME:"))}
		} else if current != nil && strings.HasPrefix(line, "STATE") {
			current["state"] = strings.TrimSpace(strings.TrimPrefix(line, "STATE              :"))
		}
	}
	if current != nil {
		services = append(services, current)
	}
	return services, nil
}

func platformServiceStatus(name string) (map[string]string, error) {
	cmd := exec.Command("sc.exe", "query", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	st := map[string]string{"name": name}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "STATE") {
			st["state"] = strings.TrimSpace(strings.TrimPrefix(line, "STATE              :"))
		}
	}
	return st, nil
}

func platformServiceStart(name string) error {
	cmd := exec.Command("sc.exe", "start", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformServiceStop(name string) error {
	cmd := exec.Command("sc.exe", "stop", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformServiceInstall(exePath string, exeArgs []string, workingDir string) error {
	if workingDir != "" {
		// caller resolves path; use as-is
	}
	cmd := exec.Command(exePath, exeArgs...)
	if workingDir != "" {
		cmd.Dir = workingDir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func platformServiceDelete(name string) error {
	cmd := exec.Command("sc.exe", "delete", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
