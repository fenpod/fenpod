package hostcheck

import (
	"strings"
	"testing"
)

func TestRunSkipQEMU(t *testing.T) {
	rep := Run(Options{
		SkipQEMU: true,
		LookPath: func(name string) (string, error) {
			if name == "hdiutil" || name == "xorriso" || name == "7z" {
				return "/usr/bin/" + name, nil
			}
			return "", osErrNotExist()
		},
		HarnessRoot: "", // may still resolve from cwd in real repo
	})
	if !rep.OK && len(rep.Errors) == 0 {
		t.Fatalf("%+v", rep)
	}
	found := false
	for _, c := range rep.Checks {
		if c.ID == "qemu" && c.Skipped {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected qemu skipped: %+v", rep.Checks)
	}
}

func TestRunP7zipRequiredWhenMissing(t *testing.T) {
	rep := Run(Options{
		SkipQEMU: true,
		LookPath: func(name string) (string, error) {
			if name == "hdiutil" || name == "xorriso" {
				return "/usr/bin/" + name, nil
			}
			return "", osErrNotExist()
		},
		HarnessRoot: t.TempDir(),
	})
	if rep.HostOS != "darwin" && rep.HostOS != "linux" {
		return
	}
	found := false
	for _, c := range rep.Checks {
		if c.ID == "p7zip" {
			found = true
			if c.OK {
				t.Fatalf("missing 7z must fail closed: %+v", c)
			}
			if !strings.Contains(c.Detail, "7z/7zz not on PATH") {
				t.Fatalf("%+v", c)
			}
		}
	}
	if !found || rep.OK {
		t.Fatalf("expected p7zip failure: ok=%v checks=%+v", rep.OK, rep.Checks)
	}
}

func TestRunQEMUMissingFails(t *testing.T) {
	rep := Run(Options{
		SkipQEMU:    false,
		LookPath:    func(string) (string, error) { return "", osErrNotExist() },
		HarnessRoot: t.TempDir(), // no manifest → fail
		Strict:      true,
	})
	if rep.OK {
		t.Fatalf("expected failure: %+v", rep)
	}
}

type notExist string

func (notExist) Error() string { return "not found" }

func osErrNotExist() error { return notExist("missing") }

func TestRunQEMUVersionFloor(t *testing.T) {
	rep := Run(Options{
		LookPath: func(name string) (string, error) {
			if strings.Contains(name, "qemu") {
				return "/usr/bin/" + name, nil
			}
			if name == "hdiutil" || name == "xorriso" {
				return "/usr/bin/" + name, nil
			}
			return "", osErrNotExist()
		},
		QEMUVersionLine: "QEMU emulator version 7.1.0",
		HarnessRoot:     t.TempDir(),
		FirmwareExists:  func(string) bool { return false },
	})
	found := false
	for _, c := range rep.Checks {
		if c.ID == "qemu" && !c.OK && strings.Contains(c.Detail, "need QEMU") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected qemu version floor failure: %+v", rep.Checks)
	}
}
