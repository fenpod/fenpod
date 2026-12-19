package agent

import (
	"fmt"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// Newer guest agents tell work from load: they report how long no setup, servicing
// or installer work has run (ignoring overall CPU use and "reboot needed" flags),
// when the servicing stack last worked, and whether the desktop is up. The host then
// decides on those facts instead of on fixed waits. Older agents report none of this
// (ActivityBased is false) and keep the earlier, time-based rules.

// WorkBusyReasons filters busy labels down to work in progress: setup, servicing,
// installers, scans. Overall CPU load and "reboot needed" flags are left out.
func WorkBusyReasons(busy []string) []string {
	var out []string
	for _, b := range busy {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(b)), "cpu ") || IsRebootPendingBusyLabel(b) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// quietForRebootBySignals decides whether Windows can be restarted now. servicingRecent
// is true while the servicing stack worked less than afterServicing ago; a wait that
// ends in that state must not reboot.
func quietForRebootBySignals(q Quiescence, minQuiet, afterServicing time.Duration) (ok, servicingRecent bool, detail string) {
	servicingRecent = q.ServicingIdleSeconds >= 0 &&
		time.Duration(q.ServicingIdleSeconds)*time.Second < afterServicing
	// afterServicing is a timer that covers the gaps between servicing bursts.
	// Windows gives a better answer by itself: it keeps the servicing stack loaded
	// through those gaps and unloads it when no work is left. Once it has stayed
	// unloaded for a few samples, the timer has nothing more to wait for.
	unloaded := false
	if servicingRecent && env.ServicingUnloadSignal() && q.ServicingUnloadedSeconds >= 0 &&
		time.Duration(q.ServicingUnloadedSeconds)*time.Second >= servicingUnloadedConfirm {
		servicingRecent, unloaded = false, true
	}
	if work := WorkBusyReasons(q.Busy); len(work) > 0 {
		return false, servicingRecent || windowsServicingActive(work), strings.Join(work, "; ")
	}
	workQuiet := time.Duration(q.WorkQuietForSeconds) * time.Second
	if workQuiet < minQuiet {
		return false, servicingRecent, fmt.Sprintf("no setup or installer work for %s (need %s)", workQuiet, minQuiet)
	}
	if servicingRecent {
		return false, true, fmt.Sprintf("Windows servicing last worked %ds ago (need %s)",
			q.ServicingIdleSeconds, afterServicing)
	}
	if unloaded {
		return true, false, fmt.Sprintf("no setup or installer work for %s; Windows unloaded its servicing stack %ds ago",
			workQuiet, q.ServicingUnloadedSeconds)
	}
	return true, false, fmt.Sprintf("no setup, servicing or installer work for %s", workQuiet)
}

// servicingUnloadedConfirm is how long the servicing stack must have stayed
// unloaded before that counts (three of the agent's 5-second samples).
const servicingUnloadedConfirm = 15 * time.Second

// RebootReadySignals are the thresholds for readyAfterRebootBySignals.
type RebootReadySignals struct {
	// MinUptime is the least OS uptime, a floor under the other checks.
	MinUptime time.Duration
	// WorkQuiet is how long no setup, servicing or installer work must have run.
	WorkQuiet time.Duration
	// DesktopFallback is the OS uptime after which a missing desktop no longer
	// blocks (guests without automatic sign-in or without the Windows shell).
	DesktopFallback time.Duration
}

// readyAfterRebootBySignals decides whether a guest that answers /v1/ready after a
// restart has finished starting: Windows setup is complete, nothing is being
// installed or serviced, and the user is signed in at the desktop.
func readyAfterRebootBySignals(q Quiescence, osUptime time.Duration, s RebootReadySignals) (bool, string) {
	if osUptime < s.MinUptime {
		return false, fmt.Sprintf("Windows has been up %s (need %s)", osUptime.Round(time.Second), s.MinUptime)
	}
	if !q.WindowsSetupComplete {
		return false, "Windows setup still in progress"
	}
	if work := WorkBusyReasons(q.Busy); len(work) > 0 {
		return false, "Windows is busy: " + strings.Join(work, "; ")
	}
	if quiet := time.Duration(q.WorkQuietForSeconds) * time.Second; quiet < s.WorkQuiet {
		return false, fmt.Sprintf("no setup or installer work for %s (need %s)", quiet, s.WorkQuiet)
	}
	if !q.InteractiveDesktop && osUptime < s.DesktopFallback {
		return false, fmt.Sprintf("waiting for the desktop sign-in (Windows up %s; continuing without it at %s)",
			osUptime.Round(time.Second), s.DesktopFallback)
	}
	return true, ""
}
