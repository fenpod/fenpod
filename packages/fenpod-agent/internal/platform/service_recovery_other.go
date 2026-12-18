//go:build !windows

package platform

func ConfigureAgentServiceRecovery(_ string) error { return nil }
