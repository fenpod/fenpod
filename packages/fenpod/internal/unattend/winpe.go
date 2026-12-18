package unattend

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	windowsPESettingsRE = regexp.MustCompile(`(?m)(<settings pass="windowsPE">)\s*`)
	efiPartitionSizeRE  = regexp.MustCompile(`(?m)(<Type>EFI</Type>\s*<Size>)100(</Size>)`)
)

var defaultWinPEDriveLetters = func() []string {
	out := make([]string, 0, 6)
	for c := 'C'; c <= 'H'; c++ {
		out = append(out, string(c))
	}
	return out
}()

func virtioRel(osArch string) (viostor, netkvm string) {
	archDir := "amd64"
	if strings.EqualFold(osArch, "arm64") || strings.EqualFold(osArch, "aarch64") {
		archDir = "ARM64"
	}
	viostor = filepath.ToSlash(filepath.Join("viostor", "w11", archDir))
	netkvm = filepath.ToSlash(filepath.Join("NetKVM", "w11", archDir))
	return viostor, netkvm
}

func driverPathEntries(driveLetters []string, osArch string) string {
	viostor, netkvm := virtioRel(osArch)
	var b strings.Builder
	b.WriteString("            <DriverPaths>\n")
	key := 1
	for _, letter := range driveLetters {
		for _, rel := range []string{viostor, netkvm} {
			winPath := letter + ":\\" + strings.ReplaceAll(rel, "/", "\\")
			b.WriteString(fmt.Sprintf(
				`                <PathAndCredentials wcm:action="add" wcm:keyValue="%d">`+"\n", key,
			))
			b.WriteString("                    <Path>" + winPath + "</Path>\n")
			b.WriteString("                </PathAndCredentials>\n")
			key++
		}
	}
	b.WriteString("            </DriverPaths>")
	return b.String()
}

// PatchQEMUUEFIPartitionSize expands EFI partition from 100MB to efiSizeMB (default 260).
func PatchQEMUUEFIPartitionSize(templateText string, efiSizeMB int) string {
	if efiSizeMB <= 100 {
		return templateText
	}
	return efiPartitionSizeRE.ReplaceAllString(
		templateText,
		fmt.Sprintf(`${1}%d${2}`, efiSizeMB),
	)
}

// InjectQEMUWinPEVirtioDriverPaths inserts PnpCustomizationsWinPE before DiskConfiguration.
func InjectQEMUWinPEVirtioDriverPaths(templateText, osArch string) (string, error) {
	if strings.Contains(templateText, "Microsoft-Windows-PnpCustomizationsWinPE") {
		return templateText, nil
	}
	if osArch == "" {
		osArch = "arm64"
	}
	loc := windowsPESettingsRE.FindStringIndex(templateText)
	if loc == nil {
		return "", fmt.Errorf(`<settings pass="windowsPE"> not found in autounattend`)
	}
	driverPaths := driverPathEntries(defaultWinPEDriveLetters, osArch)
	block := "\n" +
		`        <component name="Microsoft-Windows-PnpCustomizationsWinPE"` + "\n" +
		fmt.Sprintf(`            processorArchitecture="%s"`+"\n", osArch) +
		`            publicKeyToken="31bf3856ad364e35" language="neutral"` + "\n" +
		`            versionScope="nonSxS"` + "\n" +
		`            xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State">` + "\n" +
		driverPaths + "\n" +
		"        </component>\n"
	insertAt := loc[1]
	return templateText[:insertAt] + block + templateText[insertAt:], nil
}
