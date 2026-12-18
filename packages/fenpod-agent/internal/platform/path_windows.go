//go:build windows

package platform

import (
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func expandEnvironmentStrings(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	src, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return value
	}
	n, err := windows.ExpandEnvironmentStrings(src, nil, 0)
	if err != nil || n == 0 {
		return value
	}
	buf := make([]uint16, n)
	n, err = windows.ExpandEnvironmentStrings(src, &buf[0], n)
	if err != nil || n == 0 {
		return value
	}
	return windows.UTF16ToString(buf[:n-1])
}

func expandedMachinePath() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()
	path, _, err := k.GetStringValue("Path")
	if err != nil {
		return ""
	}
	return expandEnvironmentStrings(path)
}

// MergeMachinePathIntoEnviron prepends the registry machine Path for child processes.
// Windows services keep a stale process Path after MSI installers update the registry.
func MergeMachinePathIntoEnviron(environ []string) []string {
	machine := strings.TrimSpace(expandedMachinePath())
	if machine == "" {
		return environ
	}
	out := append([]string{}, environ...)
	for i, entry := range out {
		key, val, ok := strings.Cut(entry, "=")
		if !ok || !strings.EqualFold(key, "Path") {
			continue
		}
		val = strings.TrimRight(val, ";")
		if val == "" {
			out[i] = "Path=" + machine
		} else {
			out[i] = "Path=" + machine + ";" + val
		}
		return out
	}
	return append(out, "Path="+machine)
}

// ExpandedMachinePath returns the machine Path from the registry (expanded).
func ExpandedMachinePath() string {
	return expandedMachinePath()
}
