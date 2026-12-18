package qemu

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Sizing is the processor count and memory of a VM.
type Sizing struct {
	CPUs     int
	MemoryMB int
}

// DefaultSizing is used when a project names no resource profile.
var DefaultSizing = Sizing{CPUs: 4, MemoryMB: 4096}

// profileSizing maps runtime.resource_profile of a state file to a target size.
// The target is reduced to what the host can give (see ResolveSizing).
var profileSizing = map[string]Sizing{
	"small":  {CPUs: 2, MemoryMB: 4096},
	"medium": {CPUs: 4, MemoryMB: 8192},
	"large":  {CPUs: 8, MemoryMB: 16384},
}

const (
	minVMMemoryMB = 2048
	// floorMemoryMB is the size every profile gets even on a small host: Windows 11
	// does not install with less.
	floorMemoryMB = 4096
)

// SizingInputs are the facts ResolveSizing decides from (injectable for tests).
type SizingInputs struct {
	Profile      string // small | medium | large | ""
	HostCPUs     int
	HostMemoryMB int // 0 = unknown
	Getenv       func(string) string
}

// ResolveSizing returns the VM size and a one-line explanation.
//
// Order: FENPOD_VM_CPUS / FENPOD_VM_MEMORY_MB (taken as given), else the profile
// reduced to the host (never more processors than the host has, never more than
// half of its memory, never less than 4 GB), else DefaultSizing.
func ResolveSizing(in SizingInputs) (Sizing, string, error) {
	getenv := in.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	profile := strings.ToLower(strings.TrimSpace(in.Profile))
	size := DefaultSizing
	why := "default size"
	if profile != "" {
		target, ok := profileSizing[profile]
		if !ok {
			return Sizing{}, "", fmt.Errorf("unknown resource profile %q (use small, medium or large)", in.Profile)
		}
		size = target
		why = "resource profile " + profile
		if in.HostCPUs > 0 && size.CPUs > in.HostCPUs {
			size.CPUs = in.HostCPUs
			why += fmt.Sprintf(", processors limited to the host's %d", in.HostCPUs)
		}
		if in.HostMemoryMB > 0 {
			limit := in.HostMemoryMB / 2 / 1024 * 1024 // half the host, whole GB
			if limit < floorMemoryMB {
				limit = floorMemoryMB
			}
			if size.MemoryMB > limit {
				size.MemoryMB = limit
				why += fmt.Sprintf(", memory limited to %d MB (half of the host)", limit)
			}
		}
	}
	if raw := strings.TrimSpace(getenv("FENPOD_VM_CPUS")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 256 {
			return Sizing{}, "", fmt.Errorf("FENPOD_VM_CPUS=%q: expected a number from 1 to 256", raw)
		}
		size.CPUs = n
		why = "FENPOD_VM_CPUS / FENPOD_VM_MEMORY_MB"
	}
	if raw := strings.TrimSpace(getenv("FENPOD_VM_MEMORY_MB")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < minVMMemoryMB {
			return Sizing{}, "", fmt.Errorf("FENPOD_VM_MEMORY_MB=%q: expected a number of at least %d", raw, minVMMemoryMB)
		}
		size.MemoryMB = n
		why = "FENPOD_VM_CPUS / FENPOD_VM_MEMORY_MB"
	}
	return size, why, nil
}

// HostSizingInputs fills in this machine's processor count and memory.
func HostSizingInputs(profile string) SizingInputs {
	return SizingInputs{Profile: profile, HostCPUs: runtime.NumCPU(), HostMemoryMB: hostMemoryMB()}
}

// parseMeminfoTotalMB reads "MemTotal:  65536000 kB" from /proc/meminfo content.
func parseMeminfoTotalMB(meminfo string) int {
	for _, line := range strings.Split(meminfo, "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0
		}
		return int(kb / 1024)
	}
	return 0
}

// parseSysctlMemsizeMB reads the output of `sysctl -n hw.memsize` (bytes).
func parseSysctlMemsizeMB(out string) int {
	n, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return int(n / (1024 * 1024))
}
