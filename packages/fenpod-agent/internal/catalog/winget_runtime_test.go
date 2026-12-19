package catalog

import (
	"strings"
	"testing"
)

func TestWingetPackageArch(t *testing.T) {
	cases := map[string]string{
		`C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.26.509.0_x64__8wekyb3d8bbwe\winget.exe`:        "x64",
		`C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.26.509.0_arm64__8wekyb3d8bbwe\winget.exe`:      "arm64",
		`C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.26.509.0_x64__8wekyb3d8bbwe\WinGet\winget.exe`: "x64",
		// The signed-in user's command: Windows starts it through its package.
		`C:\Users\dev\AppData\Local\Microsoft\WindowsApps\winget.exe`: "",
		`winget.exe`: "",
		``:           "",
	}
	for exe, want := range cases {
		if got := wingetPackageArch(exe); got != want {
			t.Errorf("wingetPackageArch(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestWingetRuntimeDirPicksTheNewestOfTheSameArchitecture(t *testing.T) {
	apps := `C:\Program Files\WindowsApps\`
	folders := []string{
		apps + `Microsoft.VCLibs.140.00.UWPDesktop_14.0.9.0_x64__8wekyb3d8bbwe`,
		apps + `Microsoft.VCLibs.140.00.UWPDesktop_14.0.33728.0_x64__8wekyb3d8bbwe`,
		apps + `Microsoft.VCLibs.140.00.UWPDesktop_14.0.33810.0_x86__8wekyb3d8bbwe`,
		apps + `Microsoft.VCLibs.140.00.UWPDesktop_14.0.33519.0_arm64__8wekyb3d8bbwe`,
		// Another runtime package: its files have other names, winget cannot use it.
		apps + `Microsoft.VCLibs.140.00_14.0.99999.0_x64__8wekyb3d8bbwe`,
	}
	if got, want := wingetRuntimeDir("x64", folders), folders[1]; got != want {
		t.Errorf("x64: got %q want %q", got, want)
	}
	if got, want := wingetRuntimeDir("arm64", folders), folders[3]; got != want {
		t.Errorf("arm64: got %q want %q", got, want)
	}
	if got := wingetRuntimeDir("x64", folders[2:4]); got != "" {
		t.Errorf("no x64 runtime: got %q", got)
	}
	if got := wingetRuntimeDir("", folders); got != "" {
		t.Errorf("unknown architecture: got %q", got)
	}
}

func TestPathWithDirAddsTheFolderOnceAtTheEnd(t *testing.T) {
	dir := `C:\Program Files\WindowsApps\Microsoft.VCLibs.140.00.UWPDesktop_14.0.33728.0_x64__8wekyb3d8bbwe`
	got, changed := pathWithDir(`C:\Windows\system32;C:\Windows`, dir)
	if !changed || got != `C:\Windows\system32;C:\Windows;`+dir {
		t.Fatalf("got %q changed=%v", got, changed)
	}
	// Listed already, in another spelling: nothing to do.
	again, changed := pathWithDir(got+`;C:\Tools`, `c:\program files\windowsapps\MICROSOFT.VCLibs.140.00.UWPDesktop_14.0.33728.0_x64__8wekyb3d8bbwe\`)
	if changed || again != got+`;C:\Tools` {
		t.Fatalf("got %q changed=%v", again, changed)
	}
	if got, changed := pathWithDir("", dir); !changed || got != dir {
		t.Fatalf("empty PATH: got %q changed=%v", got, changed)
	}
	if got, changed := pathWithDir(`C:\Windows;`, dir); !changed || got != `C:\Windows;`+dir {
		t.Fatalf("PATH ending in a separator: got %q changed=%v", got, changed)
	}
	if got, changed := pathWithDir(`C:\Windows`, ""); changed || got != `C:\Windows` {
		t.Fatalf("no folder: got %q changed=%v", got, changed)
	}
}

func TestCompareDottedVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"14.0.33728.0", "14.0.9.0", 1},
		{"14.0.9.0", "14.0.33728.0", -1},
		{"14.0.33728.0", "14.0.33728.0", 0},
		{"14.0.33728", "14.0.33728.0", 0},
		{"15.0", "14.9.9.9", 1},
	} {
		if got := compareDottedVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestNewestWingetExe(t *testing.T) {
	apps := `C:\Program Files\WindowsApps\`
	old := apps + `Microsoft.DesktopAppInstaller_1.21.3482.0_x64__8wekyb3d8bbwe\winget.exe`
	current := apps + `Microsoft.DesktopAppInstaller_1.26.509.0_x64__8wekyb3d8bbwe\winget.exe`
	arm := apps + `Microsoft.DesktopAppInstaller_1.27.100.0_arm64__8wekyb3d8bbwe\winget.exe`
	nested := apps + `Microsoft.DesktopAppInstaller_1.26.509.0_x64__8wekyb3d8bbwe\WinGet\winget.exe`

	if got := newestWingetExe([]string{old, current, arm}, "x64"); got != current {
		t.Errorf("x64: got %q", got)
	}
	// The architecture of the agent wins over a newer package of another one.
	if got := newestWingetExe([]string{current, arm}, "arm64"); got != arm {
		t.Errorf("arm64: got %q", got)
	}
	// No package of this architecture: any is better than none.
	if got := newestWingetExe([]string{old, current}, "arm64"); got != current {
		t.Errorf("fallback: got %q", got)
	}
	if got := newestWingetExe([]string{nested}, "x64"); got != nested {
		t.Errorf("nested: got %q", got)
	}
	if got := newestWingetExe([]string{`C:\Tools\winget.exe`}, "x64"); got != "" {
		t.Errorf("not in a package folder: got %q", got)
	}
	if got := newestWingetExe(nil, "x64"); got != "" {
		t.Errorf("none: got %q", got)
	}
}

func TestMissingRuntimeHintFollowsWingetArch(t *testing.T) {
	if h := missingRuntimeHint("x64"); !strings.Contains(h, "vc-redist-x64 before") {
		t.Fatalf("x64: %q", h)
	}
	if h := missingRuntimeHint("arm64"); !strings.Contains(h, "for arm64") || strings.Contains(h, "put vc-redist-x64") {
		t.Fatalf("arm64: %q", h)
	}
}
