//go:build !windows

package setup

// currentTickMs is unavailable off Windows; 0 disables tick-based reboot detect.
func currentTickMs() uint64 { return 0 }
