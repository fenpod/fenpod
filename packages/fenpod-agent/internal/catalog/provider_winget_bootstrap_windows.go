//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	appInstallerBootstrapURL   = "https://aka.ms/getwinget"
	minAppInstallerBundleBytes = 1_000_000
	wingetResolveAttempts      = 8
	wingetResolveDelay         = 2 * time.Second
)

const psResolveWingetExe = `
$cmd = Get-Command winget.exe -ErrorAction SilentlyContinue
if ($cmd) { Write-Output $cmd.Source; exit 0 }
$candidates = @(
  (Join-Path $env:LOCALAPPDATA 'Microsoft\WindowsApps\winget.exe'),
  (Join-Path $env:ProgramFiles 'WindowsApps\Microsoft.DesktopAppInstaller_8wekyb3d8bbwe\winget.exe'),
  (Join-Path $env:ProgramFiles 'WindowsApps\Microsoft.DesktopAppInstaller_8wekyb3d8bbwe\WinGet\winget.exe')
)
foreach ($c in $candidates) {
  if ($c -and (Test-Path -LiteralPath $c)) { Write-Output $c; exit 0 }
}
$hit = @(Get-ChildItem -Path (Join-Path $env:ProgramFiles 'WindowsApps') -Filter winget.exe -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1)
if ($hit) { Write-Output $hit.FullName }
`

const psAppInstallerPresent = `
if (Get-AppxPackage -Name Microsoft.DesktopAppInstaller -ErrorAction SilentlyContinue) { Write-Output 'yes'; exit 0 }
$prov = @(Get-AppxProvisionedPackage -Online -ErrorAction SilentlyContinue | Where-Object {
  $_.DisplayName -like '*DesktopAppInstaller*' -or $_.PackageName -like '*DesktopAppInstaller*'
})
if ($prov.Count -gt 0) { Write-Output 'yes' }
`

// resolvedWinget remembers where winget.exe was last found. Looking it up starts a
// PowerShell process, which costs a second or two per package when repeated for
// every step of a plan.
var (
	resolvedWingetMu sync.Mutex
	resolvedWinget   string
)

// resolveWingetCommand returns the path of winget.exe ("" when it is not installed).
// A remembered path is reused while the file still exists; an App Installer update
// moves it, and then the lookup runs again.
func resolveWingetCommand() string {
	resolvedWingetMu.Lock()
	defer resolvedWingetMu.Unlock()
	if resolvedWinget != "" && fileExists(resolvedWinget) {
		return resolvedWinget
	}
	resolvedWinget = lookupWingetCommand()
	ensureWingetRuntimeOnPath(resolvedWinget)
	return resolvedWinget
}

// ensureWingetRuntimeOnPath lets a winget.exe started by its path find the
// Visual C++ runtime it needs (see winget_runtime.go). The agent's PATH is
// extended once, at its end; winget and nothing else needs the folder, and
// everything started later inherits it.
func ensureWingetRuntimeOnPath(wingetExe string) {
	arch := wingetPackageArch(wingetExe)
	if arch == "" {
		return
	}
	windowsApps := filepath.Join(os.Getenv("ProgramFiles"), "WindowsApps")
	folders, _ := filepath.Glob(filepath.Join(windowsApps, wingetRuntimePackage+"_*"))
	dir := wingetRuntimeDir(arch, folders)
	if dir == "" {
		return
	}
	if path, changed := pathWithDir(os.Getenv("PATH"), dir); changed {
		_ = os.Setenv("PATH", path)
	}
}

func lookupWingetCommand() string {
	// Cheap lookups first. Asking PowerShell (last) costs about two seconds: for a
	// service account it ends in a search through the whole WindowsApps folder.
	if commandExists("winget.exe") {
		path, err := exec.LookPath("winget.exe")
		if err == nil && fileExists(path) {
			return path
		}
	}
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		candidate := filepath.Join(local, "Microsoft", "WindowsApps", "winget.exe")
		if fileExists(candidate) {
			return candidate
		}
	}
	programFiles := strings.TrimSpace(os.Getenv("ProgramFiles"))
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	var found []string
	for _, pattern := range []string{
		filepath.Join(programFiles, "WindowsApps", appInstallerPackagePrefix+"*", "winget.exe"),
		filepath.Join(programFiles, "WindowsApps", appInstallerPackagePrefix+"*", "WinGet", "winget.exe"),
	} {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			if fileExists(match) {
				found = append(found, match)
			}
		}
	}
	if exe := newestWingetExe(found, wingetArchOfThisProcess()); exe != "" {
		return exe
	}
	return resolveWingetViaPowerShell()
}

// wingetArchOfThisProcess is the package architecture name of the agent's own build.
func wingetArchOfThisProcess() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "386":
		return "x86"
	default:
		return runtime.GOARCH
	}
}

func resolveWingetViaPowerShell() string {
	code, out, _ := runPowerShellCapture(context.Background(), psResolveWingetExe)
	if code != 0 {
		return ""
	}
	candidate := strings.TrimSpace(out)
	if fileExists(candidate) {
		return candidate
	}
	return ""
}

func appInstallerPresent() bool {
	// winget.exe on disk means the package is installed. Asking the package
	// database instead (Get-AppxProvisionedPackage) opens a DISM session, which
	// takes seconds and starts the Windows servicing stack on every plan.
	if resolveWingetCommand() != "" {
		return true
	}
	_, out, _ := runPowerShellCapture(context.Background(), psAppInstallerPresent)
	return strings.Contains(strings.ToLower(out), "yes")
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func waitResolveWinget(ctx context.Context, log func(string), progress func(string, string)) string {
	for attempt := 1; attempt <= wingetResolveAttempts; attempt++ {
		if exe := resolveWingetCommand(); exe != "" {
			return exe
		}
		if attempt < wingetResolveAttempts {
			msg := fmt.Sprintf("waiting for winget registration (%d/%d)", attempt, wingetResolveAttempts)
			progress("running", msg)
			log(msg)
			select {
			case <-ctx.Done():
				return ""
			case <-time.After(wingetResolveDelay):
			}
		}
	}
	return ""
}

func bootstrapAppInstaller(ctx context.Context, log func(string), progress func(string, string)) error {
	if exe := resolveWingetCommand(); exe != "" {
		log("winget already available: " + exe)
		progress("skipped", "winget already available")
		return nil
	}
	if appInstallerPresent() {
		log("App Installer package already registered — resolving winget.exe")
		progress("running", "App Installer present — resolving winget.exe")
		if exe := waitResolveWinget(ctx, log, progress); exe != "" {
			log("winget resolved after App Installer present: " + exe)
			return nil
		}
	}

	progress("running", "bootstrap App Installer (MSIX bundle)")
	dest := filepath.Join(os.TempDir(), "Microsoft.DesktopAppInstaller.msixbundle")
	log("App Installer bootstrap: " + appInstallerBootstrapURL + " -> " + dest)

	if err := downloadFile(ctx, appInstallerBootstrapURL, dest); err != nil {
		return fmt.Errorf("download App Installer bundle: %w", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		return fmt.Errorf("stat App Installer bundle: %w", err)
	}
	size := info.Size()
	log(fmt.Sprintf("App Installer bundle bytes: %d", size))
	progress("running", fmt.Sprintf("App Installer bundle downloaded (%d bytes)", size))
	if size < minAppInstallerBundleBytes {
		return fmt.Errorf("App Installer bootstrap download too small (%d bytes)", size)
	}

	destEsc := strings.ReplaceAll(dest, "'", "''")
	installPS := fmt.Sprintf(`
$ErrorActionPreference = 'Continue'
$dest = '%s'
Unblock-File -LiteralPath $dest -ErrorAction SilentlyContinue
$provisioned = $false
if (Get-Command Add-AppxProvisionedPackage -ErrorAction SilentlyContinue) {
  try {
    Add-AppxProvisionedPackage -Online -PackagePath $dest -SkipLicense -ErrorAction Stop | Out-Null
    $provisioned = $true
    Write-Output 'LOG: App Installer provisioned (machine scope)'
  } catch {
    Write-Output ('LOG: WARN Add-AppxProvisionedPackage failed: ' + $_.Exception.Message)
  }
}
if (-not $provisioned) {
  try {
    Add-AppxPackage -Path $dest -ForceUpdateFromAnyVersion -ErrorAction Stop | Out-Null
    Write-Output 'LOG: App Installer registered via Add-AppxPackage'
  } catch {
    Write-Output ('LOG: ERROR Add-AppxPackage failed: ' + $_.Exception.Message)
    exit 1
  }
}
if (Get-AppxPackage -Name Microsoft.DesktopAppInstaller -ErrorAction SilentlyContinue) { exit 0 }
$prov = @(Get-AppxProvisionedPackage -Online -ErrorAction SilentlyContinue | Where-Object {
  $_.DisplayName -like '*DesktopAppInstaller*' -or $_.PackageName -like '*DesktopAppInstaller*'
})
if ($prov.Count -gt 0) { exit 0 }
exit 1
`, destEsc)

	progress("running", "installing App Installer (provision + register)")
	code, output, runErr := runPowerShellCapture(ctx, installPS)
	logPowerShellOutput(log, "", output)
	if code != 0 {
		if runErr != nil {
			log("App Installer install PowerShell exit " + fmt.Sprint(code) + ": " + runErr.Error())
		}
		if !appInstallerPresent() {
			return fmt.Errorf("App Installer bootstrap exit %d (see catalog log for Add-Appx output)", code)
		}
		log("WARN: App Installer install returned exit " + fmt.Sprint(code) + " but package is present")
	}

	progress("running", "waiting for winget.exe after App Installer bootstrap")
	if exe := waitResolveWinget(ctx, log, progress); exe != "" {
		log("App Installer bootstrap ok (winget: " + exe + ")")
		progress("ok", "winget available: "+exe)
		return nil
	}
	if appInstallerPresent() {
		log("App Installer package present; winget.exe alias not ready yet (may need logoff/reboot)")
		progress("running", "App Installer present — winget alias pending")
		return nil
	}
	return fmt.Errorf("App Installer bootstrap finished but neither winget.exe nor App Installer package is available")
}

func wingetMsStoreTrustDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_WINGET_MSSTORE_TRUST")))
	return v == "0" || v == "false" || v == "no"
}

func wingetMsStoreTrustMarker() string {
	root := strings.TrimSpace(os.Getenv("ProgramData"))
	if root == "" {
		root = `C:\ProgramData`
	}
	return filepath.Join(root, "fenpod", "state", "winget-msstore-trust.ok")
}

func ensureWingetMsStoreTrust(ctx context.Context, wingetExe string, log func(string)) error {
	if wingetMsStoreTrustDisabled() || strings.TrimSpace(wingetExe) == "" {
		return nil
	}
	marker := wingetMsStoreTrustMarker()
	if fileExists(marker) {
		return nil
	}
	log("Enabling winget BypassCertificatePinningForMicrosoftStore (QEMU NAT / SSL inspection workaround)")
	code, err := runCmd(ctx, wingetExe, "settings", "--enable", "BypassCertificatePinningForMicrosoftStore")
	if !IsSuccess(code) {
		if err != nil {
			return fmt.Errorf("winget msstore trust settings exit %d: %w", code, err)
		}
		return fmt.Errorf("winget msstore trust settings exit %d", code)
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("ok\n"), 0o644)
}

var (
	wingetDownloaderOnce sync.Once
)

// ensureWingetDirectDownloader makes the service account's winget download
// installers directly instead of through Delivery Optimization (see
// wingetDirectDownloader). Once per agent run; a failure only costs speed.
func ensureWingetDirectDownloader(ctx context.Context, wingetExe string, log func(string)) {
	value, manage := wingetDownloaderChoice(os.Getenv("FENPOD_WINGET_DOWNLOADER"))
	if !manage || strings.TrimSpace(wingetExe) == "" {
		return
	}
	wingetDownloaderOnce.Do(func() {
		exportCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(exportCtx, wingetExe, "settings", "export").Output()
		if err != nil {
			log("winget: could not read the settings location (" + err.Error() + ") — keeping the default downloader")
			return
		}
		path := wingetSettingsFileFromExport(string(out))
		if path == "" {
			return
		}
		force := strings.TrimSpace(os.Getenv("FENPOD_WINGET_DOWNLOADER")) != ""
		changed, err := applyWingetDownloader(path, value, force)
		if err != nil {
			log("winget: could not set the downloader in " + path + ": " + err.Error())
			return
		}
		if changed {
			log("winget: downloads use the direct downloader (" + value + ") instead of Delivery Optimization")
		}
	})
}
