//go:build windows

package serviceops

import (
	"fmt"
	"os/exec"
	"strings"
)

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
