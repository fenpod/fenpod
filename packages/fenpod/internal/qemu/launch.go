package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

var LookPath = exec.LookPath

type LaunchProfile struct {
	QEMUBinary string
	Machine    string
	CPU        string
	AccelArgs  []string
	Firmware   string
}

const KVMWindowsCPU = "host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_vpindex,hv_runtime,hv_time," +
	"hv_synic,hv_stimer,hv_reset,hv_frequencies,hv_tlbflush,hv_ipi"

var kvmWindowsClockArgs = []string{
	"-rtc", "base=localtime,driftfix=slew",
	"-global", "kvm-pit.lost_tick_policy=delay",
}

var DarwinARMFirmwareCandidates = []string{
	"/opt/homebrew/share/qemu/edk2-aarch64-code.fd",
	"/usr/local/share/qemu/edk2-aarch64-code.fd",
}

var LinuxAmd64FirmwareCandidates = []string{
	"/usr/share/OVMF/OVMF_CODE_4M.fd",
	"/usr/share/OVMF/OVMF_CODE.fd",
	"/usr/share/edk2/ovmf/OVMF_CODE_4M.fd",
	"/usr/share/edk2/ovmf/OVMF_CODE.fd",
	"/usr/share/qemu/OVMF.fd",
	"/usr/share/qemu/edk2-x86_64-code.fd",
}

var LinuxARMFirmwareCandidates = []string{
	"/usr/share/AAVMF/AAVMF_CODE_4M.fd",
	"/usr/share/AAVMF/AAVMF_CODE.fd",
	"/usr/share/edk2/aarch64/QEMU_EFI.fd",
	"/usr/share/qemu/edk2-aarch64-code.fd",
}

func firstExisting(paths []string) string {
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func DarwinARM64Profile() LaunchProfile {
	return LaunchProfile{
		QEMUBinary: "qemu-system-aarch64",
		Machine:    "virt,highmem=on",
		CPU:        "host",
		AccelArgs:  []string{"-accel", "hvf"},
		Firmware:   firstExisting(DarwinARMFirmwareCandidates),
	}
}

func LinuxAmd64Profile() LaunchProfile {
	return LaunchProfile{
		QEMUBinary: "qemu-system-x86_64",
		Machine:    "q35,accel=kvm",
		CPU:        KVMWindowsCPU,
		Firmware:   firstExisting(LinuxAmd64FirmwareCandidates),
	}
}

func LinuxARM64Profile() LaunchProfile {
	return LaunchProfile{
		QEMUBinary: "qemu-system-aarch64",
		Machine:    "virt,accel=kvm,highmem=on",
		CPU:        "host",
		Firmware:   firstExisting(LinuxARMFirmwareCandidates),
	}
}

func DetectLaunchProfile() (LaunchProfile, error) {
	return launchProfileFor(runtime.GOOS, runtime.GOARCH)
}

// SupportedHosts says in plain words where Fenpod can run Windows VMs.
const SupportedHosts = "an Apple Silicon Mac, or Linux on x64 or ARM64 with KVM"

// launchProfileFor picks the QEMU profile for a host. Every supported host runs a
// Windows guest of its own architecture with hardware virtualization; there is no
// emulation fallback, which would take hours to install Windows.
func launchProfileFor(osName, arch string) (LaunchProfile, error) {
	switch {
	case osName == "darwin" && arch == "arm64":
		return DarwinARM64Profile(), nil
	case osName == "linux" && arch == "amd64":
		return LinuxAmd64Profile(), nil
	case osName == "linux" && arch == "arm64":
		return LinuxARM64Profile(), nil
	case osName == "darwin" && arch == "amd64":
		return LaunchProfile{}, fmt.Errorf(
			"Intel Macs are not supported: Fenpod needs %s. "+
				"If this is an Apple Silicon Mac, this fenpod is the Intel build running under Rosetta: install the arm64 build",
			SupportedHosts,
		)
	default:
		return LaunchProfile{}, fmt.Errorf("this computer (%s/%s) is not supported: Fenpod needs %s", osName, arch, SupportedHosts)
	}
}

func RequireQEMUPrerequisites(profile LaunchProfile) error {
	if _, err := LookPath(profile.QEMUBinary); err != nil {
		return fmt.Errorf(
			"%s not found on PATH. Install QEMU (Homebrew on macOS; qemu-system-* on Linux).",
			profile.QEMUBinary,
		)
	}
	if profile.Firmware == "" {
		return fmt.Errorf(
			"OVMF/EDK2 firmware not found for this host profile. Install edk2/OVMF (brew install qemu on macOS; `sudo apt install ovmf` on Ubuntu/Debian — modern packages ship OVMF_CODE_4M.fd under /usr/share/OVMF/). Check: ls /usr/share/OVMF/OVMF_CODE*.fd",
		)
	}
	if st, err := os.Stat(profile.Firmware); err != nil || st.IsDir() {
		return fmt.Errorf(
			"OVMF/EDK2 firmware not found for this host profile. Install edk2/OVMF (brew install qemu on macOS; `sudo apt install ovmf` on Ubuntu/Debian — modern packages ship OVMF_CODE_4M.fd under /usr/share/OVMF/). Check: ls /usr/share/OVMF/OVMF_CODE*.fd",
		)
	}
	return nil
}

func isARMVirtProfile(profile LaunchProfile) bool {
	machine := strings.ToLower(strings.TrimSpace(strings.SplitN(profile.Machine, ",", 2)[0]))
	return strings.HasSuffix(profile.QEMUBinary, "aarch64") && machine == "virt"
}

func armVirtDisplayInputArgs() []string {
	args := []string{}
	if env.Truthy("QEMU_ENABLE_VIRTIO_GPU") {
		args = append(args, "-device", "virtio-gpu-pci,id=fenpod-gpu0,edid=on")
	}
	args = append(args,
		"-device", "ramfb",
		"-device", "qemu-xhci,id=usb",
		"-device", "usb-kbd,bus=usb.0",
		"-device", "usb-tablet,bus=usb.0",
	)
	return args
}

func armVirtUSBCdrom(isoPath, driveID, deviceID string, bootindex *int) []string {
	boot := ""
	if bootindex != nil {
		boot = fmt.Sprintf(",bootindex=%d", *bootindex)
	}
	abs, err := filepath.Abs(isoPath)
	if err != nil {
		abs = isoPath
	}
	usbID := deviceID
	if usbID == "" {
		usbID = "fenpod-" + driveID + "-cd"
	}
	return []string{
		"-drive", fmt.Sprintf("file=%s,format=raw,if=none,id=%s,media=cdrom,readonly=on", abs, driveID),
		"-device", fmt.Sprintf("usb-storage,drive=%s,id=%s%s", driveID, usbID, boot),
	}
}

func FirmwareArgv(profile LaunchProfile, vmDir string, installBoot, resetUEFIVars bool) ([]string, error) {
	if installBoot && vmDir != "" && isARMVirtProfile(profile) && profile.Firmware != "" {
		code, varsImg, err := EnsureAArch64PFlash(vmDir, profile.Firmware, resetUEFIVars)
		if err != nil {
			return nil, err
		}
		return AArch64PFlashArgs(code, varsImg), nil
	}
	if vmDir != "" && profile.Firmware != "" && !isARMVirtProfile(profile) {
		varsTemplate := SplitOVMFVarsTemplate(profile.Firmware)
		if varsTemplate != "" {
			code, varsImg, err := EnsureX86PFlash(vmDir, profile.Firmware, varsTemplate, installBoot && resetUEFIVars)
			if err != nil {
				return nil, err
			}
			return AArch64PFlashArgs(code, varsImg), nil
		}
	}
	if profile.Firmware != "" {
		return []string{"-bios", profile.Firmware}, nil
	}
	return nil, nil
}

func usesUSBInstallMedia(profile LaunchProfile, spec CreateVmSpec) bool {
	return isARMVirtProfile(profile) || spec.InstallISORepacked
}

func cdromDriveArgs(isoPath string, index int, deviceID string, bootindex *int) []string {
	boot := ""
	if bootindex != nil {
		boot = fmt.Sprintf(",bootindex=%d", *bootindex)
	}
	return []string{
		"-drive", fmt.Sprintf("file=%s,format=raw,if=none,id=cdrom%d,media=cdrom", isoPath, index),
		"-device", fmt.Sprintf("virtio-scsi-pci,id=scsi%d", index),
		"-device", fmt.Sprintf("scsi-cd,drive=cdrom%d,bus=scsi%d.0,id=%s%s", index, index, deviceID, boot),
	}
}

func qemuUsesDaemonize() bool {
	// Graphical windows cannot be daemonized (GTK/Cocoa need a session).
	if displayIsGraphical() {
		return false
	}
	return runtime.GOOS != "darwin"
}

func coreQEMUArgv(spec CreateVmSpec, diskPath, pidFile string, profile LaunchProfile, diskBootindex *int, installBoot bool, vmDir string, resetUEFIVars bool) ([]string, error) {
	netdev := UserNetdevWithForwards(spec.natRules(), "net0")
	// The drive id stays "system" so query-blockstats / stall detection work on every
	// boot (install boot with a bootindex, later boots without one on amd64).
	diskArgs := systemDiskArgs(diskPath, diskBootindex, diskTuningFromEnv(DiskTuning{}, nil))
	argv := []string{
		profile.QEMUBinary,
	}
	argv = append(argv, profile.AccelArgs...)
	argv = append(argv,
		"-machine", profile.Machine,
		"-cpu", profile.CPU,
		"-m", fmt.Sprintf("%d", spec.memoryMB()),
		"-smp", fmt.Sprintf("%d,sockets=1,cores=%d,threads=1", spec.cpus(), spec.cpus()),
	)
	argv = append(argv, diskArgs...)
	argv = append(argv,
		"-netdev", netdev,
		"-device", "virtio-net-pci,netdev=net0",
		"-pidfile", pidFile,
	)
	if vmDir != "" {
		argv = append(argv, qmpMonitorArgs(vmDir)...)
		argv = append(argv, firmwareSerialArgs(vmDir)...)
	}
	// pvpanic-pci: all PCI machines (virt + q35). Guest GUEST_PANICKED → wait-guest.
	argv = append(argv, "-device", "pvpanic-pci")
	if isARMVirtProfile(profile) {
		argv = append(argv, armVirtDisplayInputArgs()...)
	} else {
		if strings.Contains(profile.Machine, "accel=kvm") {
			argv = append(argv, kvmWindowsClockArgs...)
		}
		argv = append(argv, "-device", "qemu-xhci,id=usb", "-device", "usb-tablet,bus=usb.0")
	}
	argv = append(argv, DisplayArgv()...)
	if qemuUsesDaemonize() {
		argv = append(argv, "-daemonize")
	}
	fw, err := FirmwareArgv(profile, vmDir, installBoot, resetUEFIVars)
	if err != nil {
		return nil, err
	}
	argv = append(argv, fw...)
	return argv, nil
}

func BuildQEMUArgv(spec CreateVmSpec, diskPath, pidFile string, profile *LaunchProfile) ([]string, error) {
	prof := LaunchProfile{}
	if profile != nil {
		prof = *profile
	} else {
		detected, err := DetectLaunchProfile()
		if err != nil {
			return nil, err
		}
		prof = detected
	}
	if err := RequireQEMUPrerequisites(prof); err != nil {
		return nil, err
	}
	// Media first, disk second. An empty virtio disk as bootindex=1 hangs EDK2 on
	// "Start boot option" (BDS waits on the blank disk and never falls through).
	// The repacked ISO has no "press any key", so the first Windows reboot would
	// restart Setup unless the host un-boots the media (see installRebootActionArgs).
	diskBoot := 2
	vmDir := filepath.Dir(diskPath)
	argv, err := coreQEMUArgv(spec, diskPath, pidFile, prof, &diskBoot, true, vmDir, true)
	if err != nil {
		return nil, err
	}
	argv = append(argv, installRebootActionArgs()...)
	mediaBoot := 1
	if usesUSBInstallMedia(prof, spec) {
		if !spec.InstallISORepacked {
			return nil, fmt.Errorf(
				"QEMU Windows install requires a repacked install ISO. Run `fenpod create-vm` on this host (xorriso + virtio-win; repack may take several minutes).",
			)
		}
		if err := EnsureISONotHostMounted(spec.WindowsISO); err != nil {
			return nil, err
		}
		argv = append(argv, armVirtUSBCdrom(spec.WindowsISO, installDriveID, installDeviceID, &mediaBoot)...)
		return argv, nil
	}
	if st, err := os.Stat(spec.WindowsISO); err == nil && !st.IsDir() {
		argv = append(argv, cdromDriveArgs(spec.WindowsISO, 0, installDeviceID, &mediaBoot)...)
	}
	return argv, nil
}

func BuildQEMUBootArgv(spec CreateVmSpec, diskPath, pidFile string, profile *LaunchProfile) ([]string, error) {
	prof := LaunchProfile{}
	if profile != nil {
		prof = *profile
	} else {
		detected, err := DetectLaunchProfile()
		if err != nil {
			return nil, err
		}
		prof = detected
	}
	if err := RequireQEMUPrerequisites(prof); err != nil {
		return nil, err
	}
	var diskBoot *int
	if isARMVirtProfile(prof) {
		n := 1
		diskBoot = &n
	}
	vmDir := filepath.Dir(diskPath)
	argv, err := coreQEMUArgv(spec, diskPath, pidFile, prof, diskBoot, false, vmDir, false)
	if err != nil {
		return nil, err
	}
	if setupContinueNeedsInstallMedia(prof, spec, vmDir) {
		// No bootindex: readable as a drive letter, never a boot option.
		argv = append(argv, armVirtUSBCdrom(spec.WindowsISO, installDriveID, installDeviceID, nil)...)
	}
	return argv, nil
}

// setupContinueNeedsInstallMedia is true when a disk-only restart lands before the guest
// agent was ever ready: specialize / first logon still stage C:\Provisioning from the
// install USB. Only on ARM virt, where the disk has bootindex=1 so EDK2 drops the USB
// from BootOrder.
func setupContinueNeedsInstallMedia(prof LaunchProfile, spec CreateVmSpec, vmDir string) bool {
	if !isARMVirtProfile(prof) || !spec.InstallISORepacked || spec.WindowsISO == "" {
		return false
	}
	if st, err := os.Stat(GuestInstalledMarkerPath(vmDir)); err == nil && !st.IsDir() {
		return false
	}
	st, err := os.Stat(spec.WindowsISO)
	return err == nil && !st.IsDir()
}

func MonitorSocketPath(vmDir string) string {
	return filepath.Join(vmDir, "qemu-monitor.sock")
}

func ControlSocketPath(vmDir string) string {
	return filepath.Join(vmDir, "qemu-control.sock")
}

// CommandSocketPath is for short-lived QMP (query-*, eject, screendump, input).
// Prefer control so the monitor socket can host the long-lived event listener.
// Do not dial-probe here: a bare connect/close can upset QEMU's QMP chardev.
// Stale control socks are removed by StopVM / StartExistingVM instead.
func CommandSocketPath(vmDir string) string {
	ctl := ControlSocketPath(vmDir)
	if st, err := os.Stat(ctl); err == nil && !st.IsDir() {
		return ctl
	}
	return MonitorSocketPath(vmDir)
}

// EventSocketPath is reserved for the long-lived QMP event listener (install wait).
func EventSocketPath(vmDir string) string {
	return MonitorSocketPath(vmDir)
}

// qmpMonitorArgs matches Python: monitor for events, control for on-demand commands.
func qmpMonitorArgs(vmDir string) []string {
	mon := MonitorSocketPath(vmDir)
	ctl := ControlSocketPath(vmDir)
	return []string{
		"-chardev", fmt.Sprintf("socket,id=fenpodmon,path=%s,server=on,wait=off", mon),
		"-mon", "chardev=fenpodmon,mode=control",
		"-chardev", fmt.Sprintf("socket,id=fenpodctl,path=%s,server=on,wait=off", ctl),
		"-mon", "chardev=fenpodctl,mode=control",
	}
}
