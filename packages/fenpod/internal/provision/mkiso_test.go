package provision

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func TestMkisoArgvDarwinUsesHdiutil(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin argv")
	}
	argv, err := MkisoArgv("/tmp/staging", "/tmp/out.iso", "FENPOD_PROV")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(argv, " ")
	if argv[0] != "hdiutil" || !strings.Contains(joined, "makehybrid") {
		t.Fatalf("%v", argv)
	}
	if !strings.Contains(joined, "-default-volume-name FENPOD_PROV") {
		t.Fatalf("%v", argv)
	}
	if !strings.Contains(joined, "-iso") || !strings.Contains(joined, "-joliet") {
		t.Fatalf("%v", argv)
	}
}

func TestMkisoArgvLinuxPrefersXorriso(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("linux argv")
	}
	orig := LookPath
	LookPath = func(name string) (string, error) {
		if name == "xorriso" {
			return "/usr/bin/xorriso", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { LookPath = orig })
	argv, err := MkisoArgv("/tmp/staging", "/tmp/out.iso", "FENPOD_PROV")
	if err != nil {
		t.Fatal(err)
	}
	if argv[0] != "/usr/bin/xorriso" || argv[1] != "-as" || argv[2] != "mkisofs" {
		t.Fatalf("%v", argv)
	}
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "-V FENPOD_PROV") || !strings.Contains(joined, "-o /tmp/out.iso") {
		t.Fatalf("%v", argv)
	}
}

func TestMkisoArgvFallsBackToMkisofs(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("linux argv")
	}
	orig := LookPath
	LookPath = func(name string) (string, error) {
		if name == "mkisofs" {
			return "/usr/bin/mkisofs", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { LookPath = orig })
	argv, err := MkisoArgv("/tmp/staging", "/tmp/out.iso", "VOL")
	if err != nil {
		t.Fatal(err)
	}
	if argv[0] != "/usr/bin/mkisofs" {
		t.Fatalf("%v", argv)
	}
}

func TestMkisoArgvMissingBuilder(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("linux missing-tool path")
	}
	orig := LookPath
	LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { LookPath = orig })
	_, err := MkisoArgv("/tmp/staging", "/tmp/out.iso", "VOL")
	if err == nil || !strings.Contains(err.Error(), "No ISO builder found") {
		t.Fatalf("%v", err)
	}
}

func TestRunMkisoRemovesExistingAndInvokes(t *testing.T) {
	dir := t.TempDir()
	staging := filepath.Join(dir, "staging")
	if err := os.Mkdir(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "cache", "fenpod-provisioning.iso")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	var got []string
	RunCommand = func(name string, args ...string) (CommandResult, error) {
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("ISO should be removed before tool runs: %v", err)
		}
		got = append([]string{name}, args...)
		return CommandResult{}, nil
	}
	if err := RunMkiso(staging, out); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("expected command")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("expected existing ISO removed before run, got %v", err)
	}
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, staging) || !strings.Contains(joined, out) {
		t.Fatalf("%v", got)
	}
	_ = env.ProvisioningISOVolumeLabel()
}

func TestDefaultProvisioningISOPath(t *testing.T) {
	got := DefaultProvisioningISOPath("/vm")
	if !strings.HasSuffix(got, filepath.Join("cache", "fenpod-provisioning.iso")) {
		t.Fatalf("%s", got)
	}
}

func TestProvisioningISOVolumeLabelSanitize(t *testing.T) {
	t.Setenv("FENPOD_PROVISIONING_ISO_VOLUME", "Fen pod!! Prov")
	if got := env.ProvisioningISOVolumeLabel(); got != "FenpodProv" {
		t.Fatalf("%s", got)
	}
}
