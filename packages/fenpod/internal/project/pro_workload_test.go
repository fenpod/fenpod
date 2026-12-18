package project

import (
	"os"
	"path/filepath"
	"testing"
)

// proWorkloadProject returns a Pro workload project path (e.g. Sumex/TARDOC) for tests.
// Community trees only ship stub READMEs under projects/<name>/; full packs are
// materialized from packages/fenpod/pro/workloads/projects/ via sync-pro-overlay.sh.
func proWorkloadProject(t *testing.T, name string) string {
	t.Helper()
	root := repoRoot(t)
	candidates := []string{
		filepath.Join(root, "projects", name),
		filepath.Join(root, "packages", "fenpod", "pro", "workloads", "projects", name),
	}
	for _, p := range candidates {
		if _, err := os.Stat(filepath.Join(p, "fenpod.toml")); err == nil {
			return p
		}
	}
	t.Skipf("Pro workload %s not present (Community stub only; sync Pro overlay)", name)
	return ""
}
