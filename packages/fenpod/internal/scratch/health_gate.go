package scratch

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hardening"
)

// HealthChecks are injectable dependencies for the pre-apply gate (unit tests + later automate).
type HealthChecks struct {
	VerifySetupComplete func(strict bool) (ok bool, summary string)
	Snapshot            func() hardening.DeploymentSnapshot
	RebuildISO          func() (refreshed bool, err error) // optional; nil skips rebuild
}

func HealthGateWarnOnly() bool {
	return env.ApplyHealthGateWarnOnly()
}

func setupCompleteWaitSec() time.Duration {
	raw := os.Getenv("FENPOD_SETUPCOMPLETE_WAIT_SEC")
	if raw == "" {
		return 300 * time.Second
	}
	sec, err := strconv.ParseFloat(raw, 64)
	if err != nil || sec < 0 {
		return 300 * time.Second
	}
	return time.Duration(sec * float64(time.Second))
}

// RunPreApplyHealthGate verifies SetupComplete, ISO freshness, and guest ping before catalog apply.
func RunPreApplyHealthGate(checks HealthChecks, sleep func(time.Duration), now func() time.Time) (bool, []string) {
	if sleep == nil {
		sleep = time.Sleep
	}
	if now == nil {
		now = time.Now
	}
	strict := !HealthGateWarnOnly()
	var errors []string

	deadline := now().Add(setupCompleteWaitSec())
	scOK := false
	scMsg := ""
	for {
		if checks.VerifySetupComplete == nil {
			scOK, scMsg = false, "VerifySetupComplete not configured"
			break
		}
		scOK, scMsg = checks.VerifySetupComplete(strict)
		if scOK || !strict {
			break
		}
		if !now().Before(deadline) {
			break
		}
		sleep(10 * time.Second)
	}
	if !scOK {
		errors = append(errors, scMsg)
	}

	if checks.Snapshot != nil {
		snap := checks.Snapshot()
		if !snap.ProvisioningISOReady {
			// The standalone provisioning ISO is one of two ways to deliver SetupComplete:
			// a repacked install ISO carries the same payload, and then no standalone ISO
			// exists on the host. The guest check above is the authority, so a missing ISO
			// is only reported when that check failed (as a hint for how to repair it).
			if strict && !scOK {
				errors = append(errors, "Provisioning ISO missing on host — to deliver SetupComplete again run fenpod build-provisioning-iso, or rebuild with project up --from-scratch.")
			}
		} else if snap.ProvisioningISOCurrent != nil && !*snap.ProvisioningISOCurrent {
			refreshed := false
			var rebuildErr error
			if checks.RebuildISO != nil {
				var ok bool
				ok, rebuildErr = checks.RebuildISO()
				refreshed = ok && rebuildErr == nil
			}
			if !refreshed {
				msg := "Provisioning ISO is stale vs scripts/catalog — run fenpod build-provisioning-iso or project up --from-scratch."
				if rebuildErr != nil {
					msg = msg + " Rebuild attempt failed: " + rebuildErr.Error()
				}
				if strict {
					errors = append(errors, msg)
				}
			}
		}
		if snap.GuestPingOK != nil && !*snap.GuestPingOK {
			msg := "Guest ping failed — Guest agent not reachable."
			if strict {
				errors = append(errors, msg)
			}
		}
	}

	if len(errors) > 0 {
		return false, errors
	}
	return true, nil
}

// FormatHealthGateFailure returns the fail-closed headline + hint (CLI/TUI later).
func FormatHealthGateFailure(errors []string) string {
	msg := "Pre-apply deployment health gate failed (fail closed)"
	for _, e := range errors {
		msg += "\n  • " + e
	}
	msg += "\nSet FENPOD_APPLY_HEALTH_GATE_WARN_ONLY=1 to warn instead of abort, or fix issues and re-run project state apply --guest."
	return msg
}

func HealthGateError(errors []string) error {
	if len(errors) == 0 {
		return nil
	}
	return fmt.Errorf("%s", FormatHealthGateFailure(errors))
}
