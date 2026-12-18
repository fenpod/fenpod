package repack

import (
	"path/filepath"
	"runtime"
	"strings"
)

const (
	AutounattendRoot       = "Autounattend.xml"
	EFINopromptRel         = "efi/microsoft/boot/efisys_noprompt.bin"
	EFIEfisysRel           = "efi/microsoft/boot/efisys.bin"
	EtfsbootRel            = "boot/etfsboot.com"
	VirtioGuestDirName     = "fenpod-qemu-virtio-guest"
	StageCmdFilename       = "fenpod-stage.cmd"
	StagePs1Filename       = "Stage-FenpodProvisioning.ps1"
	MinRepackedISOBytes    = 1024 * 1024
	MinimalFingerprintSalt = "attended-minimal-v3"
)

// VirtioWinArchDir returns the virtio-win.iso arch folder (ARM64 or amd64).
func VirtioWinArchDir() string {
	m := strings.ToLower(runtime.GOARCH)
	if m == "arm64" {
		return "ARM64"
	}
	return "amd64"
}

// CacheBasename is fenpod-{arch}-install (unattended).
func CacheBasename() string {
	return "fenpod-" + strings.ToLower(VirtioWinArchDir()) + "-install"
}

// CacheBasenameAttended is fenpod-{arch}-install-attended.
func CacheBasenameAttended() string {
	return CacheBasename() + "-attended"
}

// ViostorInfRel is viostor/w11/<arch>/viostor.inf.
func ViostorInfRel() string {
	return filepath.Join("viostor", "w11", VirtioWinArchDir(), "viostor.inf")
}

// IsRepackedInstallISOPath reports fenpod-{arm64|amd64}-install*.iso cache names.
func IsRepackedInstallISOPath(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if !strings.HasSuffix(name, ".iso") {
		return false
	}
	return strings.HasPrefix(name, "fenpod-arm64-install") ||
		strings.HasPrefix(name, "fenpod-amd64-install")
}

// CachePath returns the fingerprint-keyed cache ISO path.
func CachePath(cacheDir, fingerprint string, attendedMinimal bool) string {
	base := CacheBasename()
	if attendedMinimal {
		base = CacheBasenameAttended()
	}
	return filepath.Join(cacheDir, base+"-"+fingerprint+".iso")
}

// MetaPath is {iso}.iso.meta.json (path.suffix + ".meta.json" in Python).
func MetaPath(isoPath string) string {
	return isoPath + ".meta.json"
}

// VolumeID is FENPOD_ARM64 / FENPOD_AMD64.
func VolumeID() string {
	return "FENPOD_" + strings.ToUpper(VirtioWinArchDir())
}
