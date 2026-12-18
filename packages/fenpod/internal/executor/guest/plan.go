package guest

import (
	"fmt"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

var (
	hostISOProviders = map[string]bool{
		"exe": true, "msi": true, "zip": true, "portable_zip": true,
	}
	planProviders = map[string]bool{
		"winget": true, "choco_bootstrap": true, "choco": true,
		"scoop_bootstrap": true, "scoop": true,
		"exe": true, "msi": true, "zip": true, "portable_zip": true,
	}
	guestScriptProviders = map[string]bool{
		"guest_script": true, "powershell": true,
	}
)

type CatalogPlanError struct {
	Message string
}

func (e CatalogPlanError) Error() string { return e.Message }

func SortGuestPackages(packages []catalog.ResolvedPackage) []catalog.ResolvedPackage {
	var chocoBoot, choco, scoopBoot, scoop, staged, winget, urlCatalog, scripts, other []catalog.ResolvedPackage
	for _, p := range packages {
		switch {
		case p.Provider == "choco_bootstrap":
			chocoBoot = append(chocoBoot, p)
		case p.Provider == "choco":
			choco = append(choco, p)
		case p.Provider == "scoop_bootstrap":
			scoopBoot = append(scoopBoot, p)
		case p.Provider == "scoop":
			scoop = append(scoop, p)
		case hostISOProviders[p.Provider]:
			staged = append(staged, p)
		case p.Provider == "winget":
			winget = append(winget, p)
		case p.Provider == "guest_url_catalog":
			urlCatalog = append(urlCatalog, p)
		case guestScriptProviders[p.Provider]:
			scripts = append(scripts, p)
		default:
			other = append(other, p)
		}
	}
	out := make([]catalog.ResolvedPackage, 0, len(packages))
	out = append(out, chocoBoot...)
	out = append(out, choco...)
	out = append(out, scoopBoot...)
	out = append(out, scoop...)
	out = append(out, staged...)
	out = append(out, winget...)
	out = append(out, urlCatalog...)
	out = append(out, scripts...)
	out = append(out, other...)
	return out
}

func ValidateGuestCatalogPlan(plan map[string]any) error {
	verOK := false
	switch v := plan["version"].(type) {
	case int:
		verOK = v == 1
	case int64:
		verOK = v == 1
	case float64:
		verOK = v == 1
	}
	if !verOK {
		return CatalogPlanError{Message: fmt.Sprintf("invalid catalog plan version (expected 1, got %v)", plan["version"])}
	}
	if _, hasArtifacts := plan["artifacts"]; hasArtifacts {
		if _, hasSteps := plan["steps"]; !hasSteps {
			return CatalogPlanError{Message: "catalog plan looks like a staging manifest (artifacts), not install steps"}
		}
	}
	switch steps := plan["steps"].(type) {
	case []any:
		if len(steps) == 0 {
			return CatalogPlanError{Message: "catalog plan has no steps"}
		}
	case []map[string]any:
		if len(steps) == 0 {
			return CatalogPlanError{Message: "catalog plan has no steps"}
		}
	default:
		return CatalogPlanError{Message: "catalog plan has no steps"}
	}
	return nil
}

// ArtifactKey is (package_id, version) for guest-side staged installers.
type ArtifactKey struct {
	PackageID string
	Version   string
}

type BuildPlanOptions struct {
	ArtifactPaths map[ArtifactKey]string
	Project       *project.Project
	HarnessRoot   string
	EnrichPost    bool
}

func BuildGuestCatalogPlan(
	packages []catalog.ResolvedPackage,
	artifactPaths map[ArtifactKey]string,
) map[string]any {
	plan, _ := BuildGuestCatalogPlanOpts(packages, BuildPlanOptions{ArtifactPaths: artifactPaths})
	return plan
}

func BuildGuestCatalogPlanOpts(
	packages []catalog.ResolvedPackage,
	opts BuildPlanOptions,
) (map[string]any, error) {
	var filtered []catalog.ResolvedPackage
	for _, p := range packages {
		if planProviders[p.Provider] {
			filtered = append(filtered, p)
		}
	}
	ordered := SortGuestPackages(filtered)
	steps := make([]map[string]any, 0, len(ordered))
	for _, pkg := range ordered {
		install := pkg.Install
		if install == nil {
			install = map[string]any{}
		}
		step := map[string]any{
			"package_id": pkg.PackageID,
			"provider":   pkg.Provider,
			"install":    install,
		}
		if hostISOProviders[pkg.Provider] {
			if path, ok := opts.ArtifactPaths[ArtifactKey{PackageID: pkg.PackageID, Version: pkg.Version}]; ok && path != "" {
				step["artifact_path"] = path
			}
		}
		steps = append(steps, step)
	}
	plan := map[string]any{"version": 1, "steps": steps}
	if opts.EnrichPost && opts.HarnessRoot != "" {
		if _, err := EnrichCatalogPlanPostScripts(plan, opts.Project, opts.HarnessRoot); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

func HostCatalogPlanPath(proj *project.Project, harnessRoot string) string {
	if proj != nil {
		return filepath.Join(proj.WorkspaceRoot, ".fenpod", "guest-catalog-plan.json")
	}
	return filepath.Join(harnessRoot, ".cache", "fenpod", "guest-catalog-plan.json")
}

func OmitSatisfiedVCRedist(packages []catalog.ResolvedPackage, satisfied map[string]bool) (kept []catalog.ResolvedPackage, omitted []string) {
	for _, p := range packages {
		if satisfied[p.PackageID] && (p.PackageID == "vc-redist-x86" || p.PackageID == "vc-redist-x64") {
			omitted = append(omitted, p.PackageID)
			continue
		}
		kept = append(kept, p)
	}
	return kept, omitted
}
