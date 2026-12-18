package fsutil

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

// PathScope limits filesystem access to workdir and optional extra roots
// (provisioning ISO layout, legacy ProgramData fenpod paths).
type PathScope struct {
	Workdir    string
	ExtraRoots []string
}

// DefaultScope returns the standard guest path scope for agent workdir.
func DefaultScope(workdir string) PathScope {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		workdir = paths.ProgramDataAgent
	}
	return PathScope{
		Workdir: workdir,
		ExtraRoots: []string{
			paths.ProvisioningRoot,
			paths.LegacyFenpodRoot,
			paths.LegacyCatalogStaging,
			paths.GuestScriptsDir,
			paths.ProgramDataAgent,
			paths.GuestWorkspaceRoot,
		},
	}
}

// Resolve maps path under workdir or an allowed extra root.
func (s PathScope) Resolve(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	workdir := filepath.Clean(s.Workdir)
	if !filepath.IsAbs(path) {
		return ResolveWorkdirPath(workdir, path)
	}
	abs := filepath.Clean(path)
	if err := assertUnderWorkdir(workdir, abs); err == nil {
		return abs, nil
	}
	for _, root := range s.ExtraRoots {
		root = filepath.Clean(strings.TrimSpace(root))
		if root == "" {
			continue
		}
		if err := assertUnderWorkdir(root, abs); err == nil {
			return abs, nil
		}
	}
	return "", fmt.Errorf("path outside allowed roots")
}
