package apply

import (
	"testing"
	"time"
)

func timeoutPlan(steps ...map[string]any) map[string]any {
	list := make([]any, 0, len(steps))
	for _, s := range steps {
		list = append(list, s)
	}
	return map[string]any{"version": 1, "steps": list}
}

func TestCatalogPlanTimeoutAddsUpStepLimits(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_PLAN_TIMEOUT_SEC", "")
	// Nothing to do, or little: still an hour.
	if got := catalogPlanTimeout(timeoutPlan()); got != time.Hour {
		t.Fatalf("empty plan: %s, want 1h", got)
	}
	if got := catalogPlanTimeout(timeoutPlan(map[string]any{
		"package_id": "tool", "provider": "exe", "install": map[string]any{"timeout_seconds": 300},
	})); got != time.Hour {
		t.Fatalf("one short step: %s, want the 1h minimum", got)
	}
	// Visual Studio with a 3-hour limit plus two winget packages (45 min each) and
	// a script without a limit (counted as an hour): 3h + 1h30 + 1h + 10 min margin.
	got := catalogPlanTimeout(timeoutPlan(
		map[string]any{"package_id": "vs", "provider": "toolchain_recipe", "install": map[string]any{"timeout_seconds": 10800}},
		map[string]any{"package_id": "git", "provider": "winget", "install": map[string]any{}},
		map[string]any{"package_id": "chrome", "provider": "winget", "install": map[string]any{}},
		map[string]any{"package_id": "deploy", "provider": "guest_script", "install": map[string]any{}},
	))
	want := 3*time.Hour + 90*time.Minute + time.Hour + 10*time.Minute
	if got != want {
		t.Fatalf("plan limit %s, want %s", got, want)
	}
}

func TestCatalogPlanTimeoutEnvOverride(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_PLAN_TIMEOUT_SEC", "120")
	if got := catalogPlanTimeout(timeoutPlan()); got != 2*time.Minute {
		t.Fatalf("override: %s, want 2m", got)
	}
}
