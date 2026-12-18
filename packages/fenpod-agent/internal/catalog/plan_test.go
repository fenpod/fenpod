package catalog

import (
	"context"
	"testing"
)

func TestValidatePlanVersion(t *testing.T) {
	err := ValidatePlan(Plan{Version: 2, Steps: []Step{{PackageID: "x", Provider: "exe"}}})
	if err == nil {
		t.Fatal("expected version error")
	}
}

func TestValidatePlanRequiresFields(t *testing.T) {
	err := ValidatePlan(Plan{Version: 1, Steps: []Step{{Provider: "exe"}}})
	if err == nil {
		t.Fatal("expected package_id error")
	}
	err = ValidatePlan(Plan{Version: 1, Steps: []Step{{PackageID: "x"}}})
	if err == nil {
		t.Fatal("expected provider error")
	}
}

func TestValidatePlanOK(t *testing.T) {
	if err := ValidatePlan(Plan{
		Version: 1,
		Steps:   []Step{{PackageID: "pkg", Provider: "winget", Install: []byte(`{"winget_id":"App"}`)}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestIsSuccessExitCodes(t *testing.T) {
	if !IsSuccess(0) || !IsSuccess(3010) || !IsSuccess(1641) {
		t.Fatal("expected success codes")
	}
	if IsSuccess(1) {
		t.Fatal("exit 1 should not be success")
	}
}

func TestCatalogRebootExit(t *testing.T) {
	if CatalogRebootExit != 301 {
		t.Fatalf("CatalogRebootExit=%d want 301", CatalogRebootExit)
	}
}

func TestRunPlanEmpty(t *testing.T) {
	result, err := RunPlan(context.Background(), Plan{Version: 1, Steps: []Step{}}, nil, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != ExitSuccess {
		t.Fatalf("exit=%d", result.ExitCode)
	}
}
