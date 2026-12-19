package catalog

import (
	"path/filepath"
	"strconv"
	"strings"
)

// winget.exe is part of the App Installer package and needs the Visual C++
// runtime of the VCLibs package that App Installer depends on. Started through
// its package (a signed-in user's "winget" command) Windows provides those
// files. Started by its path, as a service account has to, Windows looks for
// them like for any program: next to the exe, in System32, on PATH. A fresh
// Windows has them in neither, and winget ends at once with 0xC0000135 (a
// needed file was not found) unless the Visual C++ redistributable happens to
// be installed. Putting the VCLibs folder on PATH makes winget work either way.

const (
	appInstallerPackagePrefix = "Microsoft.DesktopAppInstaller_"
	wingetRuntimePackage      = "Microsoft.VCLibs.140.00.UWPDesktop"
)

// wingetPackageArch returns the architecture in the App Installer folder that
// holds wingetExe ("x64", "arm64"), or "" when winget is not started from one.
// A package folder is named Name_Version_Arch_ResourceId_PublisherId.
func wingetPackageArch(wingetExe string) string {
	for dir := filepath.Dir(winPath(wingetExe)); ; dir = filepath.Dir(dir) {
		base := filepath.Base(dir)
		if strings.HasPrefix(base, appInstallerPackagePrefix) {
			parts := strings.Split(base, "_")
			if len(parts) >= 3 {
				return strings.ToLower(parts[2])
			}
			return ""
		}
		if parent := filepath.Dir(dir); parent == dir || base == "." || base == "" {
			return ""
		}
	}
}

// wingetRuntimeDir picks, among the folders of the WindowsApps directory, the
// newest VCLibs runtime package of the given architecture. "" when there is none.
func wingetRuntimeDir(arch string, windowsAppsFolders []string) string {
	if arch == "" {
		return ""
	}
	best, bestVersion := "", ""
	for _, dir := range windowsAppsFolders {
		parts := strings.Split(filepath.Base(winPath(dir)), "_")
		if len(parts) < 3 || parts[0] != wingetRuntimePackage || !strings.EqualFold(parts[2], arch) {
			continue
		}
		if best == "" || compareDottedVersions(parts[1], bestVersion) > 0 {
			best, bestVersion = dir, parts[1]
		}
	}
	return best
}

// newestWingetExe picks among winget.exe files in App Installer package folders
// the one of the newest package, preferring the given architecture.
func newestWingetExe(candidates []string, arch string) string {
	best, bestVersion, bestMatches := "", "", false
	for _, exe := range candidates {
		version, matches := "", false
		for dir := filepath.Dir(winPath(exe)); ; dir = filepath.Dir(dir) {
			base := filepath.Base(dir)
			if strings.HasPrefix(base, appInstallerPackagePrefix) {
				if parts := strings.Split(base, "_"); len(parts) >= 3 {
					version, matches = parts[1], strings.EqualFold(parts[2], arch)
				}
				break
			}
			if parent := filepath.Dir(dir); parent == dir || base == "." || base == "" {
				break
			}
		}
		if version == "" {
			continue
		}
		better := best == "" ||
			(matches && !bestMatches) ||
			(matches == bestMatches && compareDottedVersions(version, bestVersion) > 0)
		if better {
			best, bestVersion, bestMatches = exe, version, matches
		}
	}
	return best
}

// compareDottedVersions orders versions such as 14.0.33728.0 by their numbers.
func compareDottedVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// pathWithDir adds dir at the end of a PATH value: files in System32 and in the
// folders already listed keep winning. changed is false when dir is listed.
func pathWithDir(path, dir string) (out string, changed bool) {
	if dir == "" {
		return path, false
	}
	for _, entry := range strings.Split(path, ";") {
		if strings.EqualFold(strings.TrimRight(strings.TrimSpace(entry), `\`), strings.TrimRight(dir, `\`)) {
			return path, false
		}
	}
	if path == "" || strings.HasSuffix(path, ";") {
		return path + dir, true
	}
	return path + ";" + dir, true
}

// winPath lets the path helpers above work on Windows paths on any platform.
func winPath(p string) string {
	return filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
}

// missingRuntimeHint says which Visual C++ runtime winget needs for its own
// architecture: the x64 runtime does not help a native ARM64 winget.
func missingRuntimeHint(arch string) string {
	switch arch {
	case "x64", "":
		return "Its Visual C++ runtime is missing: put vc-redist-x64 before the first winget package"
	default:
		return "Its Visual C++ runtime for " + arch + " (Microsoft.VCLibs.140.00.UWPDesktop, " + arch + ") is missing: install it before the first winget package; vc-redist-x64 does not help an " + arch + " winget"
	}
}
