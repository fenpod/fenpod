//go:build linux

package qemu

import "os"

func hostMemoryMB() int {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	return parseMeminfoTotalMB(string(raw))
}
