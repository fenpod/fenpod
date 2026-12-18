package automate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
)

// seedTestHandoff records Unboot-style handoff markers for unit tests.
func seedTestHandoff(t *testing.T, vmDir string) {
	t.Helper()
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = qemu.MarkInstallBootHandedOff(vmDir, "plan-test")
}

// skipSecureGuestBoot avoids live QMP AssertInstallMediaNotBootable in unit tests.
func skipSecureGuestBoot(string, string, string) error { return nil }

func TestRunDryRunJSONShape(t *testing.T) {
	res := Run(Options{DryRun: true, VMName: "test-vm"})
	if !res.OK || res.Status != "dry_run" {
		t.Fatalf("%+v", res)
	}
	if res.Implementation != "go" || res.VMName != "test-vm" {
		t.Fatalf("%+v", res)
	}
	if len(res.Steps) != 5 {
		t.Fatalf("%d", len(res.Steps))
	}
}

func TestRunFromScratchRefusedWithoutConfirm(t *testing.T) {
	t.Setenv("FENPOD_ALLOW_DESTROY", "")
	t.Setenv("FENPOD_E2E_ALLOW_DESTROY", "")
	res := Run(Options{
		DryRun:      false,
		FromScratch: true,
		VMName:      "x",
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/x", qemu.VMPoweroff, nil
		},
	})
	if res.OK {
		t.Fatalf("expected refuse: %+v", res)
	}
	if !strings.Contains(res.Message, "from-scratch") && !strings.Contains(res.Message, "ALLOW_DESTROY") && !strings.Contains(res.Message, "--confirm") {
		t.Fatalf("%s", res.Message)
	}
}

func skipHostPrereq() error { return nil }

func TestRunFromScratchWithConfirmCreates(t *testing.T) {
	destroyed := false
	created := false
	res := Run(Options{
		DryRun:         false,
		FromScratch:    true,
		ConfirmDestroy: true,
		VMName:         "fresh",
		CreateSpec: qemu.CreateVmSpec{
			VMName:             "fresh",
			WindowsISO:         "/tmp/win.iso",
			InstallISORepacked: true,
		},
		Prerequisites: skipHostPrereq,
		Inspect: func(string) (string, qemu.VMState, error) {
			if !destroyed {
				return "/tmp/fresh", qemu.VMPoweroff, nil
			}
			return "/tmp/fresh", qemu.VMAbsent, nil
		},
		DestroyVM: func(string, bool) (qemu.DestroyResult, error) {
			destroyed = true
			return qemu.DestroyResult{Message: "destroyed test vm", Removed: true}, nil
		},
		CreateVM: func(spec qemu.CreateVmSpec) (qemu.CreateResult, error) {
			created = true
			seedTestHandoff(t, "/tmp/fresh")
			return qemu.CreateResult{VMDir: "/tmp/fresh", Started: true, Message: "created"}, nil
		},
		GuestReady:       func(string, time.Duration) bool { return true },
		CheckProtocols:   func(string) error { return nil },
		SecureGuestBoot:  skipSecureGuestBoot,
		WaitGuestTimeout: time.Second,
	})
	if !res.OK || !destroyed || !created {
		t.Fatalf("destroyed=%v created=%v res=%+v", destroyed, created, res)
	}
}

func TestDestroyForFromScratchClearsDurableWhenVMAbsent(t *testing.T) {
	ws := t.TempDir()
	manifestDir := filepath.Join(ws, "packages", "windows-vm")
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manifestDir, "image-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := "fenpod_schema = 1\n[harness]\nroot = \".\"\n[workspace]\nroot = \".\"\nid = \"durable-clear\"\n" +
		"[shares]\nharness = \"x\"\nworkspace = \"x\"\n"
	if err := os.WriteFile(filepath.Join(ws, project.ConfigFile), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	proj, err := project.LoadForCLI(ws)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_APPLY_SKIP_COMPLETED", "1")
	scratch.RecordDurablePackageOK(&proj, "demoapp-dotnet-devpack", "agent_task")
	durable := scratch.DurableSkipPath(&proj)
	if _, err := os.Stat(durable); err != nil {
		t.Fatalf("seed durable: %v", err)
	}

	res := &Result{}
	err = destroyForFromScratch(&Options{
		FromScratch:    true,
		ConfirmDestroy: true,
		ProjectDir:     ws,
		VMName:         "gone",
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/gone", qemu.VMAbsent, nil
		},
	}, res)
	if err != nil {
		t.Fatalf("destroyForFromScratch: %v", err)
	}
	if _, err := os.Stat(durable); !os.IsNotExist(err) {
		t.Fatalf("durable skip must be cleared when VM already absent: %v", err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "already absent") {
		t.Fatalf("warnings=%v", res.Warnings)
	}
}

func TestRunSkipCreateRunning(t *testing.T) {
	seedTestHandoff(t, "/tmp/demo")
	res := Run(Options{
		DryRun:        false,
		SkipCreate:    true,
		VMName:        "demo",
		Prerequisites: skipHostPrereq,
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/demo", qemu.VMRunning, nil
		},
		GuestHealth:      func(string) bool { return true },
		GuestReady:       func(string, time.Duration) bool { return true },
		CheckProtocols:   func(string) error { return nil },
		SecureGuestBoot:  skipSecureGuestBoot,
		WaitGuestTimeout: time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	var create Step
	for _, s := range res.Steps {
		if s.ID == "create-vm" {
			create = s
		}
	}
	if create.Status != StepSkipped {
		t.Fatalf("%+v", create)
	}
}

func TestRunStartsPoweroffVM(t *testing.T) {
	seedTestHandoff(t, "/tmp/demo")
	started := false
	res := Run(Options{
		DryRun:        false,
		VMName:        "demo",
		Prerequisites: skipHostPrereq,
		Inspect: func(string) (string, qemu.VMState, error) {
			if started {
				return "/tmp/demo", qemu.VMRunning, nil
			}
			return "/tmp/demo", qemu.VMPoweroff, nil
		},
		StartVM: func(string) (string, error) {
			started = true
			return "/tmp/demo", nil
		},
		GuestReady:       func(string, time.Duration) bool { return true },
		CheckProtocols:   func(string) error { return nil },
		GuestHealth:      func(string) bool { return true },
		SecureGuestBoot:  skipSecureGuestBoot,
		WaitGuestTimeout: time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if !started {
		t.Fatal("expected StartVM")
	}
}

func TestRunAbsentVMFailsClosed(t *testing.T) {
	res := Run(Options{
		DryRun:        false,
		VMName:        "missing",
		Prerequisites: skipHostPrereq,
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/missing", qemu.VMAbsent, nil
		},
	})
	if res.OK {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Message, "create-vm") && !strings.Contains(res.Message, "ISO") && !strings.Contains(res.Message, "windows-iso") {
		t.Fatalf("%s", res.Message)
	}
}

func TestRunAbsentVMCreatesWhenSpecProvided(t *testing.T) {
	created := false
	res := Run(Options{
		DryRun: false,
		VMName: "fresh",
		CreateSpec: qemu.CreateVmSpec{
			VMName:             "fresh",
			WindowsISO:         "/tmp/win.iso",
			InstallISORepacked: true,
		},
		Prerequisites: skipHostPrereq,
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/fresh", qemu.VMAbsent, nil
		},
		CreateVM: func(spec qemu.CreateVmSpec) (qemu.CreateResult, error) {
			created = true
			seedTestHandoff(t, "/tmp/fresh")
			return qemu.CreateResult{VMDir: "/tmp/fresh", Started: true, Message: "created"}, nil
		},
		GuestReady:       func(string, time.Duration) bool { return true },
		CheckProtocols:   func(string) error { return nil },
		SecureGuestBoot:  skipSecureGuestBoot,
		WaitGuestTimeout: time.Second,
	})
	if !res.OK || !created {
		t.Fatalf("created=%v res=%+v", created, res)
	}
}
