package qemu

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// LoadCreateVmSpec reads launch-spec.json written by create-vm.
func LoadCreateVmSpec(vmDir string) (CreateVmSpec, error) {
	raw, err := os.ReadFile(LaunchSpecPath(vmDir))
	if err != nil {
		return CreateVmSpec{}, fmt.Errorf("launch-spec.json missing in %s (run create-vm first): %w", vmDir, err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return CreateVmSpec{}, fmt.Errorf("parse launch-spec.json: %w", err)
	}
	spec := CreateVmSpec{
		VMName:          strMap(data, "vm_name"),
		WindowsISO:      strMap(data, "windows_iso"),
		VMUser:          strMap(data, "vm_user"),
		VMPassword:      strMap(data, "vm_password"),
		VMHostname:      strMap(data, "vm_hostname"),
		RepoRoot:        strMap(data, "repo_root"),
		MemoryMB:        intMap(data, "memory_mb"),
		CPUs:            intMap(data, "cpus"),
		DiskGB:          intMap(data, "disk_gb"),
		ImageIndex:      intMap(data, "image_index"),
		ProvisioningISO: strMap(data, "provisioning_iso"),
	}
	if v, ok := data["install_iso_repacked"].(bool); ok {
		spec.InstallISORepacked = v
	}
	if v, ok := data["provisioning_embedded_in_install_iso"].(bool); ok {
		spec.ProvisioningEmbeddedInInstallISO = v
	}
	if v, ok := data["attended_install"].(bool); ok {
		spec.AttendedInstall = v
	}
	if v, ok := data["attach_provisioning_after_start"].(bool); ok {
		spec.AttachProvisioningAfterStart = v
	}
	if rawRules, ok := data["nat_rules"].([]any); ok {
		for _, item := range rawRules {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			spec.NATRules = append(spec.NATRules, project.NatRule{
				Name:      strMap(m, "name"),
				HostPort:  intMap(m, "host_port"),
				GuestPort: intMap(m, "guest_port"),
				Protocol:  strMap(m, "protocol"),
			})
		}
	}
	if spec.VMName == "" {
		return CreateVmSpec{}, fmt.Errorf("launch-spec.json missing vm_name")
	}
	return spec, nil
}

func strMap(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func intMap(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

// RelaunchInstallVM stops QEMU and starts it again with the install argv (disk first,
// install media second, install reboot pause). Used when EDK2 is stuck on
// "Start boot option" before Windows has been written to the disk.
func RelaunchInstallVM(vmName string) error {
	vmDir, err := VMDir(vmName)
	if err != nil {
		return err
	}
	spec, err := LoadCreateVmSpec(vmDir)
	if err != nil {
		return err
	}
	if err := StopVM(vmName, true); err != nil {
		return err
	}
	_ = os.Remove(MonitorSocketPath(vmDir))
	_ = os.Remove(ControlSocketPath(vmDir))
	disk := DiskPath(vmDir, vmName)
	pidFile := PidFilePath(vmDir)
	argv, err := BuildQEMUArgv(spec, disk, pidFile, nil)
	if err != nil {
		return err
	}
	if err := SpawnQEMU(argv, pidFile, 0); err != nil {
		return err
	}
	_, state, err := InspectVM(vmName)
	if err != nil {
		return err
	}
	if state != VMRunning {
		return fmt.Errorf("install relaunch started but VM state is %s", state)
	}
	return nil
}

// StartExistingVM boots an installed disk using BuildQEMUBootArgv + SpawnQEMU.
func StartExistingVM(vmName string) (vmDir string, err error) {
	vmDir, state, err := InspectVM(vmName)
	if err != nil {
		return "", err
	}
	switch state {
	case VMRunning:
		return vmDir, nil
	case VMAbsent:
		return vmDir, fmt.Errorf("VM %q has no disk at %s — run fenpod create-vm install first (Go automate will not from-scratch destroy)", vmName, DiskPath(vmDir, vmName))
	}
	spec, err := LoadCreateVmSpec(vmDir)
	if err != nil {
		return vmDir, err
	}
	// Drop stale QMP sockets so CommandSocketPath does not prefer a dead control sock.
	_ = os.Remove(MonitorSocketPath(vmDir))
	_ = os.Remove(ControlSocketPath(vmDir))
	disk := DiskPath(vmDir, vmName)
	pidFile := PidFilePath(vmDir)
	argv, err := BuildQEMUBootArgv(spec, disk, pidFile, nil)
	if err != nil {
		return vmDir, err
	}
	if err := SpawnQEMU(argv, pidFile, 0); err != nil {
		return vmDir, err
	}
	_, state2, err := InspectVM(vmName)
	if err != nil {
		return vmDir, err
	}
	if state2 != VMRunning {
		return vmDir, fmt.Errorf("QEMU started but VM state is %s (pidfile=%s)", state2, pidFile)
	}
	return vmDir, nil
}
