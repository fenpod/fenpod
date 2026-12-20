package apply

import (
	"fmt"
	"path/filepath"
	"strings"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// networkFailureHint tells how to go on after an install failed for lack of an
// internet connection: Windows is installed, so nothing has to be built again. It is
// empty for any other failure.
func networkFailureHint(errMsg string, proj *project.Project, vmDir string) string {
	if !strings.Contains(errMsg, corecatalog.NetworkFailureText) {
		return ""
	}
	cmd := "fenpod project up"
	if proj != nil && proj.WorkspaceRoot != "" {
		cmd += fmt.Sprintf(" --project %q", proj.WorkspaceRoot)
	}
	if vmDir != "" {
		cmd += fmt.Sprintf(" --vm-name %q", filepath.Base(vmDir))
	}
	return "The internet connection was lost. Windows stays installed: once the connection is back, continue with the software only:\n  " +
		cmd + " --apply-guest"
}
