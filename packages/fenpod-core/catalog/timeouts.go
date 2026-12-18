package catalog

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Step time limits, shared by the guest (which enforces them per step) and the
// host (which adds them up to know how long a whole plan may take).
const (
	// DefaultInstallerTimeoutSec bounds a vendor installer (exe, msi, zip) when
	// install.timeout_seconds is omitted.
	DefaultInstallerTimeoutSec = 1200
	// DefaultPackageManagerTimeoutSec bounds one winget, choco or scoop package
	// when install.timeout_seconds is omitted. Without a limit a package manager
	// that hangs (an installer waiting on a desktop, a stalled download) blocks
	// the whole plan until the host gives up.
	DefaultPackageManagerTimeoutSec = 2700
)

// DefaultStepTimeoutSec is the time limit for a provider when the package sets
// none; 0 means the provider has no default limit.
func DefaultStepTimeoutSec(provider string) int {
	switch strings.TrimSpace(provider) {
	case "exe", "msi", "zip", "portable_zip":
		return DefaultInstallerTimeoutSec
	case "winget", "choco", "scoop", "choco_bootstrap", "scoop_bootstrap":
		return DefaultPackageManagerTimeoutSec
	default:
		return 0
	}
}

// StepTimeoutSec is the time limit of one plan step: install.timeout_seconds
// when set, the provider default otherwise.
func StepTimeoutSec(step Step) int {
	if sec := installTimeoutSeconds(step.Install); sec > 0 {
		return sec
	}
	return DefaultStepTimeoutSec(step.Provider)
}

// PlanTimeoutSec adds up the step limits of a plan. Steps without a limit count
// as unboundedSec.
func PlanTimeoutSec(plan Plan, unboundedSec int) int {
	total := 0
	for _, step := range plan.Steps {
		sec := StepTimeoutSec(step)
		if sec <= 0 {
			sec = unboundedSec
		}
		total += sec
	}
	return total
}

func installTimeoutSeconds(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var install map[string]any
	if err := json.Unmarshal(raw, &install); err != nil {
		return 0
	}
	switch v := install["timeout_seconds"].(type) {
	case float64:
		return int(v)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0
		}
		return n
	default:
		return 0
	}
}
