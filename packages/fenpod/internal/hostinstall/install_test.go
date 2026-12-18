package hostinstall

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

func TestInstallBrewFormulaDryRun(t *testing.T) {
	LookPathFn = func(string) (string, error) { return "/opt/homebrew/bin/brew", nil }
	RunCmdFn = func(argv []string) (string, error) {
		t.Fatalf("should not run on dry-run: %v", argv)
		return "", nil
	}
	t.Cleanup(func() {
		LookPathFn = lookPathDefault
		RunCmdFn = runCmdDefault
	})

	res, err := Install(catalog.ResolvedHostTool{
		ToolID: "qemu", DisplayName: "QEMU", Provider: "brew",
		Install: map[string]any{"provider": "brew", "formula": "qemu"},
	}, Options{DryRun: true})
	if err != nil || !res.OK || res.Status != "planned" {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(res.Command, "brew install qemu") {
		t.Fatalf("cmd=%q", res.Command)
	}
}

func TestInstallBrewMissing(t *testing.T) {
	LookPathFn = func(string) (string, error) { return "", fmt.Errorf("not found") }
	t.Cleanup(func() { LookPathFn = lookPathDefault })
	res, err := Install(catalog.ResolvedHostTool{
		ToolID: "qemu", Provider: "brew",
		Install: map[string]any{"formula": "qemu"},
	}, Options{})
	if err != nil || res.OK || res.Status != "brew_missing" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestInstallBrewCask(t *testing.T) {
	LookPathFn = func(string) (string, error) { return "/usr/local/bin/brew", nil }
	var got []string
	RunCmdFn = func(argv []string) (string, error) {
		got = argv
		return "", nil
	}
	t.Cleanup(func() {
		LookPathFn = lookPathDefault
		RunCmdFn = runCmdDefault
	})
	res, err := Install(catalog.ResolvedHostTool{
		ToolID: "foo", Provider: "brew_cask",
		Install: map[string]any{"cask": "foo-app"},
	}, Options{})
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if len(got) < 4 || got[2] != "--cask" || got[3] != "foo-app" {
		t.Fatalf("argv=%v", got)
	}
}

func TestInstallDocumented(t *testing.T) {
	res, err := Install(catalog.ResolvedHostTool{
		ToolID: "qemu", DisplayName: "QEMU", Provider: "documented",
		Install: map[string]any{
			"install_url": "https://www.qemu.org/download/",
			"notes":       "use apt",
		},
	}, Options{})
	if err != nil || res.OK || res.Status != "manual_required" {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(res.Message, "https://www.qemu.org") {
		t.Fatalf("msg=%q", res.Message)
	}
}

func TestInstallFormulas(t *testing.T) {
	LookPathFn = func(string) (string, error) { return "/brew", nil }
	var got []string
	RunCmdFn = func(argv []string) (string, error) {
		got = append([]string{}, argv...)
		return "", nil
	}
	t.Cleanup(func() {
		LookPathFn = lookPathDefault
		RunCmdFn = runCmdDefault
	})
	res, err := InstallFormulas([]string{"qemu", "xorriso"}, Options{DryRun: true})
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(res.Command, "brew install qemu xorriso") {
		t.Fatalf("%q", res.Command)
	}
	_ = got
}

// Capture package defaults for test restore (vars are initialized in install.go).
var (
	lookPathDefault = LookPathFn
	runCmdDefault   = RunCmdFn
)
