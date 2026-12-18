package watchsetup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

type Activity struct {
	Handoff    string  `json:"handoff"`
	AgentHTTP  string  `json:"agent_http"`
	AgentPhase string  `json:"agent_phase,omitempty"`
	AgentHint  string  `json:"agent_hint,omitempty"`
	GuestPush  string  `json:"guest_push,omitempty"`
	DiskGiB    float64 `json:"disk_gib,omitempty"`
	LogTail    string  `json:"log_tail,omitempty"`
	Done       bool    `json:"done"`
}

func (a Activity) FormatLine() string {
	parts := []string{fmt.Sprintf("handoff=%s", a.Handoff)}
	if a.GuestPush != "" {
		parts = append(parts, "guest-push="+a.GuestPush)
	}
	parts = append(parts, fmt.Sprintf("agent=%s", a.AgentHTTP))
	if a.AgentPhase != "" {
		parts = append(parts, "phase="+a.AgentPhase)
	}
	if a.AgentHint != "" {
		hint := a.AgentHint
		if len(hint) > 80 {
			hint = hint[:80]
		}
		parts = append(parts, hint)
	}
	if a.DiskGiB > 0 {
		parts = append(parts, fmt.Sprintf("disk=%.2fGiB", a.DiskGiB))
	}
	if a.LogTail != "" {
		tail := a.LogTail
		if len(tail) > 100 {
			tail = tail[len(tail)-100:]
		}
		parts = append(parts, "log: "+strings.TrimSpace(tail))
	}
	return strings.Join(parts, " | ")
}

type Options struct {
	VMDir         string
	Interval      time.Duration
	MaxIterations int // 0 = one shot when used with Snapshot only; Watch uses >0 or unlimited if <0
	Client        *agent.Client
	ProbeGuest    bool
}

func diskGiB(vmDir string) float64 {
	entries, err := os.ReadDir(vmDir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".qcow2") {
			continue
		}
		st, err := e.Info()
		if err != nil {
			continue
		}
		return float64(st.Size()) / (1024 * 1024 * 1024)
	}
	return 0
}

func bootLogTail(vmDir string, maxBytes int) string {
	path := filepath.Join(vmDir, "install-boot.log")
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if maxBytes <= 0 {
		maxBytes = 400
	}
	if len(raw) > maxBytes {
		raw = raw[len(raw)-maxBytes:]
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// Snapshot captures one poll of install/setup visibility.
func Snapshot(opts Options) Activity {
	vmDir := opts.VMDir
	act := Activity{
		Handoff:   "unknown",
		AgentHTTP: "unknown",
		DiskGiB:   diskGiB(vmDir),
		LogTail:   bootLogTail(vmDir, 400),
	}
	if qemu.InstallBootHandedOff(vmDir) {
		act.Handoff = "complete"
	} else if ready, via := handoff.ProbeInstallHandoffReady(vmDir); ready {
		act.Handoff = "complete"
		if via != "" {
			act.AgentHint = "via=" + via
		}
	} else if handoff.GuestHandoffSafePushed(vmDir) {
		act.Handoff = "safe-pushed"
	} else {
		act.Handoff = "awaiting"
	}
	if ev := handoff.LatestGuestHandoffEvent(vmDir); ev != nil {
		act.GuestPush = ev.Event
		if ev.SetupPhase != "" {
			act.GuestPush += "(" + ev.SetupPhase + ")"
		}
	}

	if opts.ProbeGuest {
		client := opts.Client
		if client == nil {
			if c, err := agent.ClientForVMDir(vmDir); err == nil {
				client = &c
			}
		}
		if client != nil {
			if info := client.Info(3 * time.Second); info != nil {
				act.AgentPhase = info.SetupPhase
				act.AgentHint = info.InstallHandoffHint
				if info.Ready {
					act.AgentHTTP = "ready"
				} else {
					act.AgentHTTP = "up"
				}
			} else if client.Health(2 * time.Second) {
				act.AgentHTTP = "health"
			} else {
				act.AgentHTTP = "down"
			}
		} else {
			act.AgentHTTP = "no-client"
		}
	}

	act.Done = act.Handoff == "complete" && act.AgentHTTP == "ready"
	return act
}

type WatchResult struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	Iterations     int      `json:"iterations"`
	Last           Activity `json:"last"`
	Lines          []string `json:"lines,omitempty"`
	Message        string   `json:"message"`
}

// Watch polls until done or max iterations.
// MaxIterations > 0 stops after N polls; MaxIterations <= 0 runs until Done (caller should cancel).
func Watch(opts Options) WatchResult {
	if opts.Interval <= 0 {
		opts.Interval = 5 * time.Second
	}
	if opts.Interval < time.Second {
		opts.Interval = time.Second
	}
	opts.ProbeGuest = true
	var lines []string
	iteration := 0
	var last Activity
	for {
		iteration++
		last = Snapshot(opts)
		line := last.FormatLine()
		lines = append(lines, line)
		if last.Done {
			return WatchResult{
				OK: true, Implementation: "go", Iterations: iteration, Last: last, Lines: lines,
				Message: "Setup watch: handoff complete and agent ready",
			}
		}
		if opts.MaxIterations > 0 && iteration >= opts.MaxIterations {
			return WatchResult{
				OK: true, Implementation: "go", Iterations: iteration, Last: last, Lines: lines,
				Message: fmt.Sprintf("watch-setup stopped after %d iteration(s)", iteration),
			}
		}
		if opts.MaxIterations == 0 {
			return WatchResult{
				OK: true, Implementation: "go", Iterations: iteration, Last: last, Lines: lines,
				Message: "watch-setup snapshot",
			}
		}
		// MaxIterations < 0: unlimited
		time.Sleep(opts.Interval)
	}
}

// ResolveVMDir returns ~/.fenpod/qemu/<name> if it exists.
func ResolveVMDir(vmName string) (string, error) {
	vmDir, err := qemu.VMDir(vmName)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(vmDir)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("VM directory not found: %s", vmDir)
	}
	return vmDir, nil
}
