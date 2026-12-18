package provision

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildProvisioningISOPopulateValidateMkiso(t *testing.T) {
	stubAgent(t)
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(vmDir, "cache", "fenpod-provisioning.iso")
	origLook := LookPath
	origRun := RunCommand
	t.Cleanup(func() {
		LookPath = origLook
		RunCommand = origRun
	})
	if runtime.GOOS != "darwin" {
		LookPath = func(name string) (string, error) {
			if name == "xorriso" {
				return "xorriso", nil
			}
			return "", os.ErrNotExist
		}
	}
	RunCommand = func(name string, args ...string) (CommandResult, error) {
		var isoOut string
		for i, a := range args {
			if a == "-o" && i+1 < len(args) {
				isoOut = args[i+1]
				break
			}
		}
		if isoOut == "" {
			// hdiutil: -o <path>
			for i, a := range args {
				if a == "-o" && i+1 < len(args) {
					isoOut = args[i+1]
				}
			}
		}
		if isoOut == "" {
			t.Fatalf("no -o in %v %v", name, args)
		}
		if err := os.MkdirAll(filepath.Dir(isoOut), 0o755); err != nil {
			return CommandResult{}, err
		}
		return CommandResult{}, os.WriteFile(isoOut, []byte("ISO"), 0o644)
	}
	got, err := BuildProvisioningISO(BuildISOOptions{
		VMDir:     vmDir,
		OutputISO: out,
		Catalog:   emptySplit(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != out {
		t.Fatalf("%s != %s", got, out)
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "ISO" {
		t.Fatalf("%s %v", raw, err)
	}
	staging := filepath.Join(vmDir, "cache", "provisioning-iso-staging")
	if _, err := os.Stat(filepath.Join(staging, "SetupComplete.cmd")); err != nil {
		t.Fatal(err)
	}
}

func TestBuildProvisioningISODefaultsEmptyCatalog(t *testing.T) {
	stubAgent(t)
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(vmDir, "cache", "fenpod-provisioning.iso")
	origLook := LookPath
	origRun := RunCommand
	t.Cleanup(func() {
		LookPath = origLook
		RunCommand = origRun
	})
	if runtime.GOOS != "darwin" {
		LookPath = func(name string) (string, error) {
			if name == "xorriso" {
				return "xorriso", nil
			}
			return "", os.ErrNotExist
		}
	}
	RunCommand = func(name string, args ...string) (CommandResult, error) {
		var isoOut string
		for i, a := range args {
			if a == "-o" && i+1 < len(args) {
				isoOut = args[i+1]
				break
			}
		}
		if isoOut == "" {
			t.Fatalf("no -o in %v %v", name, args)
		}
		if err := os.MkdirAll(filepath.Dir(isoOut), 0o755); err != nil {
			return CommandResult{}, err
		}
		return CommandResult{}, os.WriteFile(isoOut, []byte("ISO"), 0o644)
	}
	// Catalog omitted — must still stage plan JSON (health-gate rebuild path).
	if _, err := BuildProvisioningISO(BuildISOOptions{VMDir: vmDir, OutputISO: out}); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(vmDir, "cache", "provisioning-iso-staging")
	for _, rel := range []string{
		"catalog/catalog-plan-initial.json",
		"catalog/catalog-plan-additional.json",
	} {
		if _, err := os.Stat(filepath.Join(staging, rel)); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
}

func TestBuildProvisioningISOFailsValidation(t *testing.T) {
	t.Setenv("FENPOD_AGENT_REQUIRED", "0")
	// Nonexistent override disables dist auto-discover so StageFenpodAgent skips.
	t.Setenv("FENPOD_AGENT_BINARY", filepath.Join(t.TempDir(), "missing-agent.exe"))
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// AgentRequired off + missing binary → no agent.exe in staging → validate must fail before mkiso.
	origLook := LookPath
	origRun := RunCommand
	t.Cleanup(func() {
		LookPath = origLook
		RunCommand = origRun
	})
	if runtime.GOOS != "darwin" {
		LookPath = func(string) (string, error) { return "xorriso", nil }
	}
	RunCommand = func(string, ...string) (CommandResult, error) {
		t.Fatal("mkiso should not run")
		return CommandResult{}, nil
	}
	_, err := BuildProvisioningISO(BuildISOOptions{VMDir: vmDir, Catalog: emptySplit()})
	if err == nil || !strings.Contains(err.Error(), "staging validation failed") {
		t.Fatalf("%v", err)
	}
}
