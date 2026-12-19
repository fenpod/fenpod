package catalog

import (
	"encoding/json"
	"testing"
)

func TestDefaultStepTimeoutSec(t *testing.T) {
	cases := map[string]int{
		"exe": DefaultInstallerTimeoutSec, "msi": DefaultInstallerTimeoutSec,
		"zip": DefaultInstallerTimeoutSec, "portable_zip": DefaultInstallerTimeoutSec,
		"winget": DefaultPackageManagerTimeoutSec, "choco": DefaultPackageManagerTimeoutSec,
		"scoop": DefaultPackageManagerTimeoutSec, "choco_bootstrap": DefaultPackageManagerTimeoutSec,
		"scoop_bootstrap": DefaultPackageManagerTimeoutSec,
		"guest_script":    0, "": 0,
	}
	for provider, want := range cases {
		if got := DefaultStepTimeoutSec(provider); got != want {
			t.Errorf("%q: got %d want %d", provider, got, want)
		}
	}
}

func TestStepTimeoutSecPrefersExplicit(t *testing.T) {
	step := Step{Provider: "winget", Install: json.RawMessage(`{"winget_id":"X.Y","timeout_seconds":7200}`)}
	if got := StepTimeoutSec(step); got != 7200 {
		t.Fatalf("explicit: got %d", got)
	}
	step = Step{Provider: "winget", Install: json.RawMessage(`{"winget_id":"X.Y","timeout_seconds":"90"}`)}
	if got := StepTimeoutSec(step); got != 90 {
		t.Fatalf("string: got %d", got)
	}
	step = Step{Provider: "winget", Install: json.RawMessage(`{"winget_id":"X.Y"}`)}
	if got := StepTimeoutSec(step); got != DefaultPackageManagerTimeoutSec {
		t.Fatalf("default: got %d", got)
	}
	step = Step{Provider: "winget", Install: json.RawMessage(`not json`)}
	if got := StepTimeoutSec(step); got != DefaultPackageManagerTimeoutSec {
		t.Fatalf("bad json falls back to default: got %d", got)
	}
}

func TestPlanTimeoutSec(t *testing.T) {
	plan := Plan{Version: 1, Steps: []Step{
		{PackageID: "a", Provider: "exe"},
		{PackageID: "b", Provider: "winget"},
		{PackageID: "c", Provider: "winget", Install: json.RawMessage(`{"timeout_seconds":100}`)},
		{PackageID: "d", Provider: "guest_script"},
	}}
	want := DefaultInstallerTimeoutSec + DefaultPackageManagerTimeoutSec + 100 + 600
	if got := PlanTimeoutSec(plan, 600); got != want {
		t.Fatalf("got %d want %d", got, want)
	}
	if got := PlanTimeoutSec(Plan{Version: 1}, 600); got != 0 {
		t.Fatalf("empty plan: got %d", got)
	}
}
