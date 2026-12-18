package hardening

import (
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func TestVerifyGuestSetupCompleteOK(t *testing.T) {
	root := env.ProvisioningGuestRootWin()
	guest := MapGuest{
		root + `\setupcomplete.log`: "2026-01-01 fenpod-setupcomplete start\n2026-01-01 fenpod-setupcomplete ok\n",
		AgentReadyJSONPath:          `{"ready": true}`,
	}
	strict := true
	res := VerifyGuestSetupComplete(guest, &strict)
	if !res.OK || res.Summary != "ok" {
		t.Fatalf("%+v", res)
	}
}

func TestVerifyGuestSetupCompleteFailClosed(t *testing.T) {
	root := env.ProvisioningGuestRootWin()
	guest := MapGuest{
		root + `\setupcomplete.log`: "2026-01-01 fenpod-setupcomplete start\n2026-01-01 ERR boom\n",
	}
	strict := true
	res := VerifyGuestSetupComplete(guest, &strict)
	if res.OK {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Summary, "SetupComplete failed") {
		t.Fatalf("%s", res.Summary)
	}
}

func TestVerifyGuestSetupCompleteWarnOnly(t *testing.T) {
	t.Setenv("FENPOD_SETUPCOMPLETE_WARN_ONLY", "1")
	guest := MapGuest{}
	res := VerifyGuestSetupComplete(guest, nil)
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Summary, "No provisioning log") {
		t.Fatalf("%s", res.Summary)
	}
}

func TestVerifyGuestSetupCompleteReadyJSONBlocks(t *testing.T) {
	root := env.ProvisioningGuestRootWin()
	guest := MapGuest{
		root + `\setupcomplete.log`: "fenpod-setupcomplete ok\n",
		AgentReadyJSONPath:          `{"ready": false}`,
	}
	strict := true
	res := VerifyGuestSetupComplete(guest, &strict)
	if res.OK {
		t.Fatalf("%+v", res)
	}
	if res.Status != "incomplete" {
		t.Fatalf("%+v", res)
	}
}

func TestAuditExistingVMFlagsStaleISO(t *testing.T) {
	stale := false
	ping := true
	prov := true
	warnings := AuditExistingVMDeployment(DeploymentSnapshot{
		VMExists:               true,
		VMRunning:              true,
		VMState:                "running",
		ProvisioningISOReady:   true,
		ProvisioningISOCurrent: &stale,
		GuestPingOK:            &ping,
		GuestProvisionOK:       &prov,
	})
	if len(warnings) == 0 || !strings.Contains(strings.ToLower(warnings[0]), "stale") {
		t.Fatalf("%v", warnings)
	}
}

func TestAuditExistingVMMissingISO(t *testing.T) {
	warnings := AuditExistingVMDeployment(DeploymentSnapshot{ProvisioningISOReady: false})
	if len(warnings) == 0 || !strings.Contains(warnings[0], "missing") {
		t.Fatalf("%v", warnings)
	}
}

func TestAuditExistingVMNoISOWarningWhenProvisioningIsEmbedded(t *testing.T) {
	warnings := AuditExistingVMDeployment(DeploymentSnapshot{ProvisioningISOReady: false, ProvisioningEmbedded: true})
	for _, w := range warnings {
		if strings.Contains(w, "Provisioning ISO") {
			t.Fatalf("no provisioning ISO warning expected for an embedded install: %v", warnings)
		}
	}
}
