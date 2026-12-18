package unattend

import (
	"fmt"
	"os"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

const AttendedBypassVersion = "fenpod-attended-bypass-v4"

var labConfigBypasses = [][2]string{
	{"BypassCPUCheck", "Windows 11 disable CPU check"},
	{"BypassRAMCheck", "Windows 11 disable RAM check"},
	{"BypassSecureBootCheck", "Windows 11 disable Secure Boot check"},
	{"BypassStorageCheck", "Windows 11 disable Storage check"},
	{"BypassTPMCheck", "Windows 11 disable TPM check"},
}

func runAsynchronousCommandsXML(startOrder int) string {
	var b strings.Builder
	b.WriteString("            <RunAsynchronous>\n")
	for i, pair := range labConfigBypasses {
		order := startOrder + i
		b.WriteString("                <RunAsynchronousCommand>\n")
		b.WriteString(fmt.Sprintf("                    <Order>%d</Order>\n", order))
		b.WriteString("                    <Path>" +
			fmt.Sprintf(`reg.exe ADD HKLM\SYSTEM\Setup\LabConfig /v %s /t REG_DWORD /d 1 /f`, pair[0]) +
			"</Path>\n")
		b.WriteString(fmt.Sprintf("                    <Description>%s</Description>\n", pair[1]))
		b.WriteString("                </RunAsynchronousCommand>\n")
	}
	b.WriteString("            </RunAsynchronous>\n")
	return b.String()
}

func baseAttendedBypassXML(osArch string) string {
	runAsync := runAsynchronousCommandsXML(1)
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" +
		fmt.Sprintf("<!-- %s: Win11 LabConfig bypasses only; OOBE stays manual. -->\n", AttendedBypassVersion) +
		`<unattend xmlns="urn:schemas-microsoft-com:unattend"` + "\n" +
		`    xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State">` + "\n" +
		`    <settings pass="windowsPE">` + "\n" +
		`        <component name="Microsoft-Windows-Setup"` + "\n" +
		fmt.Sprintf(`            processorArchitecture="%s"`+"\n", osArch) +
		`            publicKeyToken="31bf3856ad364e35" language="neutral"` + "\n" +
		`            versionScope="nonSxS">` + "\n" +
		runAsync +
		"        </component>\n" +
		"    </settings>\n" +
		`    <settings pass="specialize">` + "\n" +
		`        <component name="Microsoft-Windows-Deployment"` + "\n" +
		fmt.Sprintf(`            processorArchitecture="%s"`+"\n", osArch) +
		`            publicKeyToken="31bf3856ad364e35" language="neutral"` + "\n" +
		`            versionScope="nonSxS">` + "\n" +
		runAsync +
		"        </component>\n" +
		"    </settings>\n" +
		"</unattend>\n"
}

// BuildAttendedBypassAutounattend builds Win11 bypass-only Autounattend + WinPE virtio + provisioning hooks.
func BuildAttendedBypassAutounattend(osArch string) (string, error) {
	if osArch == "" {
		osArch = DefaultRenderParams().OSArch
	}
	text := baseAttendedBypassXML(osArch)
	patched, err := InjectQEMUWinPEVirtioDriverPaths(text, osArch)
	if err != nil {
		return "", err
	}
	patched = injectWindowsPEChildCompletion(patched)
	return InjectAttendedSpecializeProvisioning(patched)
}

// AssertAttendedBypassAutounattend fail-closes when attended ISO would automate install.
func AssertAttendedBypassAutounattend(templateText string) error {
	if !strings.Contains(templateText, AttendedBypassVersion) {
		return fmt.Errorf("attended bypass autounattend missing marker %q", AttendedBypassVersion)
	}
	for _, pair := range labConfigBypasses {
		if !strings.Contains(templateText, pair[0]) {
			return fmt.Errorf("attended bypass autounattend missing LabConfig %s", pair[0])
		}
	}
	for _, forbidden := range []string{"<ImageInstall>", "<DiskConfiguration>", "<UserAccounts>", "<LocalAccount "} {
		if strings.Contains(templateText, forbidden) {
			return fmt.Errorf("attended bypass autounattend must not contain %q (manual OOBE only)", forbidden)
		}
	}
	winpe, ok := passRegion(templateText, WindowsPESettingsMarker)
	if !ok || !strings.Contains(winpe, "ChildCompletion") {
		return fmt.Errorf("attended bypass autounattend missing ChildCompletion in windowsPE")
	}
	return nil
}

// WriteAttendedBypassAutounattend writes a validated attended bypass XML.
func WriteAttendedBypassAutounattend(path, osArch string) error {
	text, err := BuildAttendedBypassAutounattend(osArch)
	if err != nil {
		return err
	}
	if err := AssertAttendedBypassAutounattend(text); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

const attendedSpecializeRunAsyncClose = "            </RunAsynchronous>"

// InjectAttendedSpecializeProvisioning stages provisioning from install USB during specialize.
func InjectAttendedSpecializeProvisioning(templateText string) (string, error) {
	patched := injectWindowsPEChildCompletion(templateText)
	start, end, ok := passRegionBounds(patched, SpecializeSettingsMarker)
	if !ok {
		return "", fmt.Errorf("unattend missing %s", SpecializeSettingsMarker)
	}
	region := patched[start:end]
	rel := strings.LastIndex(region, attendedSpecializeRunAsyncClose)
	if rel < 0 {
		return "", fmt.Errorf("attended specialize RunAsynchronous block not found — cannot stage provisioning DVD")
	}
	pathLine, err := specializeProvisioningStagePathLine()
	if err != nil {
		return "", err
	}
	runSync, err := specializeRunSynchronousBlock(pathLine, env.ProvisioningDirSegment())
	if err != nil {
		return "", err
	}
	absInsert := start + rel + len(attendedSpecializeRunAsyncClose)
	result := patched[:absInsert] + "\n" + runSync + patched[absInsert:]
	if err := AssertChildCompletion(result); err != nil {
		return "", err
	}
	if err := AssertXMLCommandPaths(result); err != nil {
		return "", err
	}
	return result, nil
}
