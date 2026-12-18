package automate

import (
	"fmt"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/phase"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

type waitGuestConfig struct {
	VMDir        string
	Timeout      time.Duration
	Stall        time.Duration
	ResetMax     int
	ResetOnStall bool
	PollInterval time.Duration
	// ProgressEvery emits periodic wait status (default 60s). Zero disables.
	ProgressEvery time.Duration
	// SetupCompleteMax is the absolute wait ceiling while /v1/ready reports
	// SetupComplete in progress and agent health is up (default 90m). Soft-extends
	// the base Timeout so first-boot specialize is not cut off at 45m.
	SetupCompleteMax time.Duration
	Ready            func(vmDir string, timeout time.Duration) bool
	Health           func(vmDir string) bool
	Reset            func(vmDir string) error
	// BeforeReset runs immediately before Reset (eject / non-bootable guard). Nil skips (tests).
	BeforeReset func(vmDir string) error
	Now         func() time.Time
	Sleep       func(time.Duration)
	ReadyDetail func(vmDir string) string
	Log         func(format string, args ...any)
	// OnProgress is invoked on the ProgressEvery cadence (screenshot hooks).
	OnProgress func(elapsed time.Duration, health, ready bool, detail string)
	// VisualInspect classifies the guest framebuffer. Abort non-nil stops wait-guest
	// (Automatic Repair / setup error). EjectAndReset recovers UEFI "Start boot option"
	// stalls (install USB). Called on progress ticks and before stall QMP reset.
	VisualInspect func(vmDir string, reason string) visualVerdict
	// AfterUEFIRecover runs eject+reset once PreferSoftEject is confirmed (default: recoverUEFIBootStall).
	AfterUEFIRecover func(vmDir string) error
	// InstallReboot resumes a VM frozen at a Windows install reboot (QEMU reboot action).
	// Returns a non-empty detail when it resumed the VM; an error leaves the VM paused.
	InstallReboot func(vmDir string) (string, error)
	// DiskBytes reports install disk allocation (GiB floors / error messages).
	DiskBytes func(vmDir string) int64
	// DiskIOBytes reports guest-visible write activity (query-blockstats wr_bytes).
	// When set, the install stall detector prefers this over DiskBytes.
	DiskIOBytes func(vmDir string) int64
	// InstallStall fails the wait when disk I/O stops growing this long before the agent
	// was ever seen and before install media handoff. Zero disables.
	InstallStall time.Duration
	// InstallHandedOff reports that Setup finished its media phase (stall detector off).
	InstallHandedOff func(vmDir string) bool
	// FirmwareTail returns recent firmware serial console lines for error messages.
	FirmwareTail func(vmDir string) []string
	// HostRecover runs Python-ported install handoff recovery (warm-defer + disk plateau).
	// visual is the latest framebuffer policy (may be nil between progress ticks).
	// Returns a non-empty detail when it relaunched or ejected.
	HostRecover func(vmDir string, visual *handoff.VisualPolicy) (string, error)
	// PostHandoffWarn logs when install media is gone but the agent is still down.
	PostHandoffWarn func(vmDir string)
	// ActivityLine is appended to wait-guest progress (handoff/agent/disk/log).
	ActivityLine func(vmDir string) string
	// QMPEvents receives async QEMU notifications (SHUTDOWN/RESET/GUEST_PANICKED).
	// Compatible with every profile; optional — poll-only when nil.
	QMPEvents <-chan qmp.Event
	// RebindQMPEvents re-opens the event listener after disk-only QEMU relaunch.
	RebindQMPEvents func() <-chan qmp.Event
	// RunState reports QMP runstate ("running", "shutdown", "paused", "guest-panicked", …).
	// Used to catch pvpanic freezes when the GUEST_PANICKED event was missed.
	RunState func(vmDir string) string
}

func setupCompleteInProgress(detail string) bool {
	d := strings.ToLower(detail)
	if strings.Contains(d, "failed") {
		return false
	}
	return strings.Contains(d, "setupcomplete") || strings.Contains(d, "setup complete")
}

// installStallDetector flags Windows Setup as hung when the install disk stops growing
// (port of the Python InstallStallDetector).
type installStallDetector struct {
	limit      time.Duration
	lastBytes  int64
	lastGrowth time.Time
}

// stalledFor returns how long the disk has not grown, or 0 while it is still growing.
// bytes < 0 means the probe failed: slide lastGrowth so QMP gaps do not count as idle
// and never mix a different metric (file size) into the series.
func (d *installStallDetector) stalledFor(now time.Time, bytes int64) time.Duration {
	if bytes < 0 {
		if !d.lastGrowth.IsZero() {
			d.lastGrowth = now
		}
		return 0
	}
	if d.lastGrowth.IsZero() || bytes > d.lastBytes {
		d.lastBytes = bytes
		d.lastGrowth = now
		return 0
	}
	if idle := now.Sub(d.lastGrowth); idle >= d.limit {
		return idle
	}
	return 0
}

func (d *installStallDetector) reset() { d.lastGrowth = time.Time{} }

func rebindQMPEvents(cfg *waitGuestConfig) {
	if cfg == nil || cfg.RebindQMPEvents == nil {
		return
	}
	cfg.QMPEvents = cfg.RebindQMPEvents()
}

// hostRecoverRelaunchedQEMU reports that HostRecover replaced the QEMU process
// (disk-only Stop+Start). Soft eject / ResetVM keep the same process and must not
// Close+Listen the event socket. Markers: MaybeRecover "; qemu-relaunched" or unstick
// "(disk-only relaunch)". Avoid matching Assess "without disk-only relaunch" (substring).
func hostRecoverRelaunchedQEMU(detail string) bool {
	low := strings.ToLower(detail)
	return strings.Contains(low, "qemu-relaunched") || strings.Contains(low, "(disk-only relaunch)")
}

// waitGuestLoop polls until /v1/ready or timeout. After the agent has been seen
// (health or ready), continuous unreachability ≥ Stall triggers QMP reset (up to ResetMax).
func waitGuestLoop(cfg waitGuestConfig) (string, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = time.Sleep
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.Stall <= 0 {
		cfg.Stall = 45 * time.Second
	}
	if cfg.ProgressEvery < 0 {
		cfg.ProgressEvery = 0
	} else if cfg.ProgressEvery == 0 {
		cfg.ProgressEvery = time.Minute
	}
	if cfg.SetupCompleteMax <= 0 {
		cfg.SetupCompleteMax = 2 * time.Hour
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}

	started := cfg.Now()
	deadline := started.Add(cfg.Timeout)
	setupExtended := false
	seen := false
	var unreachableSince time.Time
	resets := 0
	uefiHits := 0
	uefiRecovered := false
	installReboots := 0
	stall := installStallDetector{limit: cfg.InstallStall}
	var lastDetail string
	var lastProgress time.Time
	var lastVisual *handoff.VisualPolicy
	cfg.Log("wait-guest: polling /v1/ready (timeout=%s setupCompleteMax=%s stall=%s installStall=%s) vm=%s",
		cfg.Timeout.Round(time.Second), cfg.SetupCompleteMax.Round(time.Second),
		cfg.Stall.Round(time.Second), cfg.InstallStall.Round(time.Second), cfg.VMDir)

	firmwareNote := func() string {
		if cfg.FirmwareTail == nil {
			return ""
		}
		lines := cfg.FirmwareTail(cfg.VMDir)
		if len(lines) == 0 {
			return ""
		}
		return "\nFirmware serial (tail):\n  " + strings.Join(lines, "\n  ")
	}

	tryInstallReboot := func() error {
		if cfg.InstallReboot == nil {
			return nil
		}
		detail, err := cfg.InstallReboot(cfg.VMDir)
		if err != nil {
			return err
		}
		if detail != "" {
			// Lock-busy is a retry signal while HostRecover owns the freeze — still
			// clear the install-stall clock, but do not inflate installReboots.
			stall.reset()
			unreachableSince = time.Time{}
			if strings.Contains(strings.ToLower(detail), "lock busy") {
				cfg.Log("wait-guest: install reboot freeze — %s", detail)
				return nil
			}
			installReboots++
			cfg.Log("wait-guest: Windows install reboot %d — %s", installReboots, detail)
		}
		return nil
	}

	drainQMPEvents := func() error {
		if cfg.QMPEvents == nil && cfg.RebindQMPEvents != nil {
			// Prior Listen failed or stream ended; retry each poll until the socket is back.
			rebindQMPEvents(&cfg)
		}
		if cfg.QMPEvents == nil {
			return nil
		}
		for {
			select {
			case ev, ok := <-cfg.QMPEvents:
				if !ok {
					cfg.QMPEvents = nil
					// Listener died (QEMU bounce, socket error). Rebind so we do not
					// silently drop SHUTDOWN/GUEST_PANICKED for the rest of wait-guest.
					if cfg.RebindQMPEvents != nil {
						cfg.Log("wait-guest: QMP event stream ended — rebinding listener")
						rebindQMPEvents(&cfg)
					}
					return nil
				}
				cfg.Log("wait-guest: QMP %s", qmp.FormatEvent(ev))
				if ev.IsGuestPanic() {
					return fmt.Errorf(
						"guest panicked during install wait (%s); VM left paused for inspection (pvpanic)%s",
						qmp.FormatEvent(ev), firmwareNote(),
					)
				}
				if ev.IsHostDriven() {
					continue
				}
				if ev.IsGuestReboot() {
					if err := tryInstallReboot(); err != nil {
						return err
					}
				}
			default:
				return nil
			}
		}
	}

	applyVisual := func(reason string) (visualVerdict, error) {
		if cfg.VisualInspect == nil {
			return visualVerdict{}, nil
		}
		v := cfg.VisualInspect(cfg.VMDir, reason)
		if v.Phase != phase.PhaseUnknown {
			vp := phase.HandoffPolicyForPhase(v.Phase).ToHandoffVisual()
			vp.Confidence = v.Confidence
			vp.Phase = string(v.Phase)
			vp.ObservedAt = cfg.Now()
			lastVisual = &vp
		} else {
			// Python re-classifies every assess; unknown/capture-fail must not keep a
			// prior ExtendWait sample vetoing force_cap after the guest has moved on.
			lastVisual = nil
		}
		if v.Abort != nil {
			return v, v.Abort
		}
		if v.EjectAndReset {
			uefiHits++
		} else {
			uefiHits = 0
		}
		immediate := reason == "pre-reset" || reason == "install-stalled"
		if v.EjectAndReset && uefiRecovered && (immediate || uefiHits >= 2) {
			return v, fmt.Errorf(
				"UEFI \"Start boot option\" persisted after install media removal and relaunch (phase=%s conf=%.2f). Screenshot: %s. "+
					"The disk has no bootable Windows; rerun from scratch and check the Windows ISO and firmware-serial.log%s",
				v.Phase, v.Confidence, v.Screenshot, firmwareNote(),
			)
		}
		// Progress path: 2 consecutive samples (~2m) ignore a normal TianoCore flash.
		// Pre-reset: eject immediately — a bare QMP reset with install USB still attached
		// is what lands guests on "Start boot option" / Automatic Repair.
		needRecover := v.EjectAndReset && !uefiRecovered && (immediate || uefiHits >= 2)
		if needRecover {
			recover := cfg.AfterUEFIRecover
			if recover == nil {
				recover = func(d string) error { return recoverUEFIBootStall(d, cfg.Log) }
			}
			if err := recover(cfg.VMDir); err != nil {
				return v, err
			}
			uefiRecovered = true
			uefiHits = 0
			unreachableSince = time.Time{}
			stall.reset()
			rebindQMPEvents(&cfg)
		}
		// Installing Windows / WinPE / black framebuffer: soft-extend before agent exists.
		if v.ExtendWait && !setupExtended {
			ext := started.Add(cfg.SetupCompleteMax)
			if ext.After(deadline) {
				cfg.Log("wait-guest: visual phase=%s — extending deadline to %s (from %s)",
					v.Phase, cfg.SetupCompleteMax.Round(time.Second), cfg.Timeout.Round(time.Second))
				deadline = ext
			}
			setupExtended = true
		}
		return v, nil
	}

	for cfg.Now().Before(deadline) {
		if err := drainQMPEvents(); err != nil {
			return "", err
		}
		ready := cfg.Ready != nil && cfg.Ready(cfg.VMDir, 5*time.Second)
		health := cfg.Health != nil && cfg.Health(cfg.VMDir)
		if ready {
			cfg.Log("wait-guest: ready after %s", cfg.Now().Sub(started).Round(time.Second))
			return fmt.Sprintf("guest agent ready (%s)", cfg.VMDir), nil
		}
		if !health {
			if err := tryInstallReboot(); err != nil {
				return "", err
			}
			// Install reboot freezes as runstate "shutdown". pvpanic uses "paused" /
			// "guest-panicked" — catch those when the GUEST_PANICKED event was missed.
			if cfg.RunState != nil {
				switch st := cfg.RunState(cfg.VMDir); st {
				case "guest-panicked", "paused":
					return "", fmt.Errorf(
						"guest stopped unexpectedly (runstate=%s); likely pvpanic — VM left paused for inspection%s",
						st, firmwareNote(),
					)
				}
			}
		}
		if health {
			if !seen {
				cfg.Log("wait-guest: agent health sighted (%s)", cfg.VMDir)
			}
			seen = true
			unreachableSince = time.Time{}
			uefiHits = 0
		} else if seen {
			if unreachableSince.IsZero() {
				unreachableSince = cfg.Now()
			}
			downFor := cfg.Now().Sub(unreachableSince)
			if cfg.ResetOnStall && resets < cfg.ResetMax && downFor >= cfg.Stall {
				if _, err := applyVisual("pre-reset"); err != nil {
					return "", err
				}
				if uefiRecovered && resets == 0 {
					// Soft-eject recovery already reset once; count it toward ResetMax.
					resets++
					continue
				}
				cfg.Log("wait-guest: agent unreachable for %s after sighting — QMP system_reset (%d/%d)",
					downFor.Round(time.Second), resets+1, cfg.ResetMax)
				if cfg.BeforeReset != nil {
					if err := cfg.BeforeReset(cfg.VMDir); err != nil {
						return "", err
					}
				}
				if cfg.Reset != nil {
					if err := cfg.Reset(cfg.VMDir); err != nil {
						return "", fmt.Errorf("wait-guest QMP system_reset failed: %w", err)
					}
					cfg.Log("wait-guest: QMP system_reset issued")
				}
				resets++
				unreachableSince = time.Time{}
			}
		} else if cfg.InstallStall > 0 &&
			(cfg.DiskIOBytes != nil || cfg.DiskBytes != nil) &&
			(cfg.InstallHandedOff == nil || !cfg.InstallHandedOff(cfg.VMDir)) {
			activity := int64(0)
			if cfg.DiskIOBytes != nil {
				activity = cfg.DiskIOBytes(cfg.VMDir)
			} else {
				activity = cfg.DiskBytes(cfg.VMDir)
			}
			alloc := activity
			if cfg.DiskBytes != nil {
				alloc = cfg.DiskBytes(cfg.VMDir)
			}
			if idle := stall.stalledFor(cfg.Now(), activity); idle > 0 {
				v, err := applyVisual("install-stalled")
				if err != nil {
					return "", err
				}
				if !v.EjectAndReset {
					return "", fmt.Errorf(
						"Windows Setup stalled: install disk I/O has not grown for %s (%.1f GiB allocated) and the guest agent was never reachable (visual phase=%s). Screenshot: %s. "+
							"Rerun from scratch; FENPOD_INSTALL_STALL_SEC adjusts the limit%s",
						idle.Round(time.Second), float64(alloc)/float64(1<<30), v.Phase, v.Screenshot, firmwareNote(),
					)
				}
				// UEFI boot stall was recovered by applyVisual; give the relaunch a fresh budget.
				stall.reset()
			}
		}

		if cfg.ReadyDetail != nil {
			if d := cfg.ReadyDetail(cfg.VMDir); d != "" {
				lastDetail = d
			}
		}
		if strings.Contains(strings.ToLower(lastDetail), "setupcomplete failed") {
			return "", fmt.Errorf("guest not ready: %s", lastDetail)
		}
		// First-boot SetupComplete often exceeds the base arm64 45m budget while
		// the agent is already healthy — soft-extend once up to SetupCompleteMax.
		if health && setupCompleteInProgress(lastDetail) && !setupExtended {
			ext := started.Add(cfg.SetupCompleteMax)
			if ext.After(deadline) {
				cfg.Log("wait-guest: SetupComplete in progress — extending deadline to %s (from %s)",
					cfg.SetupCompleteMax.Round(time.Second), cfg.Timeout.Round(time.Second))
				deadline = ext
			}
			setupExtended = true
		}
		now := cfg.Now()
		if cfg.ProgressEvery > 0 && (lastProgress.IsZero() || now.Sub(lastProgress) >= cfg.ProgressEvery) {
			elapsed := now.Sub(started).Round(time.Second)
			detail := lastDetail
			if detail == "" {
				detail = "waiting for agent"
			}
			if cfg.ActivityLine != nil {
				if act := cfg.ActivityLine(cfg.VMDir); act != "" {
					detail = detail + " | " + act
				}
			}
			cfg.Log("wait-guest: still waiting elapsed=%s health=%v ready=%v seen=%v resets=%d installReboots=%d detail=%s",
				elapsed, health, ready, seen, resets, installReboots, detail)
			if cfg.OnProgress != nil {
				cfg.OnProgress(elapsed, health, ready, detail)
			}
			if _, err := applyVisual("progress"); err != nil {
				return "", err
			}
			if !health && !ready && cfg.PostHandoffWarn != nil {
				cfg.PostHandoffWarn(cfg.VMDir)
			}
			lastProgress = now
		}
		// Host recovery every poll (Python eject-worker cadence): record defer while the
		// disk grows, then plateau/UEFI-stall handoff once growth stops.
		if !health && cfg.HostRecover != nil {
			detail, err := cfg.HostRecover(cfg.VMDir, lastVisual)
			if err != nil {
				return "", err
			}
			if detail != "" {
				cfg.Log("wait-guest: install handoff host recovery — %s", detail)
				stall.reset()
				unreachableSince = time.Time{}
				uefiHits = 0
				// Soft eject / ResetVM keep the same QEMU — rebind only after disk-only
				// relaunch (new process / new event socket).
				if hostRecoverRelaunchedQEMU(detail) {
					rebindQMPEvents(&cfg)
				}
			}
		}
		cfg.Sleep(cfg.PollInterval)
	}

	if lastDetail == "" {
		lastDetail = "timeout waiting for /v1/ready"
	}
	if seen && resets > 0 {
		lastDetail = fmt.Sprintf("%s (post-sighting QMP resets=%d)", lastDetail, resets)
	}
	if !seen {
		lastDetail += firmwareNote()
	}
	return "", fmt.Errorf("guest not ready after %s (budget %s, agent seen=%v, install reboots=%d): %s",
		cfg.Now().Sub(started).Round(time.Second), deadline.Sub(started).Round(time.Second),
		seen, installReboots, lastDetail)
}
