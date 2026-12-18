package catalog

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
)

// ResolveArtifactPath returns a local filesystem path for artifactPath.
// HTTP(S) URLs are downloaded to a temp file; local paths must lie in scope.
func ResolveArtifactPath(scope fsutil.PathScope, artifactPath, packageID string, allowedBases ...string) (string, error) {
	artifactPath = strings.TrimSpace(artifactPath)
	if artifactPath == "" {
		return "", fmt.Errorf("artifact path is empty")
	}
	lower := strings.ToLower(artifactPath)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		resolved, err := scope.Resolve(artifactPath)
		if err != nil {
			return "", fmt.Errorf("artifact path not allowed: %w", err)
		}
		if _, err := os.Stat(resolved); err != nil {
			return "", fmt.Errorf("artifact not found: %s: %w", resolved, err)
		}
		return resolved, nil
	}
	if err := httputil.ValidateFetchURL(artifactPath, allowedBases...); err != nil {
		return "", fmt.Errorf("artifact fetch not allowed: %w", err)
	}
	u, err := url.Parse(artifactPath)
	if err != nil {
		return "", fmt.Errorf("parse artifact url: %w", err)
	}
	name := filepath.Base(u.Path)
	if name == "" || name == "." || name == "/" {
		safe := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
				return r
			}
			return '_'
		}, packageID)
		if safe == "" {
			safe = "artifact"
		}
		name = "fenpod-" + safe + ".bin"
	}
	dest := filepath.Join(os.TempDir(), "fenpod-"+name)
	if err := httputil.DownloadToFile(context.Background(), artifactPath, dest); err != nil {
		return "", fmt.Errorf("download artifact: %w", err)
	}
	return dest, nil
}
