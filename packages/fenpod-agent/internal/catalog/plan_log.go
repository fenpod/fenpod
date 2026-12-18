package catalog

import (
	"os"
	"strings"
)

// PlanLogOutcome summarizes a catalog plan install log file.
type PlanLogOutcome struct {
	Status string
	Detail string
}

// InterpretPlanInstallLog classifies catalog plan log contents.
func InterpretPlanInstallLog(text string) PlanLogOutcome {
	if strings.TrimSpace(text) == "" {
		return PlanLogOutcome{Status: "missing", Detail: "log file not found"}
	}
	success := []string{
		"Empty plan  - nothing to install",
		"Empty plan - nothing to install",
		"Catalog plan complete",
		"catalog plan finished OK",
		"all steps OK",
		"empty plan - nothing to install",
		"catalog plan complete",
	}
	for _, pat := range success {
		if strings.Contains(text, pat) {
			return PlanLogOutcome{Status: "ok", Detail: pat}
		}
	}
	if strings.Contains(text, "catalog plan loaded (0 step") {
		return PlanLogOutcome{Status: "ok", Detail: "empty catalog plan loaded"}
	}
	if strings.Contains(text, "exit 301") || strings.Contains(text, "reboot deferred") || strings.Contains(text, "Catalog plan done; reboot required") {
		return PlanLogOutcome{Status: "deferred", Detail: "reboot deferred during catalog plan"}
	}
	if strings.Contains(text, "catalog step(s) failed") || strings.Contains(text, "ERROR ") {
		return PlanLogOutcome{Status: "failed", Detail: "catalog plan log contains errors"}
	}
	if strings.Contains(text, "catalog plan loaded") {
		return PlanLogOutcome{Status: "incomplete", Detail: "catalog plan started but no completion marker"}
	}
	return PlanLogOutcome{Status: "incomplete", Detail: "unrecognized catalog plan log"}
}

// PlanLogOutcomeFromFile reads and classifies a catalog plan log path.
func PlanLogOutcomeFromFile(logPath string) PlanLogOutcome {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return PlanLogOutcome{Status: "missing", Detail: "log file not found"}
	}
	return InterpretPlanInstallLog(string(raw))
}
