package hostinstall

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// HostToolsOptions controls missing-tool detection for setup-host --install.
type HostToolsOptions struct {
	SkipQEMU bool
	GOOS     string // test inject; empty = runtime.GOOS
	GOARCH   string // test inject; empty = runtime.GOARCH
	LookPath func(string) (string, error)
}

func (o HostToolsOptions) goos() string {
	if o.GOOS != "" {
		return o.GOOS
	}
	return runtime.GOOS
}

func (o HostToolsOptions) goarch() string {
	if o.GOARCH != "" {
		return o.GOARCH
	}
	return runtime.GOARCH
}

func (o HostToolsOptions) look(name string) error {
	fn := o.LookPath
	if fn == nil {
		fn = LookPathFn
	}
	_, err := fn(name)
	return err
}

func (o HostToolsOptions) haveAny(names ...string) bool {
	for _, n := range names {
		if o.look(n) == nil {
			return true
		}
	}
	return false
}

// MissingHostPackages returns distro/brew package names that should be installed
// so qemu, ISO tooling, and 7z are available for from-scratch VM work.
func MissingHostPackages(opts HostToolsOptions) []string {
	goos := opts.goos()
	var pkgs []string

	if !opts.SkipQEMU && !opts.haveAny("qemu-system-aarch64", "qemu-system-x86_64") {
		pkgs = append(pkgs, qemuPackage(goos, opts.goarch())...)
	}
	if !opts.haveAny("xorriso", "mkisofs", "genisoimage", "hdiutil") {
		pkgs = append(pkgs, "xorriso")
	}
	if !opts.haveAny("7z", "7zz") {
		pkgs = append(pkgs, p7zipPackage(goos))
	}
	return pkgs
}

func qemuPackage(goos, goarch string) []string {
	if goos == "darwin" {
		return []string{"qemu"}
	}
	if goos != "linux" {
		return []string{"qemu"}
	}
	switch goarch {
	case "arm64", "aarch64":
		return []string{"qemu-system-arm"}
	default:
		return []string{"qemu-system-x86"}
	}
}

func p7zipPackage(goos string) string {
	if goos == "linux" {
		// Debian/Ubuntu use p7zip-full; Fedora/Arch use p7zip. Detected at install time.
		return "p7zip"
	}
	return "p7zip"
}

// InstallMissingHostTools installs missing qemu/xorriso/p7zip via brew (Darwin)
// or apt/dnf/pacman (Linux).
func InstallMissingHostTools(opts HostToolsOptions, runOpts Options) (Result, error) {
	pkgs := MissingHostPackages(opts)
	if len(pkgs) == 0 {
		return Result{OK: true, Status: "noop", Message: "host packages already present"}, nil
	}
	goos := opts.goos()
	switch goos {
	case "darwin":
		return InstallFormulas(pkgs, runOpts)
	case "linux":
		return installLinuxPackages(pkgs, opts, runOpts)
	default:
		return Result{
			OK: false, Status: "unsupported_os",
			Message: fmt.Sprintf("setup-host --install unsupported on %s (need: %s)", goos, strings.Join(pkgs, " ")),
			Command: strings.Join(pkgs, " "),
		}, nil
	}
}

func installLinuxPackages(pkgs []string, opts HostToolsOptions, runOpts Options) (Result, error) {
	pkgs = mapLinuxPackages(pkgs, detectLinuxFamily(opts))
	argv, err := linuxInstallArgv(pkgs, opts)
	if err != nil {
		return Result{
			OK: false, Status: "pkg_manager_missing",
			Message: err.Error(),
			Command: strings.Join(pkgs, " "),
		}, nil
	}
	cmdline := strings.Join(argv, " ")
	if runOpts.DryRun {
		return Result{OK: true, Status: "planned", Message: cmdline, Command: cmdline}, nil
	}
	if _, err := RunCmdFn(argv); err != nil {
		return Result{
			OK: false, Status: "pkg_install_failed",
			Message: fmt.Sprintf("package install exit: %v", err),
			Command: cmdline,
		}, nil
	}
	return Result{OK: true, Status: "ok", Message: cmdline, Command: cmdline}, nil
}

type linuxFamily string

const (
	linuxDebian  linuxFamily = "debian"
	linuxFedora  linuxFamily = "fedora"
	linuxArch    linuxFamily = "arch"
	linuxUnknown linuxFamily = ""
)

func detectLinuxFamily(opts HostToolsOptions) linuxFamily {
	if opts.haveAny("apt-get") {
		return linuxDebian
	}
	if opts.haveAny("dnf") || opts.haveAny("yum") {
		return linuxFedora
	}
	if opts.haveAny("pacman") {
		return linuxArch
	}
	// Fallback: ID in /etc/os-release
	raw, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return linuxUnknown
	}
	s := string(raw)
	switch {
	case strings.Contains(s, "ID=debian") || strings.Contains(s, "ID=ubuntu") || strings.Contains(s, "ID_LIKE=debian"):
		return linuxDebian
	case strings.Contains(s, "ID=fedora") || strings.Contains(s, "ID=rhel") || strings.Contains(s, "ID_LIKE=fedora"):
		return linuxFedora
	case strings.Contains(s, "ID=arch"):
		return linuxArch
	default:
		return linuxUnknown
	}
}

func mapLinuxPackages(pkgs []string, family linuxFamily) []string {
	out := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		switch p {
		case "p7zip":
			if family == linuxDebian {
				out = append(out, "p7zip-full")
			} else {
				out = append(out, "p7zip")
			}
		case "qemu-system-x86":
			if family == linuxArch {
				out = append(out, "qemu-system-x86")
			} else if family == linuxFedora {
				out = append(out, "qemu-system-x86")
			} else {
				// Debian package name
				out = append(out, "qemu-system-x86")
			}
		case "qemu-system-arm":
			if family == linuxDebian {
				out = append(out, "qemu-system-arm")
			} else if family == linuxFedora {
				out = append(out, "qemu-system-aarch64")
			} else if family == linuxArch {
				out = append(out, "qemu-system-aarch64")
			} else {
				out = append(out, "qemu-system-arm")
			}
		default:
			out = append(out, p)
		}
	}
	return out
}

func linuxInstallArgv(pkgs []string, opts HostToolsOptions) ([]string, error) {
	family := detectLinuxFamily(opts)
	switch family {
	case linuxDebian:
		if opts.look("apt-get") != nil {
			return nil, fmt.Errorf("apt-get not on PATH — install: sudo apt-get install -y %s", strings.Join(pkgs, " "))
		}
		argv := []string{"sudo", "apt-get", "install", "-y"}
		return append(argv, pkgs...), nil
	case linuxFedora:
		pm := "dnf"
		if opts.look("dnf") != nil {
			if opts.look("yum") != nil {
				return nil, fmt.Errorf("dnf/yum not on PATH — install: sudo dnf install -y %s", strings.Join(pkgs, " "))
			}
			pm = "yum"
		}
		argv := []string{"sudo", pm, "install", "-y"}
		return append(argv, pkgs...), nil
	case linuxArch:
		if opts.look("pacman") != nil {
			return nil, fmt.Errorf("pacman not on PATH — install: sudo pacman -S --needed %s", strings.Join(pkgs, " "))
		}
		argv := []string{"sudo", "pacman", "-S", "--needed", "--noconfirm"}
		return append(argv, pkgs...), nil
	default:
		return nil, fmt.Errorf(
			"unsupported Linux distro for setup-host --install — install manually: %s",
			strings.Join(pkgs, " "),
		)
	}
}
