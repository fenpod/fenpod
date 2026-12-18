package project

import (
	"os"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// VMNameForWorkspaceID mirrors Python vm_name_for_workspace_id:
// fenpod-<workspace-id>-<arm64|amd64>.
func VMNameForWorkspaceID(workspaceID string) string {
	id := strings.TrimSpace(workspaceID)
	if id == "" {
		return ""
	}
	suffix := "amd64"
	if runtime.GOARCH == "arm64" {
		suffix = "arm64"
	}
	return "fenpod-" + id + "-" + suffix
}

// EffectiveVMName mirrors Python resolve_effective_vm_name:
// [vm].name → VM_NAME env → fenpod-<workspace-id>-<arch> → host default.
func EffectiveVMName(proj *Project) string {
	if proj != nil && strings.TrimSpace(proj.VMName) != "" {
		return strings.TrimSpace(proj.VMName)
	}
	if v := strings.TrimSpace(os.Getenv("VM_NAME")); v != "" {
		return v
	}
	if proj != nil {
		if derived := VMNameForWorkspaceID(proj.WorkspaceID); derived != "" {
			return derived
		}
	}
	return env.DefaultVMName()
}

// ResolveVMName is the CLI helper: explicit --vm-name wins, else EffectiveVMName
// for projectDir (when loadable), else host default.
func ResolveVMName(explicit, projectDir string) string {
	if v := strings.TrimSpace(explicit); v != "" {
		return v
	}
	dir := strings.TrimSpace(projectDir)
	if dir == "" {
		dir = "."
	}
	if proj, err := LoadForCLI(dir); err == nil {
		return EffectiveVMName(&proj)
	}
	return env.DefaultVMName()
}
