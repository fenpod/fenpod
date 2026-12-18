package apply

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func artifactRoots(proj *project.Project) artifact.Roots {
	progress := ""
	if proj != nil && proj.WorkspaceRoot != "" {
		progress = filepath.Join(proj.WorkspaceRoot, ".fenpod", "progress")
	}
	return artifact.Roots{
		HarnessRoot:   proj.HarnessRoot,
		WorkspaceRoot: proj.WorkspaceRoot,
		ProgressDir:   progress,
	}
}

// ensureArtifactHTTP acquires artifact HTTP for this project's workspace.
// Nested catalog-plan / guest_script / reboot waits share one refcounted listener
// so mid-apply Stop cannot strand the guest (Python keep-alive parity).
func ensureArtifactHTTP(proj *project.Project) (stop func(), err error) {
	stop = func() {}
	if proj == nil || !env.ArtifactHTTPEnabled() {
		return stop, nil
	}
	release, res, err := artifact.Acquire(artifactRoots(proj))
	if err != nil {
		return stop, err
	}
	if err := verifyArtifactHTTPLocal(res.Port, proj.WorkspaceRoot); err != nil {
		release()
		return stop, err
	}
	fmt.Fprintf(os.Stderr, "Artifact HTTP on :%d (guest %s) reused=%v replaced=%v\n",
		res.Port, env.ArtifactHTTPBaseURLLabel(), res.Reused, res.Replaced)
	return release, nil
}

// verifyArtifactHTTPLocal confirms the host can serve the workspace before the guest
// dials 10.0.2.2 (fail loud with an actionable message).
func verifyArtifactHTTPLocal(port int, workspaceRoot string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return fmt.Errorf("artifact HTTP health check failed on :%d: %w", port, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("artifact HTTP health returned HTTP %d on :%d", resp.StatusCode, port)
	}
	if workspaceRoot == "" {
		return nil
	}
	probeDir := filepath.Join(workspaceRoot, ".fenpod")
	if err := os.MkdirAll(probeDir, 0o755); err != nil {
		return err
	}
	token := fmt.Sprintf("fenpod-apply-probe-%d", time.Now().UnixNano())
	probePath := filepath.Join(probeDir, ".artifact-http-apply-probe")
	if err := os.WriteFile(probePath, []byte(token), 0o644); err != nil {
		return err
	}
	defer os.Remove(probePath)
	resp, err = client.Get(fmt.Sprintf("http://127.0.0.1:%d/workspace/.fenpod/.artifact-http-apply-probe", port))
	if err != nil {
		return fmt.Errorf("artifact HTTP workspace probe failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("artifact HTTP workspace probe HTTP %d — wrong workspace roots or listener", resp.StatusCode)
	}
	return nil
}
