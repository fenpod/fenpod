package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

const (
	ImageManifestJSONName    = "image-manifest.json"
	CatalogJSONName          = "fenpod-catalog.json"
	DemoMinimalStateFilename = "demo-minimal-windows.json"
)

func WindowsVMRelpath() string {
	return filepath.Join("packages", "windows-vm")
}

func ExtractInstallShieldRelpath() string {
	return filepath.Join("packages", "windows-vm", "contrib", "extract-installshield")
}

func harnessMarker(root string) string {
	return filepath.Join(root, WindowsVMRelpath(), ImageManifestJSONName)
}

func FindHarnessRootNear(start string) string {
	cur := start
	info, err := os.Stat(start)
	if err == nil && !info.IsDir() {
		cur = filepath.Dir(start)
	}
	for {
		if _, err := os.Stat(harnessMarker(cur)); err == nil {
			abs, err := filepath.Abs(cur)
			if err == nil {
				return abs
			}
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func HarnessRootFromEnv() string {
	for _, key := range []string{"FENPOD_HARNESS_ROOT", "FENPOD_REPO_ROOT", "FENPOD_ROOT"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		candidate, err := filepath.Abs(raw)
		if err != nil {
			continue
		}
		if _, err := os.Stat(harnessMarker(candidate)); err == nil {
			return candidate
		}
	}
	return ""
}

func ResolveHarnessRoot(start string) (string, error) {
	if fromEnv := HarnessRootFromEnv(); fromEnv != "" {
		return fromEnv, nil
	}
	if start == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = wd
	}
	if found := FindHarnessRootNear(start); found != "" {
		return found, nil
	}
	if packaged := RuntimeBesideBinary(); packaged != "" {
		return packaged, nil
	}
	if installed := InstalledRuntimeRoot(); installed != "" {
		return installed, nil
	}
	return "", fmt.Errorf(
		"could not locate harness root (expected packages/windows-vm/image-manifest.json); " +
			"install a release with install.sh --release or set FENPOD_HARNESS_ROOT",
	)
}

// executablePath is os.Executable; tests replace it.
var executablePath = os.Executable

// RuntimeBesideBinary returns <dir of the binary>/../share/fenpod/runtime when it holds
// a runtime bundle, else "". This is where a package manager (Homebrew, a distro
// package) puts the guest assets: next to the binary they were built with, so the
// two always match. It is looked up before the runtime that install.sh installs
// under $FENPOD_HOME, which may be of another version.
func RuntimeBesideBinary() string {
	exe, err := executablePath()
	if err != nil || exe == "" {
		return ""
	}
	// The binary on PATH is usually a link into the package's own folder.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	candidate, err := filepath.Abs(filepath.Join(filepath.Dir(exe), "..", "share", "fenpod", "runtime"))
	if err != nil {
		return ""
	}
	if _, err := os.Stat(harnessMarker(candidate)); err != nil {
		return ""
	}
	return candidate
}

// InstalledRuntimeRoot returns $FENPOD_HOME/runtime/current (default ~/.fenpod/runtime/current)
// when it holds a release runtime bundle (installed by install.sh --release), else "".
func InstalledRuntimeRoot() string {
	home := env.FenpodHome()
	if home == "" {
		return ""
	}
	candidate := filepath.Join(home, "runtime", "current")
	if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
		candidate = resolved
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(harnessMarker(abs)); err != nil {
		return ""
	}
	return abs
}

func HarnessRootFromVMDir(vmDir string) (string, error) {
	found := FindHarnessRootNear(vmDir)
	if found == "" {
		return "", fmt.Errorf("could not infer harness root from windows-vm directory: %s", vmDir)
	}
	return found, nil
}

func GuestRepoRelpathWin(repoRelative string) (string, error) {
	if filepath.IsAbs(repoRelative) {
		return "", fmt.Errorf("expected repo-relative path, got %s", repoRelative)
	}
	parts := strings.Split(filepath.ToSlash(repoRelative), "/")
	return strings.Join(parts, "\\"), nil
}

func GuestHTTPPath(repoRelative string) string {
	base := strings.TrimRight(env.GuestHarnessArtifactBase(), "/\\")
	rel := filepath.ToSlash(repoRelative)
	return base + "/" + strings.TrimPrefix(rel, "/")
}

func ProjectsDirFrom(repo string) string {
	return filepath.Join(repo, "projects")
}

func ProjectDirFrom(repo, name string) string {
	return filepath.Join(ProjectsDirFrom(repo), name)
}

func ProjectStatePathFrom(repo, projectName, filename string) string {
	if filename == "" {
		filename = "target.yaml"
	}
	return filepath.Join(ProjectDirFrom(repo, projectName), "state", filename)
}

func HostCatalogStagingDir(harnessRoot string) string {
	if raw := strings.TrimSpace(os.Getenv("FENPOD_CATALOG_STAGING_DIR")); raw != "" {
		abs, err := filepath.Abs(raw)
		if err == nil {
			return abs
		}
		return raw
	}
	abs, err := filepath.Abs(filepath.Join(harnessRoot, "bin", "catalog-staging"))
	if err != nil {
		return filepath.Join(harnessRoot, "bin", "catalog-staging")
	}
	return abs
}

func FenpodStateExamplesDirFrom(repo string) string {
	return filepath.Join(repo, "examples", "state")
}

func DemoMinimalWindowsStatePathFrom(repo string) string {
	return filepath.Join(FenpodStateExamplesDirFrom(repo), DemoMinimalStateFilename)
}

func ExtractInstallShieldDirFrom(repo string) string {
	return filepath.Join(repo, ExtractInstallShieldRelpath())
}

func FenpodHostCacheDirFrom(repo string) string {
	if env := strings.TrimSpace(os.Getenv("FENPOD_HOST_CACHE_ROOT")); env != "" {
		abs, err := filepath.Abs(env)
		if err == nil {
			return abs
		}
		return env
	}
	return filepath.Join(repo, ".cache", "fenpod")
}

func LastRunJSONPathFrom(repo string) string {
	return filepath.Join(FenpodHostCacheDirFrom(repo), "last-run.json")
}

func HostMirrorCacheDirFrom(repo string) string {
	if env := strings.TrimSpace(os.Getenv("FENPOD_HOST_MIRROR_DIR")); env != "" {
		abs, err := filepath.Abs(env)
		if err == nil {
			return abs
		}
		return env
	}
	return filepath.Join(FenpodHostCacheDirFrom(repo), "mirror")
}

func CatalogLocalPath(harnessRoot string) string {
	return filepath.Join(harnessRoot, WindowsVMRelpath(), CatalogJSONName)
}

func ImageManifestPath(harnessRoot string) string {
	return filepath.Join(harnessRoot, WindowsVMRelpath(), ImageManifestJSONName)
}

func RemoteCatalogCachePath(repo string) string {
	return filepath.Join(FenpodHostCacheDirFrom(repo), CatalogJSONName)
}

// QemuVMDir is ~/.fenpod/qemu/<vmName> (per-VM token, launch-spec, qcow2).
func QemuVMDir(vmName string) (string, error) {
	if strings.TrimSpace(vmName) == "" {
		return "", fmt.Errorf("vm name required")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".fenpod", "qemu", vmName), nil
}

func AllocateProjectDir(harnessRoot, preferredName string) (string, error) {
	slug := strings.TrimSpace(strings.ReplaceAll(preferredName, " ", "-"))
	slug = strings.ToLower(slug)
	if slug == "" {
		slug = "project"
	}
	var b strings.Builder
	for _, r := range slug {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slug = strings.Trim(b.String(), "-_")
	if slug == "" {
		slug = "project"
	}
	base := ProjectsDirFrom(harnessRoot)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	candidate := filepath.Join(base, slug)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate, nil
	}
	for n := 2; n < 1000; n++ {
		alt := filepath.Join(base, fmt.Sprintf("%s-%d", slug, n))
		if _, err := os.Stat(alt); os.IsNotExist(err) {
			return alt, nil
		}
	}
	return "", fmt.Errorf("no free project directory under %s for base name %q", base, slug)
}
