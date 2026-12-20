package repack

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// driverInfs maps each driver folder Windows Setup needs to its INF file.
func driverInfs() map[string]string {
	folders := driverTreeFolders()
	return map[string]string{folders[0]: "viostor.inf", folders[1]: "netkvm.inf"}
}

// missingDriverFiles lists what the two driver folders under treeRoot lack: the INF
// itself, or a file the INF names. Setup stops with 0x80070002 when an INF names a
// file that is not there, so an INF alone does not make a driver usable.
func missingDriverFiles(treeRoot string) []string {
	var missing []string
	infs := driverInfs()
	for _, folder := range driverTreeFolders() {
		for _, name := range missingInfFiles(filepath.Join(treeRoot, filepath.FromSlash(folder)), infs[folder]) {
			missing = append(missing, path.Join(folder, name))
		}
	}
	return missing
}

// missingInfFiles lists the files inf needs that are not in dir.
func missingInfFiles(dir, inf string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, inf))
	if err != nil {
		return []string{inf}
	}
	// Windows file names ignore case; the host file system may not.
	present := map[string]bool{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		present[strings.ToLower(e.Name())] = true
	}
	var missing []string
	for _, name := range infFiles(raw) {
		if !present[strings.ToLower(name)] {
			missing = append(missing, name)
		}
	}
	return missing
}

// infFiles returns the catalog and source files an INF names for the host's
// architecture. Files in a subfolder of the driver package are left out.
func infFiles(raw []byte) []string {
	// INF files are ANSI or UTF-16; the names are ASCII either way.
	text := string(bytes.ReplaceAll(raw, []byte{0}, nil))
	archSection := "sourcedisksfiles." + strings.ToLower(VirtioWinArchDir())
	var files []string
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, ";")
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.Trim(line, "[] \t"))
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch section {
		case "version":
			if strings.EqualFold(key, "CatalogFile") && value != "" {
				files = append(files, value)
			}
		case "sourcedisksfiles", archSection:
			fields := strings.Split(value, ",")
			if len(fields) > 1 && strings.TrimSpace(fields[1]) != "" {
				continue
			}
			files = append(files, strings.Trim(key, `"`))
		}
	}
	return files
}

// driverExtractor unpacks the driver folders of a virtio-win ISO into dest.
type driverExtractor struct {
	name string
	run  func(iso, dest string) error
}

// driverExtractors returns the extractors available on this machine, best first.
func driverExtractors() []driverExtractor {
	var out []driverExtractor
	if tool, err := LookPath("bsdtar"); err == nil {
		out = append(out, driverExtractor{"bsdtar", func(iso, dest string) error {
			// Whole driver folders: Windows 11 and Server files can be one file on the
			// ISO, which bsdtar restores as a hard link and so needs both folders.
			return RunCommand(tool, "-xf", iso, "-C", dest, "viostor", "NetKVM")
		}})
	}
	if tool, err := lookPath7z(); err == nil {
		out = append(out, driverExtractor{"7z", func(iso, dest string) error {
			return RunCommand(tool, append([]string{"x", "-y", "-o" + dest, iso}, driverTreeFolders()...)...)
		}})
	}
	if tool, err := LookPath("xorriso"); err == nil {
		out = append(out, driverExtractor{"xorriso", func(iso, dest string) error {
			args := []string{"-osirrox", "on", "-indev", iso}
			for _, folder := range driverTreeFolders() {
				args = append(args, "-extract", "/"+folder, filepath.Join(dest, filepath.FromSlash(folder)))
			}
			return RunCommand(tool, args...)
		}})
	}
	return out
}

// EnsureDriverTreeFromVirtioISO extracts viostor/NetKVM for the host arch into treeRoot.
// treeRoot changes only once a complete set was extracted, so a failed run cannot
// leave half a driver behind for the next one.
func EnsureDriverTreeFromVirtioISO(virtioISO, treeRoot string) (string, error) {
	if !fileExists(virtioISO) {
		return "", fmt.Errorf("virtio-win.iso not found: %s", virtioISO)
	}
	if driverTreeReady(treeRoot) {
		return treeRoot, nil
	}
	extractors := driverExtractors()
	if len(extractors) == 0 {
		return "", fmt.Errorf(
			"neither bsdtar nor 7z found — needed to extract virtio drivers from %s (%s)",
			virtioISO, isoToolInstallHint(),
		)
	}
	if err := os.MkdirAll(treeRoot, 0o755); err != nil {
		return "", err
	}
	var errs []error
	for _, ex := range extractors {
		err := extractDrivers(ex, virtioISO, treeRoot)
		if err == nil {
			return treeRoot, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", ex.name, err))
	}
	return "", fmt.Errorf("extract virtio drivers from %s: %w", virtioISO, errors.Join(errs...))
}

// extractDrivers unpacks with one extractor beside treeRoot, checks the result and
// moves the two driver folders into place.
func extractDrivers(ex driverExtractor, virtioISO, treeRoot string) error {
	stage, err := os.MkdirTemp(filepath.Dir(treeRoot), "fenpod-drivers-")
	if err != nil {
		return err
	}
	defer func() {
		MakeTreeWritable(stage) // ISO folders are read-only
		_ = os.RemoveAll(stage)
	}()
	if err := ex.run(virtioISO, stage); err != nil {
		return err
	}
	MakeTreeWritable(stage)
	if missing := missingDriverFiles(stage); len(missing) > 0 {
		return fmt.Errorf("virtio ISO lacks %s", strings.Join(missing, ", "))
	}
	for _, folder := range driverTreeFolders() {
		dst := filepath.Join(treeRoot, filepath.FromSlash(folder))
		MakeTreeWritable(dst)
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(stage, filepath.FromSlash(folder)), dst); err != nil {
			return err
		}
	}
	return nil
}
