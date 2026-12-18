package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func RequiredStagingFiles() []string {
	return []string{
		"SetupComplete.cmd",
		env.AgentExeName(),
		env.ProvisioningMarker(),
		"policy/uac-dev-never-notify.reg",
		"catalog/catalog-plan-initial.json",
		"catalog/catalog-plan-additional.json",
	}
}

func WriteSetupCompleteAgentCMD(staging string) error {
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	agent := env.AgentExeName()
	root := env.ProvisioningGuestRootWin()
	lines := []string{
		"@echo off",
		"setlocal",
		"REM Runs as LOCAL SYSTEM - fenpod-agent bootstrap (no PowerShell orchestration).",
		`set "ROOT=` + root + `"`,
		`set "AGENT=%ROOT%\` + agent + `"`,
		`if not exist "%AGENT%" (`,
		"  echo fenpod-agent.exe missing at %AGENT%>&2",
		"  exit /b 1",
		")",
		`"%AGENT%" bootstrap --provisioning-root "%ROOT%" --config "%ROOT%\config.json" --token "%ROOT%\token.txt" --install-service --service-name FenpodAgent`,
		"exit /b %ERRORLEVEL%",
		"",
	}
	return os.WriteFile(filepath.Join(staging, "SetupComplete.cmd"), []byte(strings.Join(lines, "\n")), 0o644)
}

func ValidateProvisioningStaging(staging string) (ok bool, errors []string) {
	st, err := os.Stat(staging)
	if err != nil || !st.IsDir() {
		return false, []string{"Staging directory missing: " + staging}
	}
	for _, rel := range RequiredStagingFiles() {
		path := filepath.Join(staging, filepath.FromSlash(rel))
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			errors = append(errors, "Missing required staging file: "+rel)
		}
	}
	setupCmd := filepath.Join(staging, "SetupComplete.cmd")
	if raw, err := os.ReadFile(setupCmd); err == nil {
		text := string(raw)
		agent := env.AgentExeName()
		if !strings.Contains(text, agent) || !strings.Contains(strings.ToLower(text), "bootstrap") {
			errors = append(errors, "SetupComplete.cmd does not invoke "+agent+" bootstrap")
		}
	}
	return len(errors) == 0, errors
}

func ParseSetupCompleteLog(text string) (status string, issues []string) {
	stripped := strings.TrimSpace(text)
	if stripped == "" {
		return "missing", nil
	}
	var lines []string
	for _, ln := range strings.Split(stripped, "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			lines = append(lines, ln)
		}
	}
	var errLines []string
	for _, ln := range lines {
		if strings.Contains(ln, " ERR ") || strings.HasPrefix(ln, "ERR ") ||
			strings.Contains(ln, "catalog-plan-initial exit ") ||
			strings.Contains(ln, "reg import UAC policy exit ") {
			errLines = append(errLines, ln)
		}
	}
	hasOK := false
	hasStart := false
	for _, ln := range lines {
		if strings.Contains(ln, "fenpod-setupcomplete ok") {
			hasOK = true
		}
		if strings.Contains(ln, "fenpod-setupcomplete start") {
			hasStart = true
		}
	}
	if hasOK && len(errLines) == 0 {
		return "ok", nil
	}
	if len(errLines) > 0 {
		return "failed", errLines
	}
	if hasStart {
		return "incomplete", []string{"SetupComplete started but did not finish with 'fenpod-setupcomplete ok'"}
	}
	return "unknown", []string{"SetupComplete log present but no recognizable completion marker"}
}

func ParseAgentReadyJSON(text string) (status string, errs []string) {
	stripped := strings.TrimSpace(text)
	if stripped == "" {
		return "missing", nil
	}
	var data any
	if err := json.Unmarshal([]byte(stripped), &data); err != nil {
		return "unknown", []string{"ready.json is not valid JSON"}
	}
	obj, ok := data.(map[string]any)
	if !ok {
		return "unknown", []string{"ready.json must be a JSON object"}
	}
	if obj["ready"] == true {
		return "ok", nil
	}
	return "failed", []string{"ready.json ready!=true"}
}

func ResolveSetupCompleteLog(entries [][2]string) (path, body, status string, issues []string) {
	rank := map[string]int{"ok": 0, "unknown": 1, "incomplete": 2, "failed": 3, "missing": 4}
	bestPath := env.ProvisioningGuestRootWin() + `\setupcomplete.log`
	bestText := ""
	bestStatus := "missing"
	var bestIssues []string
	for _, e := range entries {
		p, body := e[0], e[1]
		if strings.TrimSpace(body) == "" {
			continue
		}
		st, iss := ParseSetupCompleteLog(body)
		if st == "ok" {
			return p, body, st, iss
		}
		if rank[st] < rank[bestStatus] {
			bestPath, bestText, bestStatus, bestIssues = p, body, st, iss
		}
	}
	return bestPath, bestText, bestStatus, bestIssues
}
