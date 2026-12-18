//go:build !linux && !darwin

package qemu

func hostMemoryMB() int { return 0 }
