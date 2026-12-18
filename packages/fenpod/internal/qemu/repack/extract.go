package repack

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var darwinSkipTopLevel = map[string]bool{"boot.catalog": true}

// ExtractISOTree extracts a Windows install ISO into dest (hdiutil on Darwin, bsdtar elsewhere).
func ExtractISOTree(sourceISO, dest string) error {
	if !fileExists(sourceISO) {
		return fmt.Errorf("Windows ISO not found: %s", sourceISO)
	}
	if err := EnsureNotMounted(sourceISO); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	var lastErr error
	if runtime.GOOS == "darwin" {
		if err := extractISODarwin(sourceISO, dest); err == nil && HasWindowsInstallLayout(dest) {
			MakeTreeWritable(dest)
			_ = EnsureNopromptEFIBootImage(dest)
			return nil
		} else if err != nil {
			lastErr = err
		}
	}
	for _, extract := range []func(string, string) error{extractISOBsdtar, extractISO7z} {
		if err := extract(sourceISO, dest); err == nil && HasWindowsInstallLayout(dest) {
			MakeTreeWritable(dest)
			_ = EnsureNopromptEFIBootImage(dest)
			return nil
		} else if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return fmt.Errorf(
			"could not extract Windows install layout from %s: %w "+
				"(on macOS try ejecting the ISO; on Linux install bsdtar/libarchive or 7z)",
			filepath.Base(sourceISO), lastErr,
		)
	}
	return fmt.Errorf(
		"extracted tree from %s lacks Windows install layout (efi/microsoft/boot or sources/*.wim)",
		filepath.Base(sourceISO),
	)
}

func extractISODarwin(sourceISO, dest string) error {
	hdiutil, err := LookPath("hdiutil")
	if err != nil {
		return fmt.Errorf("hdiutil not found (required to read Windows ISO on macOS)")
	}
	mount := filepath.Join(dest, "..", "fenpod-hdiutil-mnt-"+filepath.Base(dest))
	mount, _ = filepath.Abs(mount)
	_ = os.RemoveAll(mount)
	if err := os.MkdirAll(mount, 0o755); err != nil {
		return err
	}
	defer func() {
		_ = RunCommand(hdiutil, "detach", mount, "-quiet")
		_ = os.RemoveAll(mount)
	}()
	if err := RunCommand(hdiutil, "attach", sourceISO, "-nobrowse", "-readonly", "-mountpoint", mount); err != nil {
		return fmt.Errorf("hdiutil attach: %w", err)
	}
	entries, err := os.ReadDir(mount)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || darwinSkipTopLevel[e.Name()] {
			continue
		}
		src := filepath.Join(mount, e.Name())
		dst := filepath.Join(dest, e.Name())
		if err := copyMountedEntry(src, dst); err != nil {
			return fmt.Errorf("could not copy %s from %s: %w", e.Name(), filepath.Base(sourceISO), err)
		}
	}
	return nil
}

func copyMountedEntry(src, dst string) error {
	if ditto, err := LookPath("ditto"); err == nil {
		return RunCommand(ditto, src, dst)
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return copyTree(src, dst)
	}
	return copyFile(src, dst)
}

func extractISOBsdtar(sourceISO, dest string) error {
	bsdtar, err := LookPath("bsdtar")
	if err != nil {
		return fmt.Errorf("bsdtar not found — %s", isoToolInstallHint())
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return RunCommand(bsdtar, "-xf", sourceISO, "-C", dest)
}

// extractISO7z reads UDF Windows ISOs when hdiutil/bsdtar cannot (common in
// headless/agent hosts where hdiutil attach returns "Device not configured").
func extractISO7z(sourceISO, dest string) error {
	z, err := lookPath7z()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return RunCommand(z, "x", "-y", "-o"+dest, sourceISO)
}

func lookPath7z() (string, error) {
	for _, name := range []string{"7z", "7zz"} {
		if p, err := LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("7z/7zz not found — %s", isoToolInstallHint())
}

// isoToolInstallHint tells the user how to install an ISO extractor on this OS.
func isoToolInstallHint() string {
	if runtime.GOOS == "darwin" {
		return "brew install libarchive p7zip"
	}
	return "install libarchive-tools (bsdtar) or 7zip, e.g. sudo apt install libarchive-tools p7zip-full, sudo dnf install bsdtar p7zip-plugins"
}
