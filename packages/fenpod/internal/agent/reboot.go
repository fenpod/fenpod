package agent

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// WaitReadyAfterRebootOptions mirrors Python wait_ready_after_reboot_stable.
// Zero Timeout/Poll/StablePolls fall back to FENPOD_GUEST_REBOOT_* defaults.
// MinUptime is used as-is (0 skips the uptime gate); use DefaultWaitReadyAfterRebootOptions for production.
type WaitReadyAfterRebootOptions struct {
	Timeout     time.Duration
	Poll        time.Duration
	StablePolls int
	MinUptime   time.Duration
	Sleep       func(time.Duration)
	// OnTick receives wait progress (elapsed + last detail) about once per ProgressEvery.
	OnTick        func(elapsed time.Duration, detail string)
	ProgressEvery time.Duration
}

// DefaultWaitReadyAfterRebootOptions returns production reboot-wait settings from env.
func DefaultWaitReadyAfterRebootOptions() WaitReadyAfterRebootOptions {
	return WaitReadyAfterRebootOptions{
		Timeout:     time.Duration(env.GuestRebootWaitMaxAttempts()) * env.GuestRebootWaitInterval(),
		Poll:        env.GuestRebootWaitInterval(),
		StablePolls: env.GuestRebootReadyStablePolls(),
		MinUptime:   env.GuestRebootMinUptime(),
	}
}

// WaitReadyAfterRebootStable waits until /v1/ready succeeds, agent uptime exceeds
// MinUptime (when > 0), and readiness holds for StablePolls consecutive polls.
func (c Client) WaitReadyAfterRebootStable(opts WaitReadyAfterRebootOptions) (bool, string) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = time.Duration(env.GuestRebootWaitMaxAttempts()) * env.GuestRebootWaitInterval()
	}
	poll := opts.Poll
	if poll <= 0 {
		poll = env.GuestRebootWaitInterval()
	}
	stable := opts.StablePolls
	if stable <= 0 {
		stable = env.GuestRebootReadyStablePolls()
	}
	minUptimeSec := int(opts.MinUptime / time.Second)
	sleep := opts.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}

	started := time.Now()
	deadline := started.Add(timeout)
	last := "agent not ready after reboot"
	consecutive := 0
	progressEvery := opts.ProgressEvery
	if progressEvery <= 0 {
		progressEvery = 30 * time.Second
	}
	lastProgress := time.Time{}
	clearedStuckMarker := false
	extendedForUptime := false
	// fastPoll is the pace while the agent is still down, and between checks once
	// the guest reports activity signals. The older fixed-uptime rules keep poll.
	fastPoll := minDur(poll, env.GuestRebootFastPoll())
	signalMode := false
	for time.Now().Before(deadline) {
		pause := poll
		infoMissing := false
		ok, detail := c.ReadyDetail(minDur(poll, 15*time.Second))
		if !ok {
			pause = fastPoll
			consecutive = 0
			if detail != "" {
				last = detail
			} else {
				last = "agent not ready after reboot"
			}
			// Host fallback: agent /v1/ready stuck on reboot marker after a real
			// reboot when guest RTC skew prevents marker reconcile (LastBoot before
			// requestedAt). Clear once when OS uptime looks post-reboot.
			if !clearedStuckMarker && strings.Contains(strings.ToLower(last), "reboot marker") &&
				time.Since(started) >= opts.MinUptime {
				if c.maybeClearStuckRebootMarker(minDur(poll, 5*time.Second), minUptimeSec) {
					clearedStuckMarker = true
					last = "cleared stuck guest reboot marker (clock skew); re-polling ready"
				}
			}
		} else if minUptimeSec > 0 {
			// Bound Info tightly: a hung /v1/info (CBS.log lock during WU) must not
			// burn the whole poll budget as fake uptime=0.
			info := c.Info(minDur(poll, 3*time.Second))
			if info == nil && signalMode {
				// The guest reports activity signals, so only a positive signal check
				// counts. A missing /v1/info (often servicing holding CBS.log) is no
				// evidence of readiness: keep the count and wait the normal interval.
				infoMissing = true
				last = "agent ready but /v1/info unavailable — waiting for guest activity signals"
			} else if info == nil {
				// /v1/info can hang or fail while /v1/ready still works. Fall back to
				// ready stability so we do not treat a missing info as eternal uptime=0.
				consecutive++
				last = "agent ready but /v1/info unavailable — using ready stability"
				if consecutive >= stable {
					return true, ""
				}
			} else {
				// Prefer OS uptime: agent process uptime resets on service restart and
				// can under-report after a long feature-finalize boot.
				uptime := info.UptimeSeconds
				uptimeKind := "agent"
				if info.OSUptimeSeconds > 0 {
					uptime = info.OSUptimeSeconds
					uptimeKind = "os"
				}
				if q := QuiescenceFromInfo(info); q.ActivityBased && uptimeKind == "os" && env.GuestActivitySignals() {
					// The guest reports what it is doing: decide on that, not on a
					// fixed uptime. The fixed gate stays as the fallback for a guest
					// whose desktop never appears.
					signalMode = true
					ready, why := readyAfterRebootBySignals(q, time.Duration(uptime)*time.Second, RebootReadySignals{
						MinUptime:       env.GuestRebootSignalMinUptime(),
						WorkQuiet:       env.GuestRebootSignalWorkQuiet(),
						DesktopFallback: opts.MinUptime,
					})
					if ready {
						consecutive++
						if consecutive >= stable {
							return true, ""
						}
						last = fmt.Sprintf("guest ready (%d of %d checks)", consecutive, stable)
					} else {
						consecutive = 0
						last = why
					}
				} else if uptime < minUptimeSec {
					consecutive = 0
					last = fmt.Sprintf(
						"agent ready but %s uptime %ds < %ds (Windows may still be finalizing optional features)",
						uptimeKind, uptime, minUptimeSec,
					)
					// Feature-finalize ("You're X% there") often consumes most of the
					// ready budget. Once the agent is back, always leave enough wall
					// time for the uptime gate + stable polls instead of failing at
					// e.g. 88s < 120s with seconds left on the clock.
					if !extendedForUptime {
						need := time.Duration(minUptimeSec-uptime)*time.Second +
							time.Duration(stable+1)*poll + 30*time.Second
						if time.Until(deadline) < need {
							deadline = time.Now().Add(need)
							extendedForUptime = true
							last = fmt.Sprintf("%s; extended reboot wait by %s for uptime gate",
								last, need.Round(time.Second))
						}
					}
				} else {
					consecutive++
					if consecutive >= stable {
						return true, ""
					}
				}
			}
		} else {
			consecutive++
			if consecutive >= stable {
				return true, ""
			}
		}
		if opts.OnTick != nil && (lastProgress.IsZero() || time.Since(lastProgress) >= progressEvery) {
			opts.OnTick(time.Since(started).Round(time.Second), last)
			lastProgress = time.Now()
		}
		if signalMode && !infoMissing {
			pause = fastPoll
		}
		sleep(pause)
	}
	return false, last
}

func minDur(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

// maybeClearStuckRebootMarker writes completed=true on the guest reboot marker when
// OS uptime indicates a reboot already happened but /v1/ready still reports the marker.
func (c Client) maybeClearStuckRebootMarker(infoTimeout time.Duration, minUptimeSec int) bool {
	info := c.Info(infoTimeout)
	if info == nil {
		return false
	}
	osUp := info.OSUptimeSeconds
	if osUp <= 0 {
		return false
	}
	if minUptimeSec > 0 && osUp < minUptimeSec {
		return false
	}
	// Guard against clearing on a long-lived pre-reboot guest.
	if osUp > 2*3600 {
		return false
	}
	workdir := strings.TrimSpace(info.Workdir)
	if workdir == "" {
		workdir = `C:\ProgramData\FenpodAgent`
	}
	guestPath := strings.TrimRight(workdir, `/\`) + `\reboot\pending.json`
	payload := fmt.Sprintf(
		`{"completed":true,"completedAt":%q,"reason":"host-cleared-clock-skew"}`+"\n",
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err := c.WriteFileWithTimeout(guestPath, []byte(payload), infoTimeout); err != nil {
		return false
	}
	return true
}

// RequestReboot schedules POST /v1/reboot on the guest agent.
// Uses a longer per-attempt timeout: after SetupComplete the agent can stall
// briefly while DISM/CBS shut down even though quiescence looks quiet.
func (c Client) RequestReboot(reason string, delaySeconds int) error {
	return c.RequestRebootWithTimeout(reason, delaySeconds, 90*time.Second)
}

// RequestRebootWithTimeout is RequestReboot with an explicit HTTP timeout.
func (c Client) RequestRebootWithTimeout(reason string, delaySeconds int, timeout time.Duration) error {
	if delaySeconds <= 0 {
		delaySeconds = 5
	}
	if strings.TrimSpace(reason) == "" {
		reason = "host-requested"
	}
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	code, body, err := c.request(http.MethodPost, "/v1/reboot", map[string]any{
		"reason":       reason,
		"delaySeconds": delaySeconds,
	}, true, c.timeout(timeout))
	if err != nil {
		return err
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("agent reboot HTTP %d: %v", code, body)
	}
	return nil
}

// RebootAcceptedError means POST /v1/reboot was sent and the agent dropped the
// connection (reset/EOF). That is the reboot starting, not a missed request.
// Callers must wait for the guest to come back and must not issue QMP on top.
type RebootAcceptedError struct {
	Err error
}

func (e *RebootAcceptedError) Error() string {
	if e == nil || e.Err == nil {
		return "reboot accepted"
	}
	return e.Err.Error()
}

func (e *RebootAcceptedError) Unwrap() error { return e.Err }

// RebootRequestLikelyAccepted reports transport errors that happen after the
// reboot POST reached the agent. Connection refused and timeouts are excluded:
// those mean the request may never have been processed.
func RebootRequestLikelyAccepted(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	if strings.Contains(s, "connection refused") || strings.Contains(s, "deadline exceeded") || strings.Contains(s, "timeout") {
		return false
	}
	return strings.Contains(s, "connection reset") ||
		strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "unexpected eof") ||
		strings.Contains(s, "eof")
}

// RequestRebootRetry tries RequestReboot up to attempts times with linear backoff.
// attemptTimeout is the HTTP budget per try (default 90s).
// A connection drop after the POST returns *RebootAcceptedError and stops the loop.
func (c Client) RequestRebootRetry(reason string, delaySeconds, attempts int, attemptTimeout time.Duration) error {
	if attempts <= 0 {
		attempts = 3
	}
	if attemptTimeout <= 0 {
		attemptTimeout = 90 * time.Second
	}
	var last error
	for i := 1; i <= attempts; i++ {
		err := c.RequestRebootWithTimeout(reason, delaySeconds, attemptTimeout)
		if err == nil {
			return nil
		}
		if RebootRequestLikelyAccepted(err) {
			return &RebootAcceptedError{Err: err}
		}
		last = err
		if i < attempts {
			time.Sleep(time.Duration(i) * 2 * time.Second)
		}
	}
	return fmt.Errorf("agent /v1/reboot failed after %d attempts: %w", attempts, last)
}

// Quiescence is the guest /v1/info quiescence object.
type Quiescence struct {
	WindowsSetupComplete bool
	Quiet                bool
	QuietForSeconds      int
	CPUBusyPercent       int
	Busy                 []string
	Detail               []string
	// The fields below come from agents that tell work from load (ActivityBased).
	ActivityBased        bool
	Resident             []string
	WorkQuietForSeconds  int
	ServicingIdleSeconds int // -1: servicing has not worked since tracking began
	// ServicingUnloadedSeconds: how long Windows has had its servicing stack
	// unloaded; -1 while it is loaded, unknown, or the agent does not report it.
	ServicingUnloadedSeconds int
	TrackedForSeconds        int
	InteractiveDesktop       bool
}

// QuiescenceFromInfo extracts quiescence from a /v1/info payload (Raw or live Info).
func QuiescenceFromInfo(info *Info) Quiescence {
	if info == nil || info.Raw == nil {
		return Quiescence{}
	}
	raw, _ := info.Raw["quiescence"].(map[string]any)
	if raw == nil {
		return Quiescence{}
	}
	q := Quiescence{
		WindowsSetupComplete: raw["windowsSetupComplete"] == true,
		Quiet:                raw["quiet"] == true,
		ActivityBased:        raw["activityBased"] == true,
		InteractiveDesktop:   raw["interactiveDesktop"] == true,
		ServicingIdleSeconds: -1,

		ServicingUnloadedSeconds: -1,
	}
	if p := intPtr(raw["servicingUnloadedSeconds"]); p != nil {
		q.ServicingUnloadedSeconds = *p
	}
	if p := intPtr(raw["workQuietForSeconds"]); p != nil {
		q.WorkQuietForSeconds = *p
	}
	if p := intPtr(raw["servicingIdleSeconds"]); p != nil {
		q.ServicingIdleSeconds = *p
	}
	if p := intPtr(raw["trackedForSeconds"]); p != nil {
		q.TrackedForSeconds = *p
	}
	if list, ok := raw["resident"].([]any); ok {
		for _, b := range list {
			q.Resident = append(q.Resident, fmt.Sprint(b))
		}
	}
	if p := intPtr(raw["quietForSeconds"]); p != nil {
		q.QuietForSeconds = *p
	}
	if p := intPtr(raw["cpuBusyPercent"]); p != nil {
		q.CPUBusyPercent = *p
	}
	if list, ok := raw["busy"].([]any); ok {
		for _, b := range list {
			q.Busy = append(q.Busy, fmt.Sprint(b))
		}
	}
	if list, ok := raw["detail"].([]any); ok {
		for _, d := range list {
			q.Detail = append(q.Detail, fmt.Sprint(d))
		}
	}
	return q
}

// ActiveBusyReasons filters quiescence busy labels down to work that should
// delay a reboot. Reboot-pending / packages-pending registry signals are
// ignored — those mean reboot is needed, not that active work is running.
func ActiveBusyReasons(busy []string) []string {
	var out []string
	for _, b := range busy {
		if IsRebootPendingBusyLabel(b) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// RebootPendingReasons returns CBS/WU registry busy labels that mean the guest
// needs a reboot (not that TiWorker is still installing).
func RebootPendingReasons(busy []string) []string {
	var out []string
	for _, b := range busy {
		if IsRebootPendingBusyLabel(b) {
			out = append(out, b)
		}
	}
	return out
}

// IsRebootPendingBusyLabel reports CBS/WU "reboot needed" quiescence labels.
func IsRebootPendingBusyLabel(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "reboot pending") ||
		strings.Contains(lower, "reboot required") ||
		strings.Contains(lower, "reboot in progress") ||
		strings.Contains(lower, "packages pending")
}

// servicingUnsettledPrefix marks a quiet-wait that saw DISM/TiWorker/TrustedInstaller
// and never stayed clear long enough. Callers must not reboot on that result.
const servicingUnsettledPrefix = "windows servicing still unsettled"

// ServicingUnsettledDetail reports a WaitQuietForReboot failure that must not reboot.
func ServicingUnsettledDetail(detail string) bool {
	return strings.Contains(strings.ToLower(detail), servicingUnsettledPrefix)
}

func windowsServicingActive(busy []string) bool {
	for _, b := range busy {
		l := strings.ToLower(b)
		if strings.Contains(l, "trustedinstaller") || strings.Contains(l, "tiworker") || strings.Contains(l, "dism") {
			return true
		}
	}
	return false
}

// WaitQuietForRebootOptions configures the pre-reboot active-work drain.
type WaitQuietForRebootOptions struct {
	Timeout  time.Duration
	MinQuiet time.Duration
	Poll     time.Duration
	Sleep    func(time.Duration)
	// AfterServicingQuiet replaces MinQuiet once DISM, TiWorker, or
	// TrustedInstaller has been seen in this drain. A 30s gap between
	// servicing bursts is not a safe reboot window.
	AfterServicingQuiet time.Duration
	// ServicingTimeout is the absolute budget from the start of the drain once
	// servicing has been seen. Zero keeps Timeout. When it elapses with servicing
	// unsettled, ok is false and detail starts with servicingUnsettledPrefix.
	ServicingTimeout time.Duration
	// OnTick receives active busy labels plus optional guest detail (CBS/DISM tails).
	OnTick func(elapsed time.Duration, activeBusy []string, guestDetail []string)
}

// WaitQuietForReboot polls /v1/info until active busy work has been clear for
// MinQuiet (or AfterServicingQuiet once servicing was seen), or the budget
// elapses. ok=false with a non-servicing detail means the caller may still reboot.
func (c Client) WaitQuietForReboot(opts WaitQuietForRebootOptions) (ok bool, detail string) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = env.PostSetupCompleteQuietWait()
	}
	minQuiet := opts.MinQuiet
	if minQuiet < 0 {
		minQuiet = 0
	}
	poll := opts.Poll
	if poll <= 0 {
		poll = 5 * time.Second
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}

	started := time.Now()
	deadline := started.Add(timeout)
	quietSince := time.Time{}
	servicingSeen := false
	lastDetail := "waiting for guest quiescence"
	for {
		if servicingSeen && opts.ServicingTimeout > 0 {
			deadline = started.Add(opts.ServicingTimeout)
		}
		if !time.Now().Before(deadline) {
			break
		}
		info := c.Info(minDur(poll, 15*time.Second))
		q := QuiescenceFromInfo(info)
		if q.ActivityBased && env.GuestActivitySignals() {
			ok, recent, why := quietForRebootBySignals(q, minQuiet, opts.AfterServicingQuiet)
			if ok {
				return true, why
			}
			servicingSeen = recent
			lastDetail = why
			if len(q.Detail) > 0 && len(WorkBusyReasons(q.Busy)) > 0 {
				lastDetail = lastDetail + " | " + strings.Join(q.Detail, " | ")
			}
			if opts.OnTick != nil {
				opts.OnTick(time.Since(started).Round(time.Second), []string{why}, q.Detail)
			}
			sleep(poll)
			continue
		}
		active := ActiveBusyReasons(q.Busy)
		if opts.OnTick != nil {
			opts.OnTick(time.Since(started).Round(time.Second), active, q.Detail)
		}
		need := minQuiet
		if windowsServicingActive(active) {
			servicingSeen = true
			quietSince = time.Time{}
		}
		if len(active) == 0 {
			if servicingSeen && opts.AfterServicingQuiet > need {
				need = opts.AfterServicingQuiet
			}
			if quietSince.IsZero() {
				quietSince = time.Now()
			}
			if time.Since(quietSince) >= need {
				return true, fmt.Sprintf("guest quiet for %s", time.Since(quietSince).Round(time.Second))
			}
			lastDetail = fmt.Sprintf("quiet for %s (need %s)", time.Since(quietSince).Round(time.Second), need)
		} else {
			quietSince = time.Time{}
			lastDetail = strings.Join(active, "; ")
			if len(q.Detail) > 0 {
				lastDetail = lastDetail + " | " + strings.Join(q.Detail, " | ")
			}
		}
		sleep(poll)
	}
	if servicingSeen {
		return false, servicingUnsettledPrefix + ": " + lastDetail
	}
	return false, lastDetail
}

// ErrShutdownUnsupported means the guest agent has no clean-shutdown endpoint (an
// agent older than this host). Callers fall back to the ACPI power button.
var ErrShutdownUnsupported = fmt.Errorf("guest agent does not support shutdown")

// RequestShutdown asks the guest agent to turn Windows off cleanly (a full shutdown,
// no fast-startup hibernation). A dropped connection after the request was sent
// counts as accepted.
func (c Client) RequestShutdown(reason string, delaySeconds int, timeout time.Duration) error {
	if delaySeconds <= 0 {
		delaySeconds = 2
	}
	if strings.TrimSpace(reason) == "" {
		reason = "host-shutdown"
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	code, body, err := c.request(http.MethodPost, "/v1/shutdown", map[string]any{
		"reason":       reason,
		"delaySeconds": delaySeconds,
	}, true, c.timeout(timeout))
	if err != nil {
		if RebootRequestLikelyAccepted(err) {
			return nil
		}
		return err
	}
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		return ErrShutdownUnsupported
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("agent shutdown HTTP %d: %v", code, body)
	}
	return nil
}
