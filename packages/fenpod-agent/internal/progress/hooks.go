package progress

import (
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
)

// HookProgressEnabled reports whether the agent should POST progress for this job.
// PowerShell catalog scripts already POST via Write-FenpodProgress.ps1; enabling
// hooks as well duplicates events (progress "loops" on the host TUI).
func HookProgressEnabled(req jobs.CreateRequest) bool {
	if len(req.Command) == 0 {
		return false
	}
	if v, ok := req.Env["FENPOD_AGENT_HOOK_PROGRESS"]; ok {
		v = strings.TrimSpace(strings.ToLower(v))
		return v == "1" || v == "true" || v == "yes"
	}
	exe := strings.ToLower(filepath.Base(req.Command[0]))
	switch exe {
	case "powershell.exe", "pwsh.exe", "powershell", "pwsh":
		return false
	}
	return true
}
