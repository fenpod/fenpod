package guest

import (
	"fmt"
	"os"
	"runtime"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
)

// ResolveStatePackages loads the merged project catalog and resolves install specs
// from the project state file (dependencies + install / install_additional).
func ResolveStatePackages(proj *project.Project, statePath string) ([]catalog.ResolvedPackage, error) {
	if proj == nil && statePath == "" {
		return nil, nil
	}
	stateFile := statePath
	if stateFile == "" && proj != nil {
		stateFile = state.ResolveStatePath(*proj)
	}
	if stateFile == "" {
		return nil, nil
	}
	if st, err := os.Stat(stateFile); err != nil || st.IsDir() {
		return nil, nil
	}
	doc, err := state.LoadDocument(stateFile)
	if err != nil {
		return nil, err
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return nil, err
	}
	var merge []string
	workspace := ""
	if proj != nil {
		if proj.HarnessRoot != "" {
			root = proj.HarnessRoot
		}
		workspace = proj.WorkspaceRoot
		merge = append(merge, proj.CatalogMergePaths...)
	}
	merge = append(merge, state.CatalogMergePathsFromDoc(doc, stateFile)...)
	cat, err := catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo: root, Workspace: workspace, ExtraPaths: merge, PreferRemote: true,
	})
	if err != nil {
		return nil, fmt.Errorf("load catalog: %w", err)
	}
	specs := catalog.CollectInstallAdditionalSpecStrings(doc)
	if len(specs) == 0 {
		specs = catalog.CollectInstallSpecStrings(doc)
	}
	if len(specs) == 0 {
		return nil, nil
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	return catalog.ResolveInstallSpecs(cat, specs, platform)
}
