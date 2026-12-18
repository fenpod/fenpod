package guest

import "testing"

func TestCatalogPlanLogStatusEmptyAndComplete(t *testing.T) {
	st, detail := CatalogPlanLogStatus("Empty plan - nothing to install\n", 0)
	if st != "complete" || detail != "empty catalog plan (nothing to install)" {
		t.Fatalf("%s %s", st, detail)
	}
	st, _ = CatalogPlanLogStatus("=== step 11/11 7zip (winget) ===\nCatalog plan complete (11 steps)", 11)
	if st != "complete" {
		t.Fatalf("%s", st)
	}
}

func TestCatalogPlanLogStatusPartialAndStale(t *testing.T) {
	partial := "=== Install-FenpodCatalogPlan start (run=2026-05-20T10:00:00) ===\n" +
		"=== step 2/11 vc-redist-x64 (exe) ===\nStart-Process vc_redist.x64.exe"
	st, detail := CatalogPlanLogStatus(partial, 11)
	if st != "partial" || detail == "" {
		t.Fatalf("%s %s", st, detail)
	}
	stale := "=== Install-FenpodCatalogPlan start (user=FenpodVm) ===\nStart-Process vc_redist.x64.exe"
	st, detail = CatalogPlanLogStatus(stale, 11)
	if st != "stale" {
		t.Fatalf("%s %s", st, detail)
	}
}

func TestCatalogPlanLogStatusStaleLib(t *testing.T) {
	tail := "=== Install-FenpodCatalogPlan start ===\n" +
		"loaded helpers (fenpod-unattended-lib-version: 2) from C:\\ProgramData\\fenpod\\lib\n"
	st, detail := CatalogPlanLogStatus(tail, 11)
	if st != "stale" {
		t.Fatalf("%s %s", st, detail)
	}
}
