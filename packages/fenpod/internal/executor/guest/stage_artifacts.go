package guest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
)

// GuestCatalogStagingDir is where host-staged installers are copied for catalog-plan.
const GuestCatalogStagingDir = `C:\ProgramData\fenpod\catalog-staging`

// StagePlanArtifacts downloads exe/msi/zip installers on the host and copies them into the
// guest, setting each step's artifact_path (Python guest_convergence parity).
func StagePlanArtifacts(client *agent.Client, plan map[string]any, harnessRoot string) error {
	if client == nil {
		return fmt.Errorf("agent client required to stage catalog artifacts")
	}
	if harnessRoot == "" {
		return fmt.Errorf("harness root required to stage catalog artifacts")
	}
	steps := planStepMaps(plan)
	if len(steps) == 0 {
		return nil
	}
	need := false
	for _, step := range steps {
		prov, _ := step["provider"].(string)
		if !hostISOProviders[prov] {
			continue
		}
		if path, _ := step["artifact_path"].(string); strings.TrimSpace(path) != "" {
			continue
		}
		need = true
		break
	}
	if !need {
		return nil
	}

	for _, step := range steps {
		prov, _ := step["provider"].(string)
		if !hostISOProviders[prov] {
			continue
		}
		if path, _ := step["artifact_path"].(string); strings.TrimSpace(path) != "" {
			continue
		}
		pkgID, _ := step["package_id"].(string)
		install, _ := step["install"].(map[string]any)
		if install == nil {
			return fmt.Errorf("%s: missing install block for staged provider %s", pkgID, prov)
		}
		hostPath, err := downloadStepArtifact(harnessRoot, pkgID, install)
		if err != nil {
			return fmt.Errorf("%s: %w", pkgID, err)
		}
		guestName := filepath.Base(hostPath)
		if fn := strings.TrimSpace(fmt.Sprint(install["filename"])); fn != "" {
			guestName = filepath.Base(fn)
		}
		guestPath := GuestCatalogStagingDir + `\` + guestName
		raw, err := os.ReadFile(hostPath)
		if err != nil {
			return fmt.Errorf("%s: read staged file: %w", pkgID, err)
		}
		// Large installers (ACE ~80MB); allow generous PUT budget.
		timeout := 10 * time.Minute
		if len(raw) > 32<<20 {
			timeout = 30 * time.Minute
		}
		// Defender / prior installer runs often lock staging .exe names; delete then
		// retry PUT on sharing violations instead of failing the whole apply.
		if err := client.WriteFileRetry(guestPath, raw, timeout, 0); err != nil {
			return fmt.Errorf("%s: copy to guest %s: %w", pkgID, guestPath, err)
		}
		step["artifact_path"] = guestPath
	}
	return nil
}

func downloadStepArtifact(harnessRoot, packageID string, install map[string]any) (string, error) {
	pkg := catalog.ResolvedPackage{
		PackageID: packageID,
		Version:   "staged",
		Provider:  "exe",
		Install:   install,
		Spec:      catalog.InstallSpec{Raw: packageID + ":staged"},
	}
	if v := strings.TrimSpace(fmt.Sprint(install["version"])); v != "" && v != "<nil>" {
		pkg.Version = v
	}
	dest := catalog.StagedArtifactPath(pkg, harnessRoot)
	if err := catalog.VerifyStagedArtifact(dest, install); err == nil {
		return dest, nil
	}
	_ = os.Remove(dest)
	urls := catalog.URLsForInstall(install)
	if len(urls) == 0 {
		return "", fmt.Errorf("no url in catalog install entry")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	var lastErr error
	for _, url := range urls {
		res, err := imagedl.DownloadResumable(url, dest, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if !res.OK || strings.HasSuffix(res.Path, ".part") {
			lastErr = fmt.Errorf("%s", res.Message)
			continue
		}
		if err := catalog.VerifyStagedArtifact(dest, install); err != nil {
			_ = os.Remove(dest)
			lastErr = err
			continue
		}
		return dest, nil
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", fmt.Errorf("download failed")
}

func planStepMaps(plan map[string]any) []map[string]any {
	switch steps := plan["steps"].(type) {
	case []map[string]any:
		return steps
	case []any:
		out := make([]map[string]any, 0, len(steps))
		for _, s := range steps {
			if m, ok := s.(map[string]any); ok {
				out = append(out, m)
			}
		}
		// Write back so mutations on out are visible on plan["steps"].
		plan["steps"] = out
		return out
	default:
		return nil
	}
}
