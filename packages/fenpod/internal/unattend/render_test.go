package unattend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderExpandsPlaceholders(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "unattend_template_snippet.xml"))
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := RenderText(string(raw), RenderParams{
		ImageIndex: 3, VMUser: "FenpodVm", VMPassword: "FenpodVm!ChangeMe",
		VMHostname: "fenpod-vm.local", OSArch: "arm64", FirmwareUEFI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rendered, "@@FENPOD_") {
		t.Fatal("tokens remain")
	}
	if !strings.Contains(rendered, `processorArchitecture="arm64"`) {
		t.Fatal("arch missing")
	}
	if !strings.Contains(rendered, "FenpodVm") {
		t.Fatal("user missing")
	}
	if strings.Contains(rendered, "POST.CMD") {
		t.Fatal("legacy POST should be stripped when present")
	}
	if !strings.Contains(rendered, "<DiskConfiguration>") {
		t.Fatal("UEFI disk block missing")
	}
}

func TestInjectSpecializeHooksBundled(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "win_nt6_unattended.xml"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := InjectSpecializeHooks(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "ChildCompletion") {
		t.Fatal("ChildCompletion missing")
	}
	if !strings.Contains(out, StageCmdFilename) {
		t.Fatal("stage cmd missing")
	}
	if !HasPlaceholders(out) {
		t.Fatal("expected placeholders until render")
	}
}

func TestPrepareForQEMUInstall(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "Autounattend.xml")
	tpl := filepath.Join("testdata", "win_nt6_unattended.xml")
	path, err := PrepareForQEMUInstall(PrepareOptions{
		TemplatePath: tpl,
		OutputPath:   out,
		Params: RenderParams{
			ImageIndex: 1, VMUser: "FenpodVm", VMPassword: "secret",
			VMHostname: "FENPOD", OSArch: "arm64",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if HasPlaceholders(s) {
		t.Fatal("tokens remain after prepare")
	}
	if !strings.Contains(s, "Microsoft-Windows-PnpCustomizationsWinPE") {
		t.Fatal("winpe inject missing")
	}
	if !strings.Contains(s, "<Size>260</Size>") {
		t.Fatal("EFI size not patched")
	}
	if !strings.Contains(s, "FenpodVm") {
		t.Fatal("user not rendered")
	}
}

func TestWinPEInjectIdempotent(t *testing.T) {
	base := `<settings pass="windowsPE">` + "\n" + `</settings>`
	once, err := InjectQEMUWinPEVirtioDriverPaths(base, "arm64")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := InjectQEMUWinPEVirtioDriverPaths(once, "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if once != twice {
		t.Fatal("inject not idempotent")
	}
	if !strings.Contains(once, `C:\viostor\w11\ARM64`) {
		t.Fatalf("path missing: %s", once)
	}
}
