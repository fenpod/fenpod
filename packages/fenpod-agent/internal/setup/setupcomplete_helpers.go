package setup

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

// TruthyEnvValue reports whether v is a common truthy env string.
func TruthyEnvValue(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// SetupCompleteStrictEnabled reads FENPOD_SETUPCOMPLETE_STRICT.
func SetupCompleteStrictEnabled() bool {
	return TruthyEnvValue(os.Getenv("FENPOD_SETUPCOMPLETE_STRICT"))
}

// HostPackageIDs returns de-duplicated package_id values from a catalog plan.
func HostPackageIDs(plan catalog.Plan) []string {
	ids := []string{}
	seen := map[string]bool{}
	for _, step := range plan.Steps {
		id := strings.TrimSpace(step.PackageID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// HostPackageRecordJSON builds setupcomplete-host-packages.json payload.
func HostPackageRecordJSON(plan catalog.Plan) ([]byte, error) {
	ids := HostPackageIDs(plan)
	if len(ids) == 0 {
		return nil, nil
	}
	record := map[string]any{"version": 1, "package_ids": ids}
	return json.Marshal(record)
}
