package catalog

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Plan is the guest catalog install document (schema guest-catalog-plan-v1).
type Plan struct {
	Version int    `json:"version"`
	Role    string `json:"role,omitempty"`
	Steps   []Step `json:"steps"`
}

// Step is one ordered catalog install action.
type Step struct {
	PackageID    string          `json:"package_id"`
	Provider     string          `json:"provider"`
	Install      json.RawMessage `json:"install"`
	ArtifactPath string          `json:"artifact_path,omitempty"`
}

// ValidatePlan checks plan document invariants shared by host and guest.
//
// Empty “steps“ is valid (ISO staging when installers are guest-apply only).
// A missing “steps“ array is not.
func ValidatePlan(plan Plan) error {
	if plan.Version != 1 {
		return fmt.Errorf("unsupported plan version: %d (expected 1)", plan.Version)
	}
	if plan.Steps == nil {
		return fmt.Errorf("plan missing steps array")
	}
	for i, step := range plan.Steps {
		if strings.TrimSpace(step.PackageID) == "" {
			return fmt.Errorf("steps[%d]: package_id required", i+1)
		}
		if strings.TrimSpace(step.Provider) == "" {
			return fmt.Errorf("steps[%d]: provider required", i+1)
		}
	}
	return nil
}
