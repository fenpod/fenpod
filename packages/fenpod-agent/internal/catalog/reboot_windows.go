//go:build windows

package catalog

import (
	"golang.org/x/sys/windows/registry"
)

func pendingReboot() bool {
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update`, registry.QUERY_VALUE); err == nil {
		val, _, err := key.GetIntegerValue("RebootRequired")
		key.Close()
		if err == nil && val == 1 {
			return true
		}
	}
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`, registry.QUERY_VALUE); err == nil {
		key.Close()
		return true
	}
	return false
}
