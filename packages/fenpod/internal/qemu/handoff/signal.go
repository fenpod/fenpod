package handoff

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const GuestHandoffJSONL = "install-handoff-guest.jsonl"

type GuestEvent struct {
	Event      string
	SetupPhase string
	Hint       string
	TS         string
	Raw        map[string]any
}

func GuestEventFromMap(data map[string]any) *GuestEvent {
	event, _ := data["event"].(string)
	event = strings.TrimSpace(event)
	if event == "" {
		return nil
	}
	setup, _ := data["setupPhase"].(string)
	if setup == "" {
		setup, _ = data["setup_phase"].(string)
	}
	hint, _ := data["hint"].(string)
	if hint == "" {
		hint, _ = data["installHandoffHint"].(string)
	}
	ts, _ := data["ts"].(string)
	return &GuestEvent{
		Event:      event,
		SetupPhase: setup,
		Hint:       hint,
		TS:         ts,
		Raw:        data,
	}
}

func HandoffProgressDir(vmDir string) string {
	return filepath.Join(vmDir, "artifact-progress")
}

func GuestHandoffJSONLPath(vmDir string) string {
	return filepath.Join(HandoffProgressDir(vmDir), GuestHandoffJSONL)
}

func GuestHandoffJSONLCandidates(vmDir string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		out = append(out, abs)
	}
	add(GuestHandoffJSONLPath(vmDir))
	if project := strings.TrimSpace(os.Getenv("FENPOD_PROJECT_DIR")); project != "" {
		add(filepath.Join(project, ".fenpod", "progress", GuestHandoffJSONL))
	}
	return out
}

// vmSessionStartMtime is the current QEMU boot bound for guest handoff JSONL filtering.
// Prefer max(qemu.pid, event/monitor/control socks) — launch-spec.json survives Stop+Start
// and must not keep a create-vm-era session that makes prior-boot handoff-safe look current.
func vmSessionStartMtime(vmDir string) (time.Time, bool) {
	var best time.Time
	found := false
	for _, name := range []string{
		"qemu.pid",
		"qemu-monitor.sock", // EventSocketPath aliases monitor
		"qemu-control.sock",
	} {
		st, err := os.Stat(filepath.Join(vmDir, name))
		if err != nil {
			continue
		}
		if !found || st.ModTime().After(best) {
			best = st.ModTime()
			found = true
		}
	}
	if found {
		return best, true
	}
	// No live QEMU identity — fall back to launch-spec so ancient JSONL still filters.
	st, err := os.Stat(filepath.Join(vmDir, "launch-spec.json"))
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

func parseEventTS(ts string) (time.Time, bool) {
	raw := strings.TrimSpace(ts)
	if raw == "" {
		return time.Time{}, false
	}
	if strings.HasSuffix(raw, "Z") {
		raw = strings.TrimSuffix(raw, "Z") + "+00:00"
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func LatestGuestHandoffEvent(vmDir string) *GuestEvent {
	session, hasSession := vmSessionStartMtime(vmDir)
	for _, path := range GuestHandoffJSONLCandidates(vmDir) {
		st, err := os.Stat(path)
		if err != nil || st.IsDir() {
			continue
		}
		if hasSession && st.ModTime().Add(time.Second).Before(session) {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		var lines []string
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
		_ = f.Close()
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if line == "" {
				continue
			}
			var data map[string]any
			if err := json.Unmarshal([]byte(line), &data); err != nil {
				continue
			}
			ev := GuestEventFromMap(data)
			if ev == nil {
				continue
			}
			if hasSession {
				ep, ok := parseEventTS(ev.TS)
				if !ok {
					// Missing/unparseable ts cannot prove the event is from this QEMU boot.
					continue
				}
				if ep.Add(time.Second).Before(session) {
					continue
				}
			}
			return ev
		}
	}
	return nil
}

func GuestHandoffSafePushed(vmDir string) bool {
	ev := LatestGuestHandoffEvent(vmDir)
	return ev != nil && ev.Event == "handoff-safe"
}
