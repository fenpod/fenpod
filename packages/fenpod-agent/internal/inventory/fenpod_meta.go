package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

type catalogPlanSummary struct {
	Path       string   `json:"path"`
	StepCount  int      `json:"step_count"`
	PackageIDs []string `json:"package_ids"`
	Role       string   `json:"role,omitempty"`
}

type catalogStepStatus struct {
	PackageID string `json:"package_id"`
	Status    string `json:"status"`
	Log       string `json:"log"`
}

func readJSONFile(path string) map[string]any {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	return doc
}

func isoPackageIDs() []string {
	doc := readJSONFile(filepath.Join(paths.ProvisioningRoot, "setupcomplete-host-packages.json"))
	if doc == nil {
		return nil
	}
	raw, ok := doc["package_ids"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func catalogPlans() []catalogPlanSummary {
	candidates := []string{
		filepath.Join(paths.LegacyFenpodRoot, "catalog-plan.json"),
		filepath.Join(paths.ProvisioningRoot, "catalog", "catalog-plan-initial.json"),
	}
	var out []catalogPlanSummary
	for _, p := range candidates {
		doc := readJSONFile(p)
		if doc == nil {
			continue
		}
		steps, _ := doc["steps"].([]any)
		ids := make([]string, 0, len(steps))
		for _, st := range steps {
			m, ok := st.(map[string]any)
			if !ok {
				continue
			}
			if pid, ok := m["package_id"].(string); ok && pid != "" {
				ids = append(ids, pid)
			}
		}
		role, _ := doc["role"].(string)
		out = append(out, catalogPlanSummary{
			Path:       p,
			StepCount:  len(steps),
			PackageIDs: ids,
			Role:       role,
		})
	}
	return out
}

func catalogStepsFromLogs() []catalogStepStatus {
	logs := []struct {
		path  string
		label string
	}{
		{filepath.Join(paths.LegacyFenpodRoot, "logs", "install-catalog-plan.log"), "guest-apply"},
		{paths.LegacyCatalogInitialLog, "setupcomplete-initial"},
	}
	seen := map[string]catalogStepStatus{}
	for _, lp := range logs {
		for pkg, status := range catalog.LogStepStatuses(lp.path) {
			if _, ok := seen[pkg]; ok {
				continue
			}
			seen[pkg] = catalogStepStatus{PackageID: pkg, Status: status, Log: lp.label}
		}
	}
	out := make([]catalogStepStatus, 0, len(seen))
	for _, v := range seen {
		out = append(out, v)
	}
	return out
}
