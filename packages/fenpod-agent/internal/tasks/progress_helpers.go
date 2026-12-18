package tasks

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

func reporterFromEnv(cfg progress.Config, env catalog.ProgressEnv) *progress.Reporter {
	m := map[string]string{}
	if env.RunID != "" {
		m["FENPOD_PROGRESS_RUN_ID"] = env.RunID
	}
	if env.ProgressDir != "" {
		m["FENPOD_PROGRESS_DIR"] = env.ProgressDir
	}
	if env.Step > 0 {
		m["FENPOD_PROGRESS_STEP"] = strconv.Itoa(env.Step)
	}
	if env.Total > 0 {
		m["FENPOD_PROGRESS_TOTAL"] = strconv.Itoa(env.Total)
	}
	if env.PackageID != "" {
		m["FENPOD_PROGRESS_PACKAGE_ID"] = env.PackageID
	}
	if env.Provider != "" {
		m["FENPOD_PROGRESS_PROVIDER"] = env.Provider
	}
	if env.Phase != "" {
		m["FENPOD_PROGRESS_PHASE"] = env.Phase
	}
	return progress.NewReporter(cfg, m)
}

func reporterFromPlan(cfg progress.Config, runID, progressDir string) *progress.Reporter {
	return reporterFromEnv(cfg, catalog.ProgressEnv{
		RunID:       runID,
		ProgressDir: progressDir,
		Phase:       "guest-catalog-plan",
	})
}

func decodePayload(payload []byte, out any) error {
	if len(payload) == 0 {
		return fmt.Errorf("payload required")
	}
	return decodeJSON(payload, out)
}

func decodeJSON(payload []byte, out any) error {
	return json.Unmarshal(payload, out)
}
