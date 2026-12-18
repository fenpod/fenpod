//go:build darwin

package qemu

import "os/exec"

func hostMemoryMB() int {
	out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0
	}
	return parseSysctlMemsizeMB(string(out))
}
