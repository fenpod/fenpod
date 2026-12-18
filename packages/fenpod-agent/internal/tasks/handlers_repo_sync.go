package tasks

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/reposync"
)

type repoSyncPayload struct {
	URL       string `json:"url"`
	BaseURL   string `json:"base_url,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	DestDir   string `json:"dest_dir"`
	Marker    string `json:"marker,omitempty"`
	StampPath string `json:"stamp_path,omitempty"`
	Force     bool   `json:"force,omitempty"`
}

// handleRepoSync mirrors a host-served zip of a source tree into the guest workspace.
func handleRepoSync(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req repoSyncPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.URL) == "" || strings.TrimSpace(req.DestDir) == "" {
		return SyncFail(400, "url and dest_dir required"), nil
	}
	base := firstNonEmpty(req.BaseURL, ctx.ArtifactHTTPBase)
	url := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(strings.ToLower(url), "http") {
		url = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(url, "/")
	}
	if err := httputil.ValidateFetchURL(url, base); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	dest, err := resolveTaskPath(ctx, req.DestDir)
	if err != nil {
		return SyncFail(400, "dest_dir: "+err.Error()), nil
	}
	workDir, err := resolveTaskPath(ctx, "repo-sync")
	if err != nil {
		return SyncFail(500, err.Error()), nil
	}
	stamp := filepath.Join(workDir, filepath.Base(dest)+".sha256")
	if strings.TrimSpace(req.StampPath) != "" {
		if stamp, err = resolveTaskPath(ctx, req.StampPath); err != nil {
			return SyncFail(400, "stamp_path: "+err.Error()), nil
		}
	}
	result, err := reposync.Sync(ctx.Ctx, reposync.Request{
		URL:       url,
		SHA256:    req.SHA256,
		DestDir:   dest,
		Marker:    req.Marker,
		StampPath: stamp,
		WorkDir:   workDir,
		Force:     req.Force,
	})
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}
