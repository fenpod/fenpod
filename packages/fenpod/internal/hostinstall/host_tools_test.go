package hostinstall

import (
	"strings"
	"testing"
)

func TestMissingHostPackagesDarwin(t *testing.T) {
	look := func(name string) (string, error) {
		return "", osErrNotExist()
	}
	pkgs := MissingHostPackages(HostToolsOptions{
		GOOS: "darwin", GOARCH: "arm64", LookPath: look,
	})
	want := map[string]bool{"qemu": true, "xorriso": true, "p7zip": true}
	if len(pkgs) != 3 {
		t.Fatalf("%v", pkgs)
	}
	for _, p := range pkgs {
		if !want[p] {
			t.Fatalf("unexpected %q in %v", p, pkgs)
		}
	}
}

func TestMissingHostPackagesSkipPresent(t *testing.T) {
	look := func(name string) (string, error) {
		switch name {
		case "qemu-system-aarch64", "hdiutil", "7z":
			return "/usr/bin/" + name, nil
		default:
			return "", osErrNotExist()
		}
	}
	pkgs := MissingHostPackages(HostToolsOptions{
		GOOS: "darwin", GOARCH: "arm64", LookPath: look,
	})
	if len(pkgs) != 0 {
		t.Fatalf("expected empty, got %v", pkgs)
	}
}

func TestMissingHostPackagesLinuxArm(t *testing.T) {
	pkgs := MissingHostPackages(HostToolsOptions{
		GOOS: "linux", GOARCH: "arm64",
		LookPath: func(string) (string, error) { return "", osErrNotExist() },
	})
	joined := strings.Join(pkgs, " ")
	if !strings.Contains(joined, "qemu-system-arm") || !strings.Contains(joined, "xorriso") || !strings.Contains(joined, "p7zip") {
		t.Fatalf("%v", pkgs)
	}
}

func TestInstallMissingHostToolsDarwinDryRun(t *testing.T) {
	prev := LookPathFn
	LookPathFn = func(name string) (string, error) {
		if name == "brew" {
			return "/opt/homebrew/bin/brew", nil
		}
		return "", osErrNotExist()
	}
	t.Cleanup(func() { LookPathFn = prev })

	res, err := InstallMissingHostTools(HostToolsOptions{
		GOOS: "darwin", GOARCH: "arm64",
		LookPath: func(string) (string, error) { return "", osErrNotExist() },
	}, Options{DryRun: true})
	if err != nil || !res.OK || res.Status != "planned" {
		t.Fatalf("%+v err=%v", res, err)
	}
	if !strings.Contains(res.Command, "brew install") || !strings.Contains(res.Command, "p7zip") {
		t.Fatalf("%s", res.Command)
	}
}

func TestInstallMissingHostToolsLinuxDebianDryRun(t *testing.T) {
	res, err := InstallMissingHostTools(HostToolsOptions{
		GOOS: "linux", GOARCH: "amd64",
		LookPath: func(name string) (string, error) {
			if name == "apt-get" {
				return "/usr/bin/apt-get", nil
			}
			return "", osErrNotExist()
		},
	}, Options{DryRun: true})
	if err != nil || !res.OK {
		t.Fatalf("%+v err=%v", res, err)
	}
	if !strings.Contains(res.Command, "sudo apt-get install -y") {
		t.Fatalf("%s", res.Command)
	}
	if !strings.Contains(res.Command, "p7zip-full") {
		t.Fatalf("expected p7zip-full on debian: %s", res.Command)
	}
	if !strings.Contains(res.Command, "qemu-system-x86") {
		t.Fatalf("%s", res.Command)
	}
}

func TestInstallMissingHostToolsLinuxFedoraMapsAarch64(t *testing.T) {
	res, err := InstallMissingHostTools(HostToolsOptions{
		GOOS: "linux", GOARCH: "arm64",
		LookPath: func(name string) (string, error) {
			if name == "dnf" {
				return "/usr/bin/dnf", nil
			}
			return "", osErrNotExist()
		},
	}, Options{DryRun: true})
	if err != nil || !res.OK {
		t.Fatalf("%+v err=%v", res, err)
	}
	if !strings.Contains(res.Command, "sudo dnf install -y") {
		t.Fatalf("%s", res.Command)
	}
	if !strings.Contains(res.Command, "qemu-system-aarch64") {
		t.Fatalf("%s", res.Command)
	}
	if !strings.Contains(res.Command, "p7zip") || strings.Contains(res.Command, "p7zip-full") {
		t.Fatalf("fedora should use p7zip: %s", res.Command)
	}
}

func TestInstallMissingHostToolsNoop(t *testing.T) {
	res, err := InstallMissingHostTools(HostToolsOptions{
		GOOS: "darwin",
		LookPath: func(name string) (string, error) {
			return "/bin/" + name, nil
		},
	}, Options{})
	if err != nil || !res.OK || res.Status != "noop" {
		t.Fatalf("%+v err=%v", res, err)
	}
}

type notExist string

func (notExist) Error() string { return "not found" }

func osErrNotExist() error { return notExist("missing") }
