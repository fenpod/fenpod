package unattend

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

const (
	StageCmdFilename       = "fenpod-stage.cmd"
	StagePs1Filename       = "Stage-FenpodProvisioning.ps1"
	EnableRDPCmdFilename   = "fenpod-enable-rdp.cmd"
	unattendCommandPathMax = 259
	installMediaLetters    = "D E F G H I J K L M N O P Q R S T U V W X Y"

	SpecializeSettingsMarker  = `<settings pass="specialize">`
	WindowsPESettingsMarker   = `<settings pass="windowsPE">`
	OOBESystemSettingsMarker  = `<settings pass="oobeSystem">`
	SetupComponentMarker      = `<component name="Microsoft-Windows-Setup"`
	ShellSetupComponentMarker = `<component name="Microsoft-Windows-Shell-Setup"`
)

const specializeTPMOrder5Close = "" +
	"                <RunAsynchronousCommand>\n" +
	"                    <Order>5</Order>\n" +
	`                    <Path>reg.exe ADD HKLM\SYSTEM\Setup\LabConfig /v BypassTPMCheck /t REG_DWORD /d 1 /f</Path>` + "\n" +
	"                    <Description>Windows 11 disable TPM check</Description>\n" +
	"                </RunAsynchronousCommand>\n" +
	"            </RunAsynchronous>"

const terminalServerDenyRegPath = "" +
	`reg.exe ADD HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server ` +
	`/v fDenyTSConnections /t REG_DWORD /d 0 /f`

var (
	newNetworkWindowOffNeedle = `HKLM\SYSTEM\CurrentControlSet\Control\Network\NewNetworkWindowOff`
	newNetworkWindowOffFixed  = `reg.exe ADD "HKLM\SYSTEM\CurrentControlSet\Control\Network\NewNetworkWindowOff" /f`
	pathTagRE                 = regexp.MustCompile(`(?s)<Path>(.*?)</Path>`)
	orderRE                   = regexp.MustCompile(`<Order>(\d+)</Order>`)
	componentAfterSettingsRE  = regexp.MustCompile(`(?i)</settings>\s*<component\b`)
)

func childCompletionRegCommandXML(order int) string {
	return "" +
		`                <RunSynchronousCommand wcm:action="add">` + "\n" +
		fmt.Sprintf("                    <Order>%d</Order>\n", order) +
		"                    <Description>" +
		"Fenpod: mark setup phase complete (avoids unexpected-reboot install loop)" +
		"</Description>\n" +
		`                    <Path>reg.exe ADD HKLM\SYSTEM\Setup\Status\ChildCompletion /v setup.exe /t REG_DWORD /d 3 /f</Path>` + "\n" +
		"                </RunSynchronousCommand>\n"
}

func runSynchronousWrapper(inner ...string) string {
	return "            <RunSynchronous>\n" + strings.Join(inner, "") + "            </RunSynchronous>"
}

func passRegionBounds(templateText, settingsMarker string) (start, end int, ok bool) {
	start = strings.Index(templateText, settingsMarker)
	if start < 0 {
		return 0, 0, false
	}
	next := strings.Index(templateText[start+len(settingsMarker):], `<settings pass="`)
	if next >= 0 {
		return start, start + len(settingsMarker) + next, true
	}
	return start, len(templateText), true
}

func passRegion(templateText, settingsMarker string) (string, bool) {
	start, end, ok := passRegionBounds(templateText, settingsMarker)
	if !ok {
		return "", false
	}
	return templateText[start:end], true
}

func injectChildCompletionInSetupComponent(templateText, settingsMarker string) string {
	start, end, ok := passRegionBounds(templateText, settingsMarker)
	if !ok {
		return templateText
	}
	region := templateText[start:end]
	if strings.Contains(region, "ChildCompletion") {
		return templateText
	}
	compIdx := strings.Index(region, SetupComponentMarker)
	if compIdx < 0 {
		return templateText
	}
	tagEnd := strings.Index(region[compIdx:], ">")
	if tagEnd < 0 {
		return templateText
	}
	insertAt := start + compIdx + tagEnd + 1
	runSync := runSynchronousWrapper(childCompletionRegCommandXML(1))
	return templateText[:insertAt] + "\n" + runSync + templateText[insertAt:]
}

func injectRunSyncAfterTPMTail(templateText, settingsMarker, runSyncBlock string) string {
	region, ok := passRegion(templateText, settingsMarker)
	if !ok {
		return templateText
	}
	tailRel := strings.Index(region, specializeTPMOrder5Close)
	if tailRel < 0 {
		return templateText
	}
	start := strings.Index(templateText, settingsMarker)
	absTail := start + tailRel
	needle := specializeTPMOrder5Close
	replacement := needle + "\n" + runSyncBlock
	return templateText[:absTail] + replacement + templateText[absTail+len(needle):]
}

func injectWindowsPEChildCompletion(templateText string) string {
	patched := injectChildCompletionInSetupComponent(templateText, WindowsPESettingsMarker)
	if patched != templateText {
		return patched
	}
	runSync := runSynchronousWrapper(childCompletionRegCommandXML(1))
	return injectRunSyncAfterTPMTail(templateText, WindowsPESettingsMarker, runSync)
}

func assertCommandPath(pathLine string) error {
	if len(pathLine) > unattendCommandPathMax {
		return fmt.Errorf(
			"unattend command Path exceeds %d characters (%d) — use %s on install media instead",
			unattendCommandPathMax, len(pathLine), StageCmdFilename,
		)
	}
	return nil
}

func cmdRunScriptFromInstallMediaPy(scriptName string) string {
	return `cmd.exe /c "for %d in (` + installMediaLetters + `) do @if exist %d:\` +
		scriptName + ` call %d:\` + scriptName + `"`
}

func specializeProvisioningStagePathLine() (string, error) {
	line := cmdRunScriptFromInstallMediaPy(StageCmdFilename)
	return line, assertCommandPath(line)
}

func specializeRDPAllowRegPathLine() (string, error) {
	return terminalServerDenyRegPath, assertCommandPath(terminalServerDenyRegPath)
}

func oobeProvisioningRetryPathLine() (string, error) {
	markerPath := env.ProvisioningGuestRootWin() + `\` + env.ProvisioningMarker()
	inner := cmdRunScriptFromInstallMediaPy(StageCmdFilename)
	innerBody := strings.TrimSuffix(strings.TrimPrefix(inner, `cmd.exe /c "`), `"`)
	line := fmt.Sprintf(`cmd.exe /c "if not exist %s %s"`, markerPath, innerBody)
	return line, assertCommandPath(line)
}

func oobeRunSetupCompletePathLine() (string, error) {
	cmd := env.ProvisioningGuestRootWin() + `\SetupComplete.cmd`
	line := fmt.Sprintf(`cmd.exe /c "if exist %s call %s"`, cmd, cmd)
	return line, assertCommandPath(line)
}

func oobeEnableRDPPathLine() (string, error) {
	onDisk := env.ProvisioningGuestRootWin() + `\` + EnableRDPCmdFilename
	inner := cmdRunScriptFromInstallMediaPy(EnableRDPCmdFilename)
	innerBody := strings.TrimSuffix(strings.TrimPrefix(inner, `cmd.exe /c "`), `"`)
	line := fmt.Sprintf(`cmd.exe /c "if exist %s call %s else %s"`, onDisk, onDisk, innerBody)
	return line, assertCommandPath(line)
}

func specializeRunSynchronousBlock(pathLine, dstSeg string) (string, error) {
	if err := assertCommandPath(pathLine); err != nil {
		return "", err
	}
	rdpLine, err := specializeRDPAllowRegPathLine()
	if err != nil {
		return "", err
	}
	return runSynchronousWrapper(
		childCompletionRegCommandXML(1),
		"                <RunSynchronousCommand wcm:action=\"add\">\n"+
			"                    <Order>2</Order>\n"+
			"                    <Description>"+
			fmt.Sprintf(
				`Fenpod: copy provisioning payload to C:\Provisioning\%s and install SetupComplete.cmd`+
					` (UAC policy in ISO policy\uac-dev-never-notify.reg)`,
				dstSeg,
			)+
			"</Description>\n"+
			"                    <Path>"+pathLine+"</Path>\n"+
			"                </RunSynchronousCommand>\n",
		"                <RunSynchronousCommand wcm:action=\"add\">\n"+
			"                    <Order>3</Order>\n"+
			"                    <Description>Fenpod: allow Remote Desktop (fDenyTSConnections=0)</Description>\n"+
			"                    <Path>"+rdpLine+"</Path>\n"+
			"                </RunSynchronousCommand>\n",
	), nil
}

func detectProcessorArchitecture(templateText, settingsMarker string) string {
	region, _ := passRegion(templateText, settingsMarker)
	if strings.Contains(region, `processorArchitecture="arm64"`) {
		return "arm64"
	}
	if strings.Contains(region, `processorArchitecture="amd64"`) {
		return "amd64"
	}
	return "arm64"
}

func terminalServicesXML(osArch string) string {
	return fmt.Sprintf(
		`        <component name="Microsoft-Windows-TerminalServices-LocalSessionManager"`+"\n"+
			`            processorArchitecture="%s" publicKeyToken="31bf3856ad364e35"`+"\n"+
			`            language="neutral" versionScope="nonSxS"`+"\n"+
			`            xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State">`+"\n"+
			`            <fDenyTSConnections>false</fDenyTSConnections>`+"\n"+
			`        </component>`+"\n",
		osArch,
	)
}

func injectTerminalServicesAllowRDP(templateText, settingsMarker string) string {
	start, end, ok := passRegionBounds(templateText, settingsMarker)
	if !ok {
		return templateText
	}
	region := templateText[start:end]
	if strings.Contains(region, "TerminalServices-LocalSessionManager") {
		return templateText
	}
	component := terminalServicesXML(detectProcessorArchitecture(templateText, settingsMarker))
	closeRel := strings.LastIndex(region, "</settings>")
	if closeRel < 0 {
		return templateText
	}
	insertAt := start + closeRel
	return templateText[:insertAt] + "\n" + component + templateText[insertAt:]
}

func firstLogonNextOrder(region string) int {
	flStart := strings.Index(region, "FirstLogonCommands")
	if flStart < 0 {
		return 1
	}
	flEnd := strings.Index(region[flStart:], "</FirstLogonCommands>")
	block := region[flStart:]
	if flEnd >= 0 {
		block = region[flStart : flStart+flEnd]
	}
	maxOrder := 0
	for _, m := range orderRE.FindAllStringSubmatch(block, -1) {
		n, _ := strconv.Atoi(m[1])
		if n > maxOrder {
			maxOrder = n
		}
	}
	return maxOrder + 1
}

func firstLogonCommandsXML(commands [][3]string) string {
	var body strings.Builder
	for _, c := range commands {
		body.WriteString("                <SynchronousCommand wcm:action=\"add\">\n")
		body.WriteString("                    <Order>" + c[0] + "</Order>\n")
		body.WriteString("                    <Description>" + c[1] + "</Description>\n")
		body.WriteString("                    <CommandLine>" + c[2] + "</CommandLine>\n")
		body.WriteString("                </SynchronousCommand>\n")
	}
	return "            <FirstLogonCommands>\n" + body.String() + "            </FirstLogonCommands>\n"
}

func injectFirstLogonSynchronousCommands(templateText string, regionStart int, region string, commands [][3]string) string {
	compIdx := strings.Index(region, ShellSetupComponentMarker)
	if compIdx < 0 {
		return templateText
	}
	nextOrder := firstLogonNextOrder(region)
	resolved := make([][3]string, len(commands))
	for i, c := range commands {
		order := c[0]
		if order == "" {
			order = strconv.Itoa(nextOrder + i)
		}
		resolved[i] = [3]string{order, c[1], c[2]}
	}
	if !strings.Contains(region, "FirstLogonCommands") {
		tagEnd := strings.Index(region[compIdx:], ">")
		if tagEnd < 0 {
			return templateText
		}
		insertAt := regionStart + compIdx + tagEnd + 1
		return templateText[:insertAt] + "\n" + firstLogonCommandsXML(resolved) + templateText[insertAt:]
	}
	if strings.Contains(region, "fenpod-enable-rdp") || strings.Contains(region, "Enable-FenpodRemoteDesktop") {
		return templateText
	}
	closeRel := strings.Index(region, "</FirstLogonCommands>")
	if closeRel < 0 {
		return templateText
	}
	var body strings.Builder
	for _, c := range resolved {
		body.WriteString("                <SynchronousCommand wcm:action=\"add\">\n")
		body.WriteString("                    <Order>" + c[0] + "</Order>\n")
		body.WriteString("                    <Description>" + c[1] + "</Description>\n")
		body.WriteString("                    <CommandLine>" + c[2] + "</CommandLine>\n")
		body.WriteString("                </SynchronousCommand>\n")
	}
	insertAt := regionStart + closeRel
	return templateText[:insertAt] + body.String() + templateText[insertAt:]
}

func patchFirstLogonRegAddNoPrompt(templateText string) string {
	// Rewrite FirstLogon reg add without /f so setup does not hang on overwrite.
	lower := strings.ToLower(templateText)
	needle := strings.ToLower(newNetworkWindowOffNeedle)
	idx := strings.Index(lower, needle)
	if idx < 0 {
		return templateText
	}
	// Find start of this reg.exe invocation
	start := strings.LastIndex(strings.ToLower(templateText[:idx]), "reg.exe")
	if start < 0 {
		return templateText
	}
	end := idx + len(newNetworkWindowOffNeedle)
	// Skip closing quote if present
	if end < len(templateText) && templateText[end] == '"' {
		end++
	}
	rest := strings.TrimLeft(templateText[end:], " \t")
	if strings.HasPrefix(strings.ToLower(rest), "/f") {
		return templateText
	}
	// Replace from start through the quoted path with fixed command
	quoteEnd := idx + len(newNetworkWindowOffNeedle)
	if quoteEnd < len(templateText) && templateText[quoteEnd] == '"' {
		quoteEnd++
	}
	return templateText[:start] + newNetworkWindowOffFixed + templateText[quoteEnd:]
}

func injectOOBEFirstLogonHooks(templateText string) (string, error) {
	start, end, ok := passRegionBounds(templateText, OOBESystemSettingsMarker)
	if !ok {
		return templateText, nil
	}
	region := templateText[start:end]
	retry, err := oobeProvisioningRetryPathLine()
	if err != nil {
		return "", err
	}
	setup, err := oobeRunSetupCompletePathLine()
	if err != nil {
		return "", err
	}
	rdp, err := oobeEnableRDPPathLine()
	if err != nil {
		return "", err
	}
	commands := [][3]string{
		{"", "Fenpod: stage provisioning from install USB if specialize missed", retry},
		{"", "Fenpod: run provisioning SetupComplete script (agent, drivers, catalog)", setup},
		{"", "Fenpod: enable Remote Desktop (firewall, NLA) for host RDP client", rdp},
	}
	return injectFirstLogonSynchronousCommands(templateText, start, region, commands), nil
}

// InjectSpecializeHooks injects ChildCompletion + provisioning staging into a bundled template.
func InjectSpecializeHooks(templateText string) (string, error) {
	patched := patchFirstLogonRegAddNoPrompt(templateText)
	patched = injectWindowsPEChildCompletion(patched)
	patched = injectChildCompletionInSetupComponent(patched, OOBESystemSettingsMarker)

	specializeStart := strings.Index(patched, SpecializeSettingsMarker)
	if specializeStart < 0 {
		return "", fmt.Errorf(`<settings pass="specialize"> not found — expected win_nt6_unattended.xml shape`)
	}
	specializeRegion := patched[specializeStart:]
	tailRel := strings.Index(specializeRegion, specializeTPMOrder5Close)
	if tailRel < 0 {
		return "", fmt.Errorf("specialize TPM RunAsynchronous tail not found — update specializeTPMOrder5Close")
	}
	pathLine, err := specializeProvisioningStagePathLine()
	if err != nil {
		return "", err
	}
	runSync, err := specializeRunSynchronousBlock(pathLine, env.ProvisioningDirSegment())
	if err != nil {
		return "", err
	}
	absTail := specializeStart + tailRel
	needle := specializeTPMOrder5Close
	replacement := needle + "\n" + runSync
	result := patched[:absTail] + replacement + patched[absTail+len(needle):]
	if result == patched {
		return "", fmt.Errorf("unattend injection replace failed unexpectedly")
	}
	result = injectTerminalServicesAllowRDP(result, SpecializeSettingsMarker)
	result = injectTerminalServicesAllowRDP(result, OOBESystemSettingsMarker)
	result, err = injectOOBEFirstLogonHooks(result)
	if err != nil {
		return "", err
	}
	if err := ValidateXML(result, ProfileStructure, "injected"); err != nil {
		return "", err
	}
	return result, nil
}

// AssertChildCompletion fails when WinPE/specialize miss ChildCompletion.
func AssertChildCompletion(templateText string) error {
	for _, marker := range []string{WindowsPESettingsMarker, SpecializeSettingsMarker} {
		region, ok := passRegion(templateText, marker)
		if !ok {
			return fmt.Errorf("unattend missing %s", marker)
		}
		if !strings.Contains(region, "ChildCompletion") {
			return fmt.Errorf("unattend missing ChildCompletion in %s", marker)
		}
	}
	return nil
}

// AssertXMLCommandPaths enforces Path length ≤ 259.
func AssertXMLCommandPaths(templateText string) error {
	for _, m := range pathTagRE.FindAllStringSubmatch(templateText, -1) {
		path := strings.TrimSpace(m[1])
		if len(path) > unattendCommandPathMax {
			snip := path
			if len(snip) > 80 {
				snip = snip[:80] + "..."
			}
			return fmt.Errorf("unattend <Path> exceeds %d chars (%d): %s", unattendCommandPathMax, len(path), snip)
		}
	}
	return nil
}
