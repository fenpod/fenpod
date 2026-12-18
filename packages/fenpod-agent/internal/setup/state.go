package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

const (
	PhaseUnknown       = "unknown"
	PhaseInstalling    = "installing"
	PhaseSetupComplete = "setupcomplete"
	PhaseBootstrap     = "bootstrap"
	PhaseReady         = "ready"
	PhaseRebootPending = "reboot-pending"
)

// Options drives guest setup inspection.
type Options struct {
	Workdir     string
	Profile     string
	ServiceName string
}

// Status summarizes install/bootstrap state for /v1/info and /v1/ready.
type Status struct {
	SetupPhase         string   `json:"setupPhase"`
	InstallHandoffHint string   `json:"installHandoffHint"`
	Ready              bool     `json:"ready"`
	Reasons            []string `json:"reasons,omitempty"`
	ServiceRunning     bool     `json:"serviceRunning"`
	ReadyJSONPresent   bool     `json:"readyJsonPresent"`
	SetupCompleteOK    bool     `json:"setupCompleteOk"`
	RebootPending      bool     `json:"rebootPending"`
	HandoffSafe        bool     `json:"handoffSafe"`
}

// Inspect derives current setup phase from on-disk markers.
func Inspect(opts Options) Status {
	workdir := strings.TrimSpace(opts.Workdir)
	if workdir == "" {
		workdir = paths.ProgramDataAgent
	}
	serviceName := strings.TrimSpace(opts.ServiceName)
	if serviceName == "" {
		serviceName = paths.DefaultServiceName
	}
	profile := strings.TrimSpace(opts.Profile)
	if profile == "" {
		profile = "runtime"
	}

	st := Status{}
	st.RebootPending = rebootPending(workdir)
	st.ReadyJSONPresent = fileExists(filepath.Join(workdir, "ready.json"))
	st.SetupCompleteOK = setupCompleteOK(readTail(setupCompleteLogPath(), 64*1024))
	st.ServiceRunning = serviceRunning(serviceName)
	earlyServe := earlyServeAlive(workdir)

	if st.RebootPending {
		st.SetupPhase = PhaseRebootPending
		st.InstallHandoffHint = "Reboot pending — host should wait for /v1/ready after cycle"
		st.Reasons = []string{"reboot marker present"}
		return st
	}

	scLog := readTail(setupCompleteLogPath(), 64*1024)
	switch {
	case st.ReadyJSONPresent && st.SetupCompleteOK:
		st.SetupPhase = PhaseReady
		st.Ready = true
		st.HandoffSafe = true
		if st.ServiceRunning {
			st.InstallHandoffHint = "Service ready — safe for automate and install handoff"
		} else if earlyServe {
			st.InstallHandoffHint = "Early serve ready — promoting to FenpodAgent service"
		} else {
			st.InstallHandoffHint = "Bootstrap complete — waiting for FenpodAgent service"
			st.Reasons = append(st.Reasons, "FenpodAgent service not running")
		}
	case st.SetupCompleteOK && !st.ReadyJSONPresent:
		// SetupComplete finished (e.g. re-run via setupcomplete cmd) but bootstrap
		// never wrote ready.json — treat as ready when early-serve/service is up.
		st.SetupPhase = PhaseReady
		if earlyServe || st.ServiceRunning {
			st.Ready = true
			st.HandoffSafe = true
			st.InstallHandoffHint = "SetupComplete ok — ready.json missing; early serve/service accepting work"
		} else {
			st.InstallHandoffHint = "SetupComplete ok — waiting for agent listen / ready.json"
			st.Reasons = append(st.Reasons, "ready.json missing after SetupComplete")
		}
	case st.ReadyJSONPresent:
		st.SetupPhase = PhaseBootstrap
		st.InstallHandoffHint = "Agent bootstrap wrote ready.json — SetupComplete may still be running"
		st.Reasons = append(st.Reasons, "SetupComplete log missing fenpod-setupcomplete ok")
	case setupCompleteFailed(scLog):
		st.SetupPhase = PhaseSetupComplete
		st.InstallHandoffHint = "SetupComplete failed — see setupcomplete.log (re-run fenpod-agent setupcomplete)"
		st.Reasons = append(st.Reasons, "SetupComplete failed")
	case setupCompleteStarted(scLog):
		st.SetupPhase = PhaseSetupComplete
		if earlyServe {
			st.InstallHandoffHint = "SetupComplete running — early agent listen is up (health only)"
		} else {
			st.InstallHandoffHint = "SetupComplete running — do not apply catalog yet"
		}
		st.Reasons = append(st.Reasons, "SetupComplete in progress")
	case earlyServe:
		st.SetupPhase = PhaseBootstrap
		st.InstallHandoffHint = "Early agent listen is up — SetupComplete/bootstrap still finishing"
		st.Reasons = append(st.Reasons, "early serve active; bootstrap not finished")
	case profile == "setup":
		st.SetupPhase = PhaseInstalling
		st.InstallHandoffHint = "Windows setup in progress — install handoff uses QMP until agent bootstrap"
		st.Reasons = append(st.Reasons, "bootstrap not finished")
	default:
		st.SetupPhase = PhaseUnknown
		st.InstallHandoffHint = "Setup phase unknown — check /ui/provision and setupcomplete.log"
		st.Reasons = append(st.Reasons, "no bootstrap markers found")
	}
	applyRuntimeReadyPolicy(&st, profile, earlyServe)
	return st
}

func applyRuntimeReadyPolicy(st *Status, profile string, earlyServe bool) {
	if profile == "setup" {
		return
	}
	if st.Ready && !st.ServiceRunning && !earlyServe {
		st.Ready = false
	}
}

func setupCompleteLogPath() string {
	if p := strings.TrimSpace(os.Getenv("FENPOD_AGENT_SETUPCOMPLETE_LOG")); p != "" {
		return p
	}
	return paths.SetupCompleteLog
}

func setupCompleteOK(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	for _, ln := range strings.Split(text, "\n") {
		if strings.Contains(ln, paths.SetupCompleteOK) {
			return true
		}
	}
	return false
}

func setupCompleteStarted(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	for _, ln := range strings.Split(text, "\n") {
		if strings.Contains(ln, paths.SetupCompleteStart) {
			return true
		}
	}
	return false
}

// setupCompleteFailed is true when the log shows a hard ERR after start and no ok marker.
func setupCompleteFailed(text string) bool {
	if setupCompleteOK(text) || !setupCompleteStarted(text) {
		return false
	}
	for _, ln := range strings.Split(text, "\n") {
		// Logger format: "<rfc3339> ERR <msg>"
		if strings.Contains(ln, " ERR ") {
			return true
		}
	}
	return false
}

func rebootPending(workdir string) bool {
	path := filepath.Join(workdir, "reboot", "pending.json")
	if !fileExists(path) {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	var payload map[string]any
	if json.Unmarshal(b, &payload) != nil {
		return true
	}
	if done, ok := payload["completed"].(bool); ok && done {
		return false
	}
	return true
}

func MarkRebootPending(workdir, reason string, delaySec int) error {
	if err := os.MkdirAll(filepath.Join(workdir, "reboot"), 0o755); err != nil {
		return err
	}
	payload := map[string]any{
		"reason":       reason,
		"delaySeconds": delaySec,
		"requestedAt":  time.Now().UTC().Format(time.RFC3339Nano),
		"completed":    false,
	}
	// Tick count resets on reboot; used when wall-clock LastBootUpTime is skewed.
	if tick := currentTickMs(); tick > 0 {
		payload["requestedTickMs"] = tick
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workdir, "reboot", "pending.json"), b, 0o644)
}

func ClearRebootPending(workdir string) error {
	return MarkRebootCompleted(workdir)
}

func MarkRebootCompleted(workdir string) error {
	payload := map[string]any{"completed": true, "completedAt": time.Now().UTC().Format(time.RFC3339Nano)}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(workdir, "reboot"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workdir, "reboot", "pending.json"), b, 0o644)
}

// ReconcileRebootMarkerAfterBoot clears a host-requested reboot marker once the
// OS has actually rebooted. Without this, POST /v1/reboot leaves completed=false
// forever (bootstrap clears it; service restart after reboot did not), so
// /v1/ready stays reboot-pending and host WaitReadyAfterReboot hangs.
//
// QEMU/ARM guests often reset the RTC on reboot so LastBootUpTime sorts *before*
// requestedAt while the machine did reboot — tick count + "future request"
// heuristics cover that without clearing a still-pending pre-reboot marker.
func ReconcileRebootMarkerAfterBoot(workdir string, osBootTime time.Time) (cleared bool, err error) {
	return reconcileRebootMarkerAfterBoot(workdir, osBootTime, time.Now().UTC(), currentTickMs(), true)
}

// ReconcileRebootMarkerSafe is for /v1/ready polling: only clear when reboot is
// unambiguous (boot after request, tick reset, or request timestamp in the future).
// It does not use the young-boot skew window, which can race the reboot delay.
func ReconcileRebootMarkerSafe(workdir string, osBootTime time.Time) (cleared bool, err error) {
	return reconcileRebootMarkerAfterBoot(workdir, osBootTime, time.Now().UTC(), currentTickMs(), false)
}

func reconcileRebootMarkerAfterBoot(workdir string, osBootTime, now time.Time, tickMs uint64, allowYoungBootSkew bool) (cleared bool, err error) {
	if !rebootPending(workdir) {
		return false, nil
	}
	path := filepath.Join(workdir, "reboot", "pending.json")
	b, readErr := os.ReadFile(path)
	if readErr != nil {
		return false, readErr
	}
	var payload map[string]any
	_ = json.Unmarshal(b, &payload)
	requestedAt, ok := parseTimeAny(payload["requestedAt"])
	requestedTick := parseUint64Any(payload["requestedTickMs"])
	uptime := time.Duration(0)
	if !osBootTime.IsZero() && now.After(osBootTime) {
		uptime = now.Sub(osBootTime)
	}
	const (
		youngBootSkew = 2 * time.Hour
		minPostBoot   = 20 * time.Second
		minRequestAge = 20 * time.Second
	)
	switch {
	case ok && !osBootTime.IsZero() && osBootTime.After(requestedAt):
		// Normal case: reboot completed after the request.
	case requestedTick > 0 && tickMs > 0 && tickMs < requestedTick:
		// GetTickCount64 reset across reboot (authoritative when present).
	case ok && !osBootTime.IsZero() && requestedAt.After(osBootTime) &&
		requestedAt.After(now) && uptime > minPostBoot && uptime < youngBootSkew:
		// RTC jumped backward on reboot: LastBoot sorts before requestedAt (so the
		// normal case fails) and requestedAt is still in the future vs post-reboot Now.
		// Safe vs pre-reboot: then requestedAt ≈ now, not after now.
	case allowYoungBootSkew && !osBootTime.IsZero() && uptime > minPostBoot && uptime < youngBootSkew &&
		(requestedAt.IsZero() || now.Sub(requestedAt) > minRequestAge || requestedAt.After(now)):
		// Startup-only skew window (extended from 15m). Not used on ready polls —
		// a young VM mid reboot-delay would otherwise clear the marker early.
	default:
		return false, nil
	}
	if err := MarkRebootCompleted(workdir); err != nil {
		return false, err
	}
	return true, nil
}

func parseUint64Any(v any) uint64 {
	switch n := v.(type) {
	case float64:
		if n < 0 {
			return 0
		}
		return uint64(n)
	case json.Number:
		u, err := n.Int64()
		if err != nil || u < 0 {
			return 0
		}
		return uint64(u)
	case int:
		if n < 0 {
			return 0
		}
		return uint64(n)
	case int64:
		if n < 0 {
			return 0
		}
		return uint64(n)
	case uint64:
		return n
	default:
		return 0
	}
}

func parseTimeAny(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// WriteReadyMarker writes workdir/ready.json so /v1/ready can succeed after SetupComplete.
func WriteReadyMarker(workdir string) error {
	if strings.TrimSpace(workdir) == "" {
		workdir = paths.ProgramDataAgent
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return err
	}
	payload := fmt.Sprintf(`{"ready":true,"ts":%q}`+"\n", time.Now().UTC().Format(time.RFC3339Nano))
	return os.WriteFile(filepath.Join(workdir, "ready.json"), []byte(payload), 0o644)
}

func readTail(path string, maxBytes int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	size := info.Size()
	if size <= maxBytes {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(b)
	}
	if _, err := f.Seek(size-maxBytes, 0); err != nil {
		return ""
	}
	buf := make([]byte, maxBytes)
	n, _ := f.Read(buf)
	return string(buf[:n])
}
