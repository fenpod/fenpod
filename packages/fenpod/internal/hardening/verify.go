package hardening

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
)

const (
	AgentReadyJSONPath    = `C:\ProgramData\FenpodAgent\ready.json`
	UnattendedInstallLog  = `C:\ProgramData\fenpod\logs\unattended-install.log`
	setupCompleteOKMarker = `\setupcomplete.ok`
)

// GuestFiles abstracts guest path existence + text reads (agent or mock).
type GuestFiles interface {
	Exists(path string) bool
	ReadText(path string) string
}

func SetupCompleteLogPaths() []string {
	root := env.ProvisioningGuestRootWin()
	return []string{
		root + `\setupcomplete.log`,
		`C:\ProgramData\fenpod\logs\setupcomplete.log`,
	}
}

type VerifyResult struct {
	OK      bool
	Summary string
	Status  string
	LogPath string
}

// VerifyGuestSetupComplete fail-closed checks SYSTEM provisioning ran during Windows setup.
func VerifyGuestSetupComplete(guest GuestFiles, strict *bool) VerifyResult {
	isStrict := true
	if strict != nil {
		isStrict = *strict
	} else if env.SetupCompleteWarnOnly() {
		isStrict = false
	} else if p := ext.GetProvisioningPolicy(); p != nil && !p.FailClosed() {
		// Community default policy is warn-only unless env forces strict.
		isStrict = false
	}

	var entries [][2]string
	for _, candidate := range SetupCompleteLogPaths() {
		if guest.Exists(candidate) {
			body := guest.ReadText(candidate)
			if strings.TrimSpace(body) != "" {
				entries = append(entries, [2]string{candidate, body})
			}
		}
	}
	if guest.Exists(UnattendedInstallLog) {
		body := guest.ReadText(UnattendedInstallLog)
		if strings.TrimSpace(body) != "" {
			entries = append(entries, [2]string{UnattendedInstallLog, body})
		}
	}

	logPath, logText, status, issues := provision.ResolveSetupCompleteLog(entries)
	okMarker := env.ProvisioningGuestRootWin() + setupCompleteOKMarker
	if status != "ok" && guest.Exists(okMarker) {
		status, issues = "ok", nil
	}

	if strings.TrimSpace(logText) == "" && status != "ok" {
		summary := fmt.Sprintf(
			"No provisioning log at %s (or mirror under C:\\ProgramData\\fenpod\\logs) — this VM may predate SYSTEM provisioning. Recreate with fenpod create-vm (default SYSTEM provisioning; do not use --no-system-provisioning). Existing disks do not re-run SetupComplete.",
			SetupCompleteLogPaths()[0],
		)
		if isStrict {
			return VerifyResult{OK: false, Summary: summary, Status: status, LogPath: logPath}
		}
		return VerifyResult{OK: true, Summary: summary, Status: status, LogPath: logPath}
	}

	if status == "ok" {
		readyText := ""
		if guest.Exists(AgentReadyJSONPath) {
			readyText = guest.ReadText(AgentReadyJSONPath)
		}
		if strings.TrimSpace(readyText) != "" {
			rstatus, rissues := provision.ParseAgentReadyJSON(readyText)
			if rstatus != "ok" {
				issues = rissues
				if len(issues) == 0 {
					issues = []string{"agent ready.json not ok"}
				}
				status = "incomplete"
			} else {
				return VerifyResult{
					OK: true, Summary: "ok", Status: "ok", LogPath: logPath,
				}
			}
		} else {
			return VerifyResult{OK: true, Summary: "ok", Status: "ok", LogPath: logPath}
		}
	}

	var summary string
	switch status {
	case "failed":
		summary = "SetupComplete failed — see " + logPath
	case "incomplete":
		summary = "SetupComplete incomplete — see " + logPath
	default:
		summary = "SetupComplete log unreadable or ambiguous — see " + logPath
	}
	if len(issues) > 0 {
		n := len(issues)
		if n > 5 {
			n = 5
		}
		summary = summary + "\n  " + strings.Join(issues[:n], "\n  ")
	}
	if isStrict {
		return VerifyResult{OK: false, Summary: summary, Status: status, LogPath: logPath}
	}
	return VerifyResult{OK: true, Summary: summary, Status: status, LogPath: logPath}
}

// DeploymentSnapshot is the automate skip-create-vm health view (Python WorkflowSnapshot subset).
type DeploymentSnapshot struct {
	VMExists               bool
	VMRunning              bool
	VMState                string
	ProvisioningISOReady   bool
	ProvisioningISOCurrent *bool // nil = unknown
	// ProvisioningEmbedded is true when the VM was installed from a repacked install
	// ISO that carries the provisioning payload: no standalone provisioning ISO is
	// expected on the host.
	ProvisioningEmbedded   bool
	GuestPingOK            *bool
	GuestProvisionOK       *bool
	GuestCatalogPlanStale  *bool
	GuestCatalogApplySteps *int
}

func AuditExistingVMDeployment(snap DeploymentSnapshot) []string {
	var warnings []string
	if !snap.ProvisioningISOReady {
		if !snap.ProvisioningEmbedded {
			warnings = append(warnings,
				"Provisioning ISO missing on host — guest may lack SYSTEM SetupComplete payload. Run fenpod build-provisioning-iso or fenpod project up --from-scratch.")
		}
	} else if snap.ProvisioningISOCurrent != nil && !*snap.ProvisioningISOCurrent {
		warnings = append(warnings,
			"Provisioning ISO is stale vs scripts/catalog cache — recreate VM or rebuild ISO before expecting SetupComplete changes.")
	}
	if snap.VMExists && !snap.VMRunning {
		warnings = append(warnings,
			fmt.Sprintf("VM is %s — automate will start it; allow time for guestcontrol.", snap.VMState))
	}
	if snap.VMRunning && snap.GuestPingOK != nil && !*snap.GuestPingOK {
		warnings = append(warnings,
			"Guestcontrol ping failed — finish OOBE/sign-in, repair guest agent networking, or reboot.")
	}
	if snap.GuestPingOK != nil && *snap.GuestPingOK && snap.GuestProvisionOK != nil && !*snap.GuestProvisionOK {
		warnings = append(warnings,
			"Check-GuestProvision failed — VC++/catalog prerequisites may be missing. Run fenpod check-guest --project . for details.")
	}
	if snap.GuestCatalogPlanStale != nil && *snap.GuestCatalogPlanStale {
		warnings = append(warnings,
			"Guest catalog plan is older than state/target.yaml — re-run create-vm, build-provisioning-iso, or apply --guest to refresh.")
	}
	if snap.GuestCatalogApplySteps != nil && *snap.GuestCatalogApplySteps > 0 &&
		snap.GuestProvisionOK != nil && *snap.GuestProvisionOK {
		warnings = append(warnings,
			fmt.Sprintf("Guest catalog apply still pending (%d step(s)): fenpod project state apply --guest", *snap.GuestCatalogApplySteps))
	}
	return warnings
}

// MapGuest is an in-memory GuestFiles for tests.
type MapGuest map[string]string

func (m MapGuest) Exists(path string) bool {
	_, ok := m[path]
	return ok
}

func (m MapGuest) ReadText(path string) string {
	return m[path]
}
