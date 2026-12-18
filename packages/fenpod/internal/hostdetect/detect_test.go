package hostdetect

import (
	"errors"
	"testing"
)

func TestMeetsMinVersion(t *testing.T) {
	if !MeetsMinVersion("", "1.0") {
		t.Fatal("empty min should pass")
	}
	if !MeetsMinVersion("8.0", "QEMU emulator version 9.1.0") {
		t.Fatal("9.1 >= 8.0")
	}
	if MeetsMinVersion("10.0", "QEMU emulator version 9.1.0") {
		t.Fatal("9.1 < 10.0")
	}
}

func TestDetectQEMUFallback(t *testing.T) {
	look := func(name string) (string, error) {
		if name == "qemu-system-aarch64" {
			return "/usr/bin/qemu-system-aarch64", nil
		}
		return "", errors.New("missing")
	}
	run := func(bin string) (string, error) {
		return "QEMU emulator version 8.2.0", nil
	}
	res := Detect("qemu", nil, "", Options{LookPath: look, RunVersion: run})
	if !res.Installed || res.Version == "" {
		t.Fatalf("%+v", res)
	}
}

func TestDetectCatalogCommand(t *testing.T) {
	look := func(name string) (string, error) {
		if name == "qemu-system-aarch64" {
			return "/bin/qemu-system-aarch64", nil
		}
		return "", errors.New("missing")
	}
	run := func(string) (string, error) {
		return "QEMU emulator version 9.0.0", nil
	}
	detect := map[string]any{"command": "qemu-system-aarch64", "version_flag": "--version"}
	res := Detect("qemu", detect, "8.0", Options{LookPath: look, RunVersion: run})
	if !res.Installed || res.Detail != "ok" {
		t.Fatalf("%+v", res)
	}
	res = Detect("missing-tool", map[string]any{"command": "no-such-bin"}, "", Options{
		LookPath: func(string) (string, error) { return "", errors.New("x") },
	})
	if res.Installed {
		t.Fatalf("expected missing: %+v", res)
	}
}

func TestDetectNoBlock(t *testing.T) {
	res := Detect("other", nil, "", Options{
		LookPath: func(string) (string, error) { return "", errors.New("x") },
	})
	if res.Installed || res.Detail != "no detect block in catalog" {
		t.Fatalf("%+v", res)
	}
}
