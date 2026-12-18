package unattend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChooseIndexPrefersPro(t *testing.T) {
	rows := []EditionRow{
		{1, "Windows 11 Home"},
		{2, "Windows 11 Pro"},
	}
	if ChooseIndex(rows) != 2 {
		t.Fatalf("got %d", ChooseIndex(rows))
	}
}

func TestChooseIndexPrefersServerStandard(t *testing.T) {
	rows := []EditionRow{
		{1, "Windows Server 2022 Datacenter Evaluation"},
		{2, "Windows Server 2022 Standard Evaluation"},
	}
	if ChooseIndex(rows) != 2 {
		t.Fatalf("got %d", ChooseIndex(rows))
	}
}

func TestParseWimlibInfoText(t *testing.T) {
	text := `
Index:                 1
Name:                  Windows 11 Home
Description:           Windows 11 Home

Index:                 6
Name:                  Windows 11 Pro
Description:           Windows 11 Pro
`
	rows := ParseWimlibInfoText(text)
	if len(rows) != 2 || rows[0].Index != 1 || rows[1].Name != "Windows 11 Pro" {
		t.Fatalf("%+v", rows)
	}
	if ChooseIndex(rows) != 6 {
		t.Fatalf("chose %d", ChooseIndex(rows))
	}
}

func TestResolveImageIndexFallback(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "dummy.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	LookPathFn = func(string) (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { LookPathFn = lookPathDefault })
	res, err := ResolveImageIndex(iso)
	if err != nil || res.Index != DefaultImageIndex || res.Source != "fallback" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestResolveImageIndexEnvOverride(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "dummy.iso")
	_ = os.WriteFile(iso, []byte("x"), 0o644)
	t.Setenv("WINDOWS_IMAGE_INDEX", "7")
	res, err := ResolveImageIndex(iso)
	if err != nil || res.Index != 7 || res.Source != "env" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestResolveImageIndexSkipDetect(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "dummy.iso")
	_ = os.WriteFile(iso, []byte("x"), 0o644)
	t.Setenv("FENPOD_SKIP_UNATTENDED_IMAGE_DETECT", "1")
	res, err := ResolveImageIndex(iso)
	if err != nil || res.Index != DefaultImageIndex || res.Source != "skip" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestResolveImageIndexWimlibMock(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "win.iso")
	_ = os.WriteFile(iso, []byte("iso"), 0o644)
	wimDir := filepath.Join(dir, "sources")
	_ = os.MkdirAll(wimDir, 0o755)
	_ = os.WriteFile(filepath.Join(wimDir, "install.wim"), []byte("wim"), 0o644)

	LookPathFn = func(name string) (string, error) {
		if name == "wimlib-imagex" {
			return "/usr/bin/wimlib-imagex", nil
		}
		return "", os.ErrNotExist
	}
	RunCmdFn = func(name string, args ...string) (string, error) {
		if strings.Contains(name, "wimlib") {
			return "Index: 1\nName: Windows 11 Home\n\nIndex: 2\nName: Windows 11 Pro\n", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() {
		LookPathFn = lookPathDefault
		RunCmdFn = runCmdDefault
	})

	res, err := ResolveImageIndex(iso)
	if err != nil || res.Index != 2 || res.Source != "wimlib" {
		t.Fatalf("%+v %v", res, err)
	}
}

var (
	lookPathDefault = LookPathFn
	runCmdDefault   = RunCmdFn
)
