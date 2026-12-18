package apply

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

// ensureWorkspaceRepoZip makes sure a workspace/.fenpod/*.zip payload exists on the host
// before the guest downloads it via artifact HTTP. Runs package-guest-repos.sh when present.
// Always refreshes the .sha256 sidecar so artifact HTTP can advertise X-Fenpod-SHA256.
func ensureWorkspaceRepoZip(proj *project.Project, payload map[string]any) error {
	if proj == nil {
		return nil
	}
	url := strings.TrimSpace(stringAny(payload["url"]))
	if url == "" || strings.HasPrefix(strings.ToLower(url), "http") {
		return nil
	}
	rel := strings.TrimPrefix(strings.ReplaceAll(url, `\`, "/"), "/")
	const prefix = "workspace/"
	if !strings.HasPrefix(rel, prefix) {
		return nil
	}
	under := strings.TrimPrefix(rel, prefix)
	zipPath := filepath.Join(proj.WorkspaceRoot, filepath.FromSlash(under))
	if st, err := os.Stat(zipPath); err == nil && !st.IsDir() && st.Size() > 0 {
		return ensureRepoZipSidecar(zipPath)
	}
	script := filepath.Join(proj.WorkspaceRoot, "scripts", "package-guest-repos.sh")
	if st, err := os.Stat(script); err == nil && !st.IsDir() {
		cmd := exec.Command("bash", script)
		cmd.Dir = proj.WorkspaceRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf(
				"host repo zip missing (%s); package-guest-repos.sh failed: %v\n%s",
				zipPath, err, strings.TrimSpace(string(out)),
			)
		}
	}
	if st, err := os.Stat(zipPath); err == nil && !st.IsDir() && st.Size() > 0 {
		return ensureRepoZipSidecar(zipPath)
	}
	base := filepath.Base(zipPath)
	hint := "check out the source tree and run scripts/package-guest-repos.sh"
	if h, ok := workloadhints.RepoZipHint(base); ok {
		hint = h
	}
	return fmt.Errorf("host repo zip missing: %s (%s)", zipPath, hint)
}

func ensureRepoZipSidecar(zipPath string) error {
	sum, err := transfer.DigestFile(zipPath)
	if err != nil {
		return fmt.Errorf("digest repo zip %s: %w", zipPath, err)
	}
	if err := transfer.WriteSidecar(zipPath, sum); err != nil {
		return fmt.Errorf("write repo zip sidecar: %w", err)
	}
	return nil
}
