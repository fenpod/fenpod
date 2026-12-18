package progress

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func (r *Reporter) applyEnv(env map[string]string) {
	if env == nil {
		return
	}
	if v := strings.TrimSpace(env["FENPOD_PROGRESS_RUN_ID"]); v != "" {
		r.runID = v
	}
	if v := strings.TrimSpace(env["FENPOD_PROGRESS_DIR"]); v != "" {
		base := strings.TrimRight(v, "/")
		r.postURL = base + "/guest-to-host"
		r.hostGetURL = base + "/host-to-guest.json"
	}
	if v := strings.TrimSpace(env["FENPOD_PROGRESS_PACKAGE_ID"]); v != "" {
		r.packageID = v
	}
	if v := strings.TrimSpace(env["FENPOD_PROGRESS_PROVIDER"]); v != "" {
		r.provider = v
	}
	if v := strings.TrimSpace(env["FENPOD_PROGRESS_PHASE"]); v != "" {
		r.phase = v
	}
	r.step = atoiDefault(env["FENPOD_PROGRESS_STEP"], r.step)
	r.total = atoiDefault(env["FENPOD_PROGRESS_TOTAL"], r.total)
}

func (r *Reporter) initPaths() {
	workdir := filepath.Clean(r.cfg.Workdir)
	if r.runID == "" {
		r.runID = strings.TrimSpace(os.Getenv("FENPOD_PROGRESS_RUN_ID"))
	}
	if r.phase == "" {
		r.phase = "guest-catalog"
	}
	if r.postURL == "" {
		r.postURL = strings.TrimSpace(r.cfg.ProgressURL)
	}
	if r.postURL == "" && strings.TrimSpace(r.cfg.ArtifactHTTPBase) != "" {
		base := strings.TrimRight(strings.TrimSpace(r.cfg.ArtifactHTTPBase), "/")
		r.postURL = base + "/fenpod/progress/guest-to-host"
	}
	if r.hostGetURL == "" && strings.TrimSpace(r.cfg.ArtifactHTTPBase) != "" {
		base := strings.TrimRight(strings.TrimSpace(r.cfg.ArtifactHTTPBase), "/")
		r.hostGetURL = base + "/fenpod/progress/host-to-guest.json"
	}
	agentJSONL := filepath.Join(workdir, "progress", "guest-to-host.jsonl")
	legacyJSONL := filepath.Join(paths.LegacyFenpodRoot, "progress", "guest-to-host.jsonl")
	r.jsonlPaths = []string{agentJSONL, legacyJSONL}
	r.humanLog = filepath.Join(workdir, "logs", "progress.log")
	r.errorLog = filepath.Join(workdir, "logs", "progress-errors.log")
}

func atoiDefault(raw string, def int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	var n int
	if _, err := fmt.Sscanf(raw, "%d", &n); err != nil {
		return def
	}
	return n
}
