package state

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func BuildRuntimePlanAttachment(doc map[string]any) map[string]any {
	rt := map[string]any{}
	if raw, ok := doc["runtime"].(map[string]any); ok {
		rt = raw
	}
	hypervisor := strField(rt["hypervisor"])
	if hypervisor == "" {
		hypervisor = "qemu"
	}
	out := map[string]any{"hypervisor": hypervisor}
	if hypervisor != "qemu" {
		out["note"] = "Only QEMU is supported"
		return out
	}
	_, aarch := exec.LookPath("qemu-system-aarch64")
	_, x86 := exec.LookPath("qemu-system-x86_64")
	out["qemu_on_path"] = aarch == nil || x86 == nil

	vmName := strings.TrimSpace(strField(rt["vm_name"]))
	if vmName != "" {
		out["vm_name"] = vmName
		out["vm_name_source"] = "state"
	} else {
		vmName = env.DefaultVMName()
		out["vm_name"] = vmName
		out["vm_name_source"] = "default_vm_name"
	}

	home, err := os.UserHomeDir()
	if err != nil {
		out["vm_state"] = nil
		out["error"] = err.Error()
		return out
	}
	disk := filepath.Join(home, ".fenpod", "qemu", vmName, vmName+".qcow2")
	if _, err := os.Stat(disk); err != nil {
		out["vm_state"] = "absent"
		return out
	}
	pidFile := filepath.Join(home, ".fenpod", "qemu", vmName, "qemu.pid")
	if _, err := os.Stat(pidFile); err != nil {
		out["vm_state"] = "poweroff"
		return out
	}
	out["vm_state"] = "running"
	return out
}

func strField(v any) string {
	s, _ := v.(string)
	return s
}
