package observability

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const GuestToHostJSONL = "guest-to-host.jsonl"

func AgentDebugUIURL(host string, port int) string {
	return strings.TrimRight(env.AgentBaseURL(host, port), "/") + "/ui/login"
}

func ResolveUILogPath(harnessRoot string) string {
	if harnessRoot == "" {
		return ""
	}
	return filepath.Join(paths.FenpodHostCacheDirFrom(harnessRoot), "ui.log")
}

type FailureReport struct {
	Headline             string
	Errors               []string
	Details              []string
	HarnessRoot          string
	Project              *project.Project
	IncludeGuestLogHints bool
}

// FormatOperationFailure builds the actionable failure lines (G14: nested errors + log paths + /ui/).
func FormatOperationFailure(r FailureReport) []string {
	var lines []string
	lines = append(lines, strings.TrimRight(r.Headline, " \t\n"))
	seen := map[string]bool{}
	for _, raw := range r.Errors {
		line := strings.TrimSpace(raw)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, "  • "+line)
	}
	for _, raw := range r.Details {
		if line := strings.TrimSpace(raw); line != "" {
			lines = append(lines, line)
		}
	}
	if ui := ResolveUILogPath(r.HarnessRoot); ui != "" {
		lines = append(lines, "Operational log: "+ui)
	}
	if r.IncludeGuestLogHints {
		lines = append(lines, "Agent debug UI: "+AgentDebugUIURL("", 0))
		lines = append(lines, GuestLoggingHintLines(r.HarnessRoot, r.Project)...)
		lines = append(lines, "Bundle logs: fenpod diagnose --project .")
	}
	return lines
}

func GuestLoggingHintLines(harnessRoot string, proj *project.Project) []string {
	var lines []string
	lines = append(lines,
		"Host snapshot:  fenpod guest-logs --all",
		"Host follow:    fenpod guest-logs --all --follow",
		"Host list:      fenpod guest-logs --list",
		`Guest (RDP):    & C:\ProgramData\fenpod\scripts\Tail-FenpodGuestLogs.ps1 -All -Follow`,
		`Guest progress: C:\ProgramData\fenpod\logs\fenpod-progress.log`,
		`Guest JSONL:    C:\ProgramData\fenpod\progress\guest-to-host.jsonl`,
	)
	if ui := ResolveUILogPath(harnessRoot); ui != "" {
		lines = append(lines, "CLI operational log: "+ui)
	}
	if audit := ResolveGuestControlLogPath(harnessRoot); audit != "" {
		lines = append(lines, "Guestcontrol audit (NDJSON): "+audit)
	}
	if runs := ResolveGuestRunsLogPath(harnessRoot); runs != "" {
		lines = append(lines, "Guest run journal: "+runs)
	}
	if proj != nil {
		ws := proj.WorkspaceRoot
		lines = append(lines,
			fmt.Sprintf("Guest progress: %s", filepath.Join(ws, ".fenpod", "progress", GuestToHostJSONL)),
			fmt.Sprintf("Last diagnostics bundle: %s", filepath.Join(ws, ".fenpod", "guest-diagnostics", "latest.log")),
			fmt.Sprintf("Last catalog log snapshot: %s", filepath.Join(ws, ".fenpod", "guest-catalog-run.log")),
		)
	}
	return lines
}

// PersistDiagnosticBundle writes a host-side diagnostics latest.log under the project workspace.
func PersistDiagnosticBundle(proj *project.Project, harnessRoot, title string, returnCode int, sections map[string]string) (string, error) {
	if proj == nil {
		return "", fmt.Errorf("project required")
	}
	stamp := time.Now().UTC().Format("2006-01-02 15:04:05 UTC")
	var b strings.Builder
	fmt.Fprintf(&b, "# guest diagnostics · %s\n", stamp)
	fmt.Fprintf(&b, "title=%s\n", title)
	fmt.Fprintf(&b, "returncode=%d\n", returnCode)
	for label, body := range sections {
		if strings.TrimSpace(body) == "" {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n%s\n", label, strings.TrimSpace(body))
	}
	body := b.String()
	dir := filepath.Join(proj.WorkspaceRoot, ".fenpod", "guest-diagnostics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	latest := filepath.Join(dir, "latest.log")
	if err := os.WriteFile(latest, []byte(body), 0o644); err != nil {
		return "", err
	}
	if harnessRoot != "" {
		cache := filepath.Join(paths.FenpodHostCacheDirFrom(harnessRoot), "guest-diagnostics-latest.log")
		_ = os.MkdirAll(filepath.Dir(cache), 0o755)
		_ = os.WriteFile(cache, []byte(body), 0o644)
	}
	return latest, nil
}

// PrintOperationFailure writes FormatOperationFailure lines to stderr and ui.log.
func PrintOperationFailure(r FailureReport) {
	lines := FormatOperationFailure(r)
	for _, line := range lines {
		fmt.Fprintln(os.Stderr, line)
	}
	AppendUILogLines(r.HarnessRoot, lines)
}
