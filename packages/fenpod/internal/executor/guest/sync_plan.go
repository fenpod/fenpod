package guest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
)

// SyncPlanOptions controls rebuild of host `.fenpod/guest-catalog-plan.json`.
type SyncPlanOptions struct {
	Project      *project.Project
	StatePath    string // optional override; default ResolveStatePath
	PreferRemote bool
}

// SyncGuestCatalogPlan rebuilds the host guest catalog plan from project state
// (Python provisioning_ux.rebuild_guest_additional_plan / sync_guest_catalog_plan_for_apply).
func SyncGuestCatalogPlan(opts SyncPlanOptions) (path string, stepCount int, err error) {
	if opts.Project == nil {
		return "", 0, fmt.Errorf("project required to sync guest catalog plan")
	}
	proj := opts.Project
	statePath := opts.StatePath
	if statePath == "" {
		statePath = state.ResolveStatePath(*proj)
	}
	if statePath == "" {
		return "", 0, fmt.Errorf("no state file for project %s", proj.WorkspaceRoot)
	}
	if st, err := os.Stat(statePath); err != nil || st.IsDir() {
		return "", 0, fmt.Errorf("state file missing: %s", statePath)
	}
	doc, err := state.LoadDocument(statePath)
	if err != nil {
		return "", 0, err
	}
	specs := catalog.CollectInstallAdditionalSpecStrings(doc)
	if len(specs) == 0 {
		specs = catalog.CollectInstallSpecStrings(doc)
	}
	if len(specs) == 0 {
		path = HostCatalogPlanPath(proj, proj.HarnessRoot)
		empty := map[string]any{"version": 1, "role": "additional", "steps": []any{}}
		if err := writeGuestCatalogPlan(path, empty); err != nil {
			return "", 0, err
		}
		return path, 0, nil
	}

	merge := append([]string{}, proj.CatalogMergePaths...)
	merge = append(merge, state.CatalogMergePathsFromDoc(doc, statePath)...)
	cat, err := catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo:         proj.HarnessRoot,
		Workspace:    proj.WorkspaceRoot,
		ExtraPaths:   merge,
		PreferRemote: opts.PreferRemote,
	})
	if err != nil {
		return "", 0, fmt.Errorf("load catalog: %w", err)
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	pkgs, err := catalog.ResolveInstallSpecs(cat, specs, platform)
	if err != nil {
		return "", 0, fmt.Errorf("resolve install specs: %w", err)
	}
	plan, err := BuildGuestCatalogPlanOpts(pkgs, BuildPlanOptions{
		Project:     proj,
		HarnessRoot: proj.HarnessRoot,
		EnrichPost:  true,
	})
	if err != nil {
		return "", 0, err
	}
	plan["role"] = "additional"
	path = HostCatalogPlanPath(proj, proj.HarnessRoot)
	if err := writeGuestCatalogPlan(path, plan); err != nil {
		return "", 0, err
	}
	return path, planStepCount(plan), nil
}

func planStepCount(plan map[string]any) int {
	switch steps := plan["steps"].(type) {
	case []any:
		return len(steps)
	case []map[string]any:
		return len(steps)
	default:
		return 0
	}
}

func writeGuestCatalogPlan(path string, plan map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
