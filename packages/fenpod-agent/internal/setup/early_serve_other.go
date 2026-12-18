//go:build !windows

package setup

func earlyServeAlive(_ string) bool { return false }
