package qemu

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// WriteLaunchSpec persists launch-spec.json for start/resume.
func WriteLaunchSpec(vmDir string, spec CreateVmSpec) error {
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return err
	}
	if len(spec.NATRules) == 0 {
		spec.NATRules = project.StandardNATRules()
	}
	if spec.VMUser == "" {
		spec.VMUser = env.DefaultVMUser()
	}
	if spec.VMPassword == "" {
		spec.VMPassword = env.DefaultVMPassword()
	}
	if spec.VMHostname == "" {
		spec.VMHostname = env.DefaultVMHostname()
	}
	payload := map[string]any{
		"vm_name":                              spec.VMName,
		"windows_iso":                          spec.WindowsISO,
		"source_windows_iso":                   nilOr(spec.SourceWindowsISO),
		"image_index":                          spec.ImageIndex,
		"vm_user":                              spec.VMUser,
		"vm_password":                          spec.VMPassword,
		"vm_hostname":                          spec.VMHostname,
		"repo_root":                            spec.RepoRoot,
		"memory_mb":                            spec.memoryMB(),
		"cpus":                                 spec.cpus(),
		"disk_gb":                              spec.diskGB(),
		"autounattend_path":                    nilOr(spec.AutounattendPath),
		"provisioning_iso":                     nilOr(spec.ProvisioningISO),
		"nat_rules":                            natRulesJSON(spec.natRules()),
		"attach_provisioning_after_start":      spec.AttachProvisioningAfterStart,
		"install_iso_repacked":                 spec.InstallISORepacked,
		"provisioning_embedded_in_install_iso": spec.ProvisioningEmbeddedInInstallISO,
		"attended_install":                     spec.AttendedInstall,
	}
	if spec.ImageIndex == 0 {
		payload["image_index"] = 1
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(vmDir, "launch-spec.json"), append(raw, '\n'), 0o644)
}

func nilOr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func natRulesJSON(rules []project.NatRule) []map[string]any {
	out := make([]map[string]any, 0, len(rules))
	for _, r := range rules {
		proto := r.Protocol
		if proto == "" {
			proto = "tcp"
		}
		out = append(out, map[string]any{
			"name":       r.Name,
			"host_port":  r.HostPort,
			"guest_port": r.GuestPort,
			"protocol":   proto,
		})
	}
	return out
}

// ValidateCreateSpec checks required fields before disk create / QEMU launch.
func ValidateCreateSpec(spec CreateVmSpec) error {
	if spec.VMName == "" {
		return fmt.Errorf("vm_name required")
	}
	if spec.WindowsISO == "" {
		return fmt.Errorf("windows_iso required")
	}
	if st, err := os.Stat(spec.WindowsISO); err != nil || st.IsDir() {
		return fmt.Errorf("windows_iso missing: %s", spec.WindowsISO)
	}
	if !spec.InstallISORepacked {
		return fmt.Errorf(
			"install_iso_repacked required: pass a pre-repacked ISO with --install-iso-repacked, " +
				"or run `fenpod image repack --source-iso … --unattend …` / `create-vm --unattend …` first",
		)
	}
	return nil
}
