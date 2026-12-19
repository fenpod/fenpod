// Package installcache is the Community side of saved Windows installs: it works
// out what identifies an install and asks the registered store (ext.InstalledDiskCache)
// to reuse or keep one. With no store registered every function is a no-op and
// Windows Setup runs as usual.
package installcache

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
)

// Test seams.
var (
	readMetadata  = repack.ReadMetadata
	readRecord    = repack.ReadVMInstallRecord
	ownAgentToken = vmAgentToken
	detectProfile = qemu.DetectLaunchProfile
	loadSpec      = qemu.LoadCreateVmSpec
)

// Store returns the registered store, or nil when there is none or it is switched
// off with FENPOD_INSTALLED_DISK_CACHE=0.
func Store() ext.InstalledDiskCache {
	if !env.InstalledDiskCacheEnabled() {
		return nil
	}
	return ext.GetInstalledDiskCache()
}

// RequestFor describes the install spec would produce in vmDir. ok is false when
// the install cannot be identified safely: an attended install, install media
// Fenpod did not prepare, or media without a built-in agent token.
func RequestFor(spec qemu.CreateVmSpec, vmDir string) (ext.InstalledDiskRequest, bool) {
	if strings.TrimSpace(vmDir) == "" || strings.TrimSpace(spec.VMName) == "" {
		return ext.InstalledDiskRequest{}, false
	}
	if spec.AttendedInstall || !spec.InstallISORepacked || strings.TrimSpace(spec.WindowsISO) == "" {
		return ext.InstalledDiskRequest{}, false
	}
	meta, err := readMetadata(spec.WindowsISO)
	if err != nil || meta.Fingerprint == "" || meta.AttendedMinimal {
		return ext.InstalledDiskRequest{}, false
	}
	// Without the token built into the media, a restored guest's agent could not
	// be reached: the host would not know its token.
	if !meta.ProvisioningEmbedded || strings.TrimSpace(meta.AgentToken) == "" {
		return ext.InstalledDiskRequest{}, false
	}
	// The sidecar is shared by every VM built from the same media, and another
	// build may have rewritten it with its own token. Use what was recorded for
	// THIS VM when it was created, and refuse when that does not match the ISO's
	// fingerprint or the VM's own agent token: never save or restore under
	// another VM's token.
	rec, err := readRecord(vmDir)
	if err != nil || rec.Fingerprint == "" || rec.AgentToken == "" || rec.Fingerprint != meta.Fingerprint {
		return ext.InstalledDiskRequest{}, false
	}
	if own := ownAgentToken(vmDir); own != "" && own != rec.AgentToken {
		return ext.InstalledDiskRequest{}, false
	}
	prof, err := detectProfile()
	if err != nil {
		return ext.InstalledDiskRequest{}, false
	}
	return ext.InstalledDiskRequest{
		VMName:             spec.VMName,
		VMDir:              vmDir,
		DiskPath:           qemu.DiskPath(vmDir, spec.VMName),
		InstallISO:         spec.WindowsISO,
		InstallFingerprint: rec.Fingerprint,
		AgentToken:         rec.AgentToken,
		DiskGB:             spec.EffectiveDiskGB(),
		Arch:               guestArch(prof),
		Firmware:           prof.Firmware,
	}, true
}

// RequestForVMDir is RequestFor for an existing VM, from its launch-spec.json.
func RequestForVMDir(vmDir string) (ext.InstalledDiskRequest, bool) {
	spec, err := loadSpec(vmDir)
	if err != nil {
		return ext.InstalledDiskRequest{}, false
	}
	return RequestFor(spec, vmDir)
}

// vmAgentToken is the token the host uses for the VM in vmDir ("" when none yet).
func vmAgentToken(vmDir string) string {
	if tok := strings.TrimSpace(env.AgentToken()); tok != "" {
		return tok
	}
	raw, err := os.ReadFile(filepath.Join(vmDir, ".fenpod", "agent-token.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// guestArch is the architecture of the Windows guest this host runs.
func guestArch(prof qemu.LaunchProfile) string {
	if strings.HasSuffix(prof.QEMUBinary, "aarch64") {
		return "arm64"
	}
	if strings.HasSuffix(prof.QEMUBinary, "x86_64") {
		return "amd64"
	}
	return runtime.GOARCH
}
