package qemu

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fakeLookPath(t *testing.T) {
	t.Helper()
	orig := LookPath
	LookPath = func(name string) (string, error) {
		if strings.Contains(name, "qemu") {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { LookPath = orig })
}

func writeFirmware(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte{0}, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildQEMUArgvDarwinProfile(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "edk2.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, bytesRepeat(2048), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-aarch64",
		Machine:    "virt,highmem=on",
		CPU:        "host",
		AccelArgs:  []string{"-accel", "hvf"},
		Firmware:   fw,
	}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h.local", RepoRoot: dir, MemoryMB: 4096, CPUs: 2, InstallISORepacked: true,
	}
	argv, err := BuildQEMUArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(argv, " ")
	if !contains(argv, "-accel") || !contains(argv, "hvf") {
		t.Fatalf("%v", argv)
	}
	if !strings.Contains(argv[0], "qemu-system-aarch64") {
		t.Fatalf("%s", argv[0])
	}
	if !strings.Contains(joined, iso) && !stringsContainsAbs(argv, iso) {
		t.Fatalf("missing iso in %v", argv)
	}
	if !anyContains(argv, "usb-storage,drive=install,id=fenpod-install-cd,bootindex=1") {
		t.Fatalf("empty-disk install must boot media first (EDK2 hangs on blank virtio bootindex=1), argv=%v", argv)
	}
	if !anyContains(argv, "virtio-blk-pci,drive=system,bootindex=2") {
		t.Fatalf("empty disk must be bootindex 2, argv=%v", argv)
	}
	if !argvHasPair(argv, "-action", "reboot=shutdown,shutdown=pause,panic=pause") {
		t.Fatalf("install launch must pause on guest reboot for media handoff, argv=%v", argv)
	}
	if !contains(argv, "pvpanic-pci") {
		t.Fatalf("want pvpanic-pci on ARM virt: %v", argv)
	}
	if !argvHasPair(argv, "-serial", "chardev:fenpodserial") || !anyContains(argv, "firmware-serial.log") {
		t.Fatalf("missing firmware serial log, argv=%v", argv)
	}
	if !contains(argv, "ramfb") {
		t.Fatalf("missing ramfb %v", argv)
	}
	if anyContains(argv, "virtio-gpu-pci") {
		t.Fatal("unexpected virtio-gpu")
	}
	if anyContains(argv, "order=cd") {
		t.Fatal("unexpected order=cd")
	}
}

func TestBuildQEMUArgvOptionalVirtioGPU(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("darwin arm64 profile detection")
	}
	t.Setenv("FENPOD_QEMU_ENABLE_VIRTIO_GPU", "1")
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "edk2.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, bytesRepeat(2048), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-aarch64",
		Machine:    "virt,highmem=on",
		CPU:        "host",
		AccelArgs:  []string{"-accel", "hvf"},
		Firmware:   fw,
	}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h.local", RepoRoot: dir, MemoryMB: 4096, CPUs: 2, InstallISORepacked: true,
	}
	argv, err := BuildQEMUArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if !anyContains(argv, "virtio-gpu-pci") {
		t.Fatalf("%v", argv)
	}
}

func TestDetectLaunchProfileDarwinARM64(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("darwin arm64")
	}
	prof, err := DetectLaunchProfile()
	if err != nil {
		t.Fatal(err)
	}
	if prof.QEMUBinary != "qemu-system-aarch64" {
		t.Fatalf("%s", prof.QEMUBinary)
	}
	if len(prof.AccelArgs) != 2 || prof.AccelArgs[0] != "-accel" || prof.AccelArgs[1] != "hvf" {
		t.Fatalf("%v", prof.AccelArgs)
	}
}

func TestBuildQEMUArgvLinuxAmd64Profile(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "OVMF_CODE.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-x86_64",
		Machine:    "q35,accel=kvm",
		CPU:        "host",
		Firmware:   fw,
	}
	spec := CreateVmSpec{
		VMName: "linux-vm", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h", RepoRoot: dir,
	}
	argv, err := BuildQEMUArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if argv[0] != "qemu-system-x86_64" {
		t.Fatalf("%s", argv[0])
	}
	if !contains(argv, "q35,accel=kvm") {
		t.Fatalf("%v", argv)
	}
	if !anyContains(argv, "hostfwd=tcp::18080-:8080") {
		t.Fatalf("%v", argv)
	}
	if !anyContains(argv, "scsi-cd") {
		t.Fatalf("%v", argv)
	}
	if !anyContains(argv, "win.iso") {
		t.Fatalf("%v", argv)
	}
	if anyContains(argv, "order=cd") {
		t.Fatalf("UEFI boot must use bootindex only, not legacy -boot order: %v", argv)
	}
	if !anyContains(argv, "virtio-blk-pci,drive=system,bootindex=2") || !anyContains(argv, "scsi-cd,drive=cdrom0,bus=scsi0.0,id=fenpod-install-cd,bootindex=1") {
		t.Fatalf("want install CD bootindex 1 and disk bootindex 2: %v", argv)
	}
	if !argvHasPair(argv, "-action", "reboot=shutdown,shutdown=pause,panic=pause") {
		t.Fatalf("%v", argv)
	}
	if !contains(argv, "pvpanic-pci") {
		t.Fatalf("want pvpanic-pci on q35: %v", argv)
	}
	if !argvHasPair(argv, "-rtc", "base=localtime,driftfix=slew") {
		t.Fatalf("KVM x86 Windows clock args missing: %v", argv)
	}
}

func TestBuildQEMUArgvInstallHandoffDisabled(t *testing.T) {
	t.Setenv("FENPOD_QEMU_INSTALL_HANDOFF", "0")
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "edk2.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, bytesRepeat(2048), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{QEMUBinary: "qemu-system-aarch64", Machine: "virt,accel=kvm,highmem=on", CPU: "host", Firmware: fw}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h", RepoRoot: dir, InstallISORepacked: true,
	}
	argv, err := BuildQEMUArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if contains(argv, "-action") {
		t.Fatalf("FENPOD_QEMU_INSTALL_HANDOFF=0 must not add -action: %v", argv)
	}
	if anyContains(argv, "-rtc") || anyContains(argv, "hv_") {
		t.Fatalf("ARM KVM must not get x86 Windows clock/Hyper-V args: %v", argv)
	}
}

func TestBuildQEMUBootArgvNoInstallMedia(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "fw.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-aarch64",
		Machine:    "virt",
		CPU:        "host",
		Firmware:   fw,
	}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h", RepoRoot: dir,
	}
	argv, err := BuildQEMUBootArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if anyContains(argv, "scsi-cd") || anyContains(argv, "if=floppy") {
		t.Fatalf("%v", argv)
	}
	if contains(argv, "-action") {
		t.Fatalf("installed-disk boot must use normal reboot handling: %v", argv)
	}
	// ARM virt boot uses bootindex=1 → id=system.
	if !anyContains(argv, "id=system") {
		t.Fatalf("boot argv must keep drive id=system for blockstats: %v", argv)
	}
}

func TestBuildQEMUBootArgvLinuxAmd64KeepsSystemDriveID(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "OVMF.fd")
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-x86_64",
		Machine:    "q35,accel=kvm",
		CPU:        "host",
		Firmware:   fw,
	}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: filepath.Join(dir, "missing.iso"), ImageIndex: 1,
		VMUser: "u", VMPassword: "p", VMHostname: "h", RepoRoot: dir,
	}
	argv, err := BuildQEMUBootArgv(spec, filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if !anyContains(argv, "if=none,file=") || !anyContains(argv, "id=system") {
		t.Fatalf("Linux amd64 disk-only boot must use id=system (no bootindex): %v", argv)
	}
	if anyContains(argv, "if=virtio,file=") {
		t.Fatalf("anonymous if=virtio breaks query-blockstats: %v", argv)
	}
}

func TestBuildQEMUBootArgvSetupContinueAttachesNonBootableMedia(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "fw.fd")
	iso := filepath.Join(dir, "win.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{QEMUBinary: "qemu-system-aarch64", Machine: "virt,highmem=on", CPU: "host", Firmware: fw}
	spec := CreateVmSpec{
		VMName: "t", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h", RepoRoot: dir, InstallISORepacked: true,
	}
	disk := filepath.Join(dir, "t.qcow2")
	argv, err := BuildQEMUBootArgv(spec, disk, filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if !anyContains(argv, "usb-storage,drive=install,id=fenpod-install-cd") || anyContains(argv, "fenpod-install-cd,bootindex") {
		t.Fatalf("pre-agent restart must keep install USB readable but not bootable: %v", argv)
	}
	if err := os.WriteFile(GuestInstalledMarkerPath(dir), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	argv, err = BuildQEMUBootArgv(spec, disk, filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if anyContains(argv, "fenpod-install-cd") {
		t.Fatalf("installed guest boots disk-only: %v", argv)
	}
}

func argvHasPair(argv []string, flag, value string) bool {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == flag && argv[i+1] == value {
			return true
		}
	}
	return false
}

func TestLinuxARMFirmwareCandidatesPrefer4M(t *testing.T) {
	if LinuxARMFirmwareCandidates[0] != "/usr/share/AAVMF/AAVMF_CODE_4M.fd" {
		t.Fatalf("%v", LinuxARMFirmwareCandidates)
	}
}

func TestLinuxAmd64FirmwareCandidatesPrefer4M(t *testing.T) {
	var idx4m, idxLegacy int
	for i, p := range LinuxAmd64FirmwareCandidates {
		if strings.Contains(p, "OVMF_CODE_4M.fd") && strings.Contains(p, "/usr/share/OVMF/") {
			idx4m = i
		}
		if p == "/usr/share/OVMF/OVMF_CODE.fd" {
			idxLegacy = i
		}
	}
	if idx4m == 0 && LinuxAmd64FirmwareCandidates[0] != "/usr/share/OVMF/OVMF_CODE_4M.fd" {
		t.Fatalf("%v", LinuxAmd64FirmwareCandidates)
	}
	if !(idx4m < idxLegacy) {
		t.Fatalf("4M should precede legacy: %v", LinuxAmd64FirmwareCandidates)
	}
}

func TestLinuxAmd64ProfileEnablesHyperVEnlightenments(t *testing.T) {
	prof := LinuxAmd64Profile()
	flags := strings.Split(prof.CPU, ",")
	if flags[0] != "host" {
		t.Fatalf("%s", prof.CPU)
	}
	for _, needed := range []string{"hv_relaxed", "hv_vapic", "hv_time", "hv_synic", "hv_stimer", "hv_vpindex"} {
		found := false
		for _, f := range flags {
			if f == needed {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %s in %s", needed, prof.CPU)
		}
	}
	found := false
	for _, f := range flags {
		if strings.HasPrefix(f, "hv_spinlocks=") {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s", prof.CPU)
	}
}

func TestFirmwareArgvSplitOVMFUsesPFlash(t *testing.T) {
	dir := t.TempDir()
	fwDir := filepath.Join(dir, "OVMF")
	if err := os.MkdirAll(fwDir, 0o755); err != nil {
		t.Fatal(err)
	}
	code := filepath.Join(fwDir, "OVMF_CODE_4M.fd")
	if err := os.WriteFile(code, []byte("code"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fwDir, "OVMF_VARS_4M.fd"), []byte("vars"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-x86_64",
		Machine:    "q35,accel=kvm",
		CPU:        "host",
		Firmware:   code,
	}
	vmDir := filepath.Join(dir, "vm")
	argv, err := FirmwareArgv(profile, vmDir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if contains(argv, "-bios") {
		t.Fatalf("%v", argv)
	}
	wantVars := filepath.Join(vmDir, "ovmf-vars.fd")
	want := []string{
		"-drive", "if=pflash,format=raw,readonly=on,file=" + code,
		"-drive", "if=pflash,format=raw,file=" + wantVars,
	}
	if strings.Join(argv, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", argv, want)
	}
	got, err := os.ReadFile(wantVars)
	if err != nil || string(got) != "vars" {
		t.Fatalf("%s", got)
	}
	if err := os.WriteFile(wantVars, []byte("guest-state"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := FirmwareArgv(profile, vmDir, false, false); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(wantVars)
	if string(got) != "guest-state" {
		t.Fatalf("%s", got)
	}
}

func TestFirmwareArgvCombinedOVMFKeepsBIOS(t *testing.T) {
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "OVMF.fd")
	profile := LaunchProfile{
		QEMUBinary: "qemu-system-x86_64",
		Machine:    "q35,accel=kvm",
		CPU:        "host",
		Firmware:   fw,
	}
	argv, err := FirmwareArgv(profile, filepath.Join(dir, "vm"), true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) != 2 || argv[0] != "-bios" || argv[1] != fw {
		t.Fatalf("%v", argv)
	}
}

func bytesRepeat(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'x'
	}
	return b
}

func contains(argv []string, s string) bool {
	for _, a := range argv {
		if a == s {
			return true
		}
	}
	return false
}

func anyContains(argv []string, s string) bool {
	for _, a := range argv {
		if strings.Contains(a, s) {
			return true
		}
	}
	return false
}

func stringsContainsAbs(argv []string, p string) bool {
	abs, _ := filepath.Abs(p)
	return anyContains(argv, abs) || anyContains(argv, p)
}

func TestLaunchProfileForEveryHost(t *testing.T) {
	cases := []struct {
		os, arch, binary, machine string
		accel                     []string
	}{
		{"darwin", "arm64", "qemu-system-aarch64", "virt,highmem=on", []string{"-accel", "hvf"}},
		{"linux", "amd64", "qemu-system-x86_64", "q35,accel=kvm", nil},
		{"linux", "arm64", "qemu-system-aarch64", "virt,accel=kvm,highmem=on", nil},
	}
	for _, c := range cases {
		prof, err := launchProfileFor(c.os, c.arch)
		if err != nil {
			t.Fatalf("%s/%s: %v", c.os, c.arch, err)
		}
		if prof.QEMUBinary != c.binary || prof.Machine != c.machine || strings.Join(prof.AccelArgs, " ") != strings.Join(c.accel, " ") {
			t.Fatalf("%s/%s: got %+v", c.os, c.arch, prof)
		}
	}
}

func TestLaunchProfileForUnsupportedHostsSaysWhatIsSupported(t *testing.T) {
	_, err := launchProfileFor("darwin", "amd64")
	if err == nil || !strings.Contains(err.Error(), "Intel Macs are not supported") || !strings.Contains(err.Error(), "Rosetta") {
		t.Fatalf("Intel Mac: %v", err)
	}
	for _, host := range [][2]string{{"windows", "amd64"}, {"freebsd", "amd64"}, {"linux", "riscv64"}} {
		_, err := launchProfileFor(host[0], host[1])
		if err == nil || !strings.Contains(err.Error(), SupportedHosts) {
			t.Fatalf("%v: %v", host, err)
		}
	}
}

// Linux on ARM64 (KVM) has no test machine: its command line is pinned here so a
// change made for another host cannot alter it unnoticed.
func TestBuildQEMUArgvLinuxARM64Profile(t *testing.T) {
	fakeLookPath(t)
	dir := t.TempDir()
	fw := writeFirmware(t, dir, "AAVMF_CODE.fd")
	iso := filepath.Join(dir, "win-arm.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := LinuxARM64Profile()
	profile.Firmware = fw
	spec := CreateVmSpec{
		VMName: "arm-vm", WindowsISO: iso, ImageIndex: 1, VMUser: "u", VMPassword: "p",
		VMHostname: "h", RepoRoot: dir, InstallISORepacked: true,
	}
	disk := filepath.Join(dir, "arm-vm.qcow2")
	argv, err := BuildQEMUArgv(spec, disk, filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if argv[0] != "qemu-system-aarch64" || !contains(argv, "virt,accel=kvm,highmem=on") {
		t.Fatalf("%v", argv)
	}
	if !argvHasPair(argv, "-cpu", "host") {
		t.Fatalf("KVM guest must use the host CPU: %v", argv)
	}
	for _, want := range []string{"ramfb", "qemu-xhci", "usb-kbd", "usb-storage", "win-arm.iso", "hostfwd=tcp::18080-:8080"} {
		if !anyContains(argv, want) {
			t.Fatalf("missing %s: %v", want, argv)
		}
	}
	if anyContains(argv, "hv_relaxed") || argvHasPair(argv, "-rtc", "base=localtime,driftfix=slew") {
		t.Fatalf("x86-only clock and Hyper-V flags leaked into the ARM64 command line: %v", argv)
	}
	if anyContains(argv, "hvf") {
		t.Fatalf("macOS acceleration on a Linux host: %v", argv)
	}
	boot, err := BuildQEMUBootArgv(spec, disk, filepath.Join(dir, "qemu.pid"), &profile)
	if err != nil {
		t.Fatal(err)
	}
	if !anyContains(boot, "bootindex=1") {
		t.Fatalf("installed ARM64 VM must boot from its disk: %v", boot)
	}
}
