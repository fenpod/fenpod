package qemu

import "github.com/fenpod/fenpod/packages/fenpod/internal/project"

type CreateVmSpec struct {
	VMName                           string
	WindowsISO                       string
	SourceWindowsISO                 string
	ImageIndex                       int
	VMUser                           string
	VMPassword                       string
	VMHostname                       string
	RepoRoot                         string
	MemoryMB                         int
	CPUs                             int
	DiskGB                           int
	NATRules                         []project.NatRule
	ProvisioningISO                  string
	AutounattendPath                 string
	AttachProvisioningAfterStart     bool
	InstallISORepacked               bool
	ProvisioningEmbeddedInInstallISO bool
	AttendedInstall                  bool
}

// EffectiveDiskGB is the disk size the VM gets (the default when none is set).
func (s CreateVmSpec) EffectiveDiskGB() int { return s.diskGB() }

func (s CreateVmSpec) diskGB() int {
	if s.DiskGB > 0 {
		return s.DiskGB
	}
	return 64
}

func (s CreateVmSpec) natRules() []project.NatRule {
	if len(s.NATRules) > 0 {
		return s.NATRules
	}
	return project.StandardNATRules()
}

func (s CreateVmSpec) memoryMB() int {
	if s.MemoryMB > 0 {
		return s.MemoryMB
	}
	return 4096
}

func (s CreateVmSpec) cpus() int {
	if s.CPUs > 0 {
		return s.CPUs
	}
	return 4
}
