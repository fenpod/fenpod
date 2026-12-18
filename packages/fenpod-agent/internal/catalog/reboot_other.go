//go:build !windows

package catalog

func pendingReboot() bool { return false }
