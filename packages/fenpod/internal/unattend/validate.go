package unattend

import (
	"fmt"
	"os"
	"strings"
)

// Profile selects validation strictness.
type Profile string

const (
	ProfileStructure    Profile = "structure"
	ProfileQEMUInstall  Profile = "qemu_install"
	ProfileQEMUAttended Profile = "qemu_attended"
)

// ValidateXML validates Autounattend content for the given profile.
func ValidateXML(text string, profile Profile, source string) error {
	if source == "" {
		source = "autounattend.xml"
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "<unattend") || !strings.Contains(lower, "</unattend>") {
		return fmt.Errorf("%s: missing <unattend> document root", source)
	}
	if err := assertDocumentStructure(text); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	if profile == ProfileStructure {
		return nil
	}
	if HasPlaceholders(text) {
		found := placeholderRE.FindAllString(text, 5)
		return fmt.Errorf("%s: unresolved @@FENPOD_*@@ tokens (e.g. %s) — run unattend render",
			source, strings.Join(found, ", "))
	}
	if err := AssertChildCompletion(text); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	if err := AssertXMLCommandPaths(text); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	if profile == ProfileQEMUInstall {
		if !strings.Contains(text, `C:\viostor`) && !strings.Contains(text, `C:\\viostor`) {
			// WinPE paths use C:\viostor\w11\...
			if !strings.Contains(text, "viostor") {
				return fmt.Errorf("%s: missing WinPE viostor DriverPaths (run qemu-winpe inject)", source)
			}
		}
		if !strings.Contains(text, "Microsoft-Windows-PnpCustomizationsWinPE") {
			return fmt.Errorf("%s: missing Microsoft-Windows-PnpCustomizationsWinPE", source)
		}
		if !strings.Contains(text, "ImageInstall") {
			return fmt.Errorf("%s: missing ImageInstall", source)
		}
	}
	return nil
}

// ValidatePath reads and validates a file.
func ValidatePath(path string, profile Profile) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Autounattend file not found: %s", path)
	}
	return ValidateXML(string(raw), profile, path)
}

func assertDocumentStructure(templateText string) error {
	if idx := strings.LastIndex(templateText, "</unattend>"); idx >= 0 {
		trailing := strings.TrimSpace(templateText[idx+len("</unattend>"):])
		if trailing != "" {
			return fmt.Errorf("unattend has content after </unattend> (invalid XML document)")
		}
	}
	for _, marker := range []string{WindowsPESettingsMarker, SpecializeSettingsMarker, OOBESystemSettingsMarker} {
		start, end, ok := passRegionBounds(templateText, marker)
		if !ok {
			continue
		}
		between := templateText[start:end]
		if componentAfterSettingsRE.MatchString(between) {
			return fmt.Errorf("unattend has <component> outside %s (must be inside that pass)", marker)
		}
	}
	return nil
}
