package apply

import (
	"encoding/json"
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

const (
	// minCatalogPlanTimeout is the shortest time the host waits for a plan.
	minCatalogPlanTimeout = time.Hour
	// unboundedStepSec is what a step without a time limit of its own (a guest
	// script, a toolchain recipe) counts for in the plan's total.
	unboundedStepSec = 3600
	// catalogPlanMarginSec covers what happens between steps: probes, logging,
	// waits for Windows to be idle, and waiting for a lost internet connection and
	// the installs that are run again after it.
	catalogPlanMarginSec = 600 + corecatalog.NetworkWaitSec + 1200
)

// catalogPlanTimeout is how long the host waits for the guest to finish a whole
// plan. The guest stops each step at its own time limit, so the host only needs a
// backstop that no healthy plan reaches: the sum of the step limits plus a margin,
// and never less than an hour. FENPOD_CATALOG_PLAN_TIMEOUT_SEC sets it outright.
//
// A fixed hour (the old value) cut off plans that install Visual Studio or a long
// list of packages while the guest was still working.
func catalogPlanTimeout(plan map[string]any) time.Duration {
	if sec := env.CatalogPlanTimeoutSec(); sec > 0 {
		return time.Duration(sec) * time.Second
	}
	var parsed corecatalog.Plan
	if raw, err := json.Marshal(plan); err == nil {
		_ = json.Unmarshal(raw, &parsed)
	}
	total := time.Duration(corecatalog.PlanTimeoutSec(parsed, unboundedStepSec)+catalogPlanMarginSec) * time.Second
	if total < minCatalogPlanTimeout {
		return minCatalogPlanTimeout
	}
	return total
}
