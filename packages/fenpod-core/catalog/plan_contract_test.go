package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testdataFile(t *testing.T, name string) []byte {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(file), "..", "testdata", "catalog", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

func loadPlan(t *testing.T, name string) Plan {
	t.Helper()
	var plan Plan
	if err := json.Unmarshal(testdataFile(t, name), &plan); err != nil {
		t.Fatalf("unmarshal %s: %v", name, err)
	}
	return plan
}

func TestContractValidatePlanValidFixture(t *testing.T) {
	if err := ValidatePlan(loadPlan(t, "plan-valid.json")); err != nil {
		t.Fatal(err)
	}
}

func TestContractValidatePlanEmptyStepsOK(t *testing.T) {
	if err := ValidatePlan(loadPlan(t, "plan-empty-steps.json")); err != nil {
		t.Fatal(err)
	}
}

func TestContractValidatePlanRejectsBadVersion(t *testing.T) {
	err := ValidatePlan(loadPlan(t, "plan-bad-version.json"))
	if err == nil {
		t.Fatal("expected version error")
	}
}

func TestContractValidatePlanRejectsMissingSteps(t *testing.T) {
	err := ValidatePlan(Plan{Version: 1, Steps: nil})
	if err == nil {
		t.Fatal("expected missing steps error")
	}
}

func TestContractValidatePlanRequiresStepFields(t *testing.T) {
	err := ValidatePlan(Plan{Version: 1, Steps: []Step{{Provider: "exe"}}})
	if err == nil {
		t.Fatal("expected package_id error")
	}
	err = ValidatePlan(Plan{Version: 1, Steps: []Step{{PackageID: "x"}}})
	if err == nil {
		t.Fatal("expected provider error")
	}
}
