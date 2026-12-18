package provision

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	uacDevPolicyRegKey      = `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	uacDevPolicyRegFilename = "uac-dev-never-notify.reg"
	uacDevPolicyJSONName    = "uac-dev-policy.json"
	uacDevPolicyApplyCMD    = "apply-uac-dev-policy.cmd"
	wuDeferRegKey           = `SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`
	wuDeferRegFilename      = "wu-defer-auto-update-dev.reg"
	wuDeferJSONName         = "wu-defer-auto-update-dev.json"
	wuDeferApplyCMD         = "apply-wu-defer-dev-policy.cmd"
)

func writeRegPolicy(staging, filename, applyCMD, jsonName, key, description string, values [][2]any) error {
	policyDir := filepath.Join(staging, "policy")
	if err := os.MkdirAll(policyDir, 0o755); err != nil {
		return err
	}
	lines := []string{
		"Windows Registry Editor Version 5.00",
		"",
		`[HKEY_LOCAL_MACHINE\` + key + `]`,
	}
	manifestValues := map[string]int{}
	for _, pair := range values {
		name := pair[0].(string)
		value := pair[1].(int)
		lines = append(lines, fmt.Sprintf(`"%s"=dword:%08x`, name, value))
		manifestValues[name] = value
	}
	reg := strings.Join(lines, "\r\n") + "\r\n"
	if err := os.WriteFile(filepath.Join(policyDir, filename), []byte(reg), 0o644); err != nil {
		return err
	}
	cmd := strings.Join([]string{
		"@echo off",
		"REM Fenpod dev policy (LOCAL SYSTEM). Generated at ISO build time.",
		`reg import "%~dp0` + filename + `"`,
		"exit /b %ERRORLEVEL%",
		"",
	}, "\r\n")
	if err := os.WriteFile(filepath.Join(policyDir, applyCMD), []byte(cmd), 0o644); err != nil {
		return err
	}
	manifest := map[string]any{
		"version":     1,
		"description": description,
		"hive":        "HKLM",
		"key":         key,
		"values":      manifestValues,
		"apply":       `policy\` + applyCMD,
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(policyDir, jsonName), append(raw, '\n'), 0o644)
}

func WriteUACPolicyToStaging(staging string) error {
	return writeRegPolicy(
		staging,
		uacDevPolicyRegFilename,
		uacDevPolicyApplyCMD,
		uacDevPolicyJSONName,
		uacDevPolicyRegKey,
		"Dev VM: never notify admins for UAC (ConsentPromptBehaviorAdmin=0, PromptOnSecureDesktop=0)",
		[][2]any{{"ConsentPromptBehaviorAdmin", 0}, {"PromptOnSecureDesktop", 0}},
	)
}

func WriteWUDeferPolicyToStaging(staging string) error {
	return writeRegPolicy(
		staging,
		wuDeferRegFilename,
		wuDeferApplyCMD,
		wuDeferJSONName,
		wuDeferRegKey,
		"Dev VM: defer automatic Windows Update until catalog completes (AUOptions=1 never check)",
		[][2]any{{"AUOptions", 1}},
	)
}
