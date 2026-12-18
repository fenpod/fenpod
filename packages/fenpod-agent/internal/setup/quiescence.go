package setup

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Quiescence reports whether Windows has finished setup and is not doing background
// work (servicing, updates, scans) that a host-side install handoff could interrupt.
type Quiescence struct {
	WindowsSetupComplete bool     `json:"windowsSetupComplete"`
	Quiet                bool     `json:"quiet"`
	QuietForSeconds      int      `json:"quietForSeconds"`
	CPUBusyPercent       int      `json:"cpuBusyPercent"`
	Busy                 []string `json:"busy,omitempty"`
	// Detail is optional human-readable context for Busy (CBS/DISM log tails, etc.).
	Detail []string `json:"detail,omitempty"`
}

// quiescenceSample is one point-in-time OS probe (see quiescence_windows.go).
type quiescenceSample struct {
	setupComplete bool
	busy          []string
	detail        []string
	cpuBusy       int // percent since previous sample; -1 when not yet measurable
}

const (
	quiescenceSampleInterval = 5 * time.Second
	// Idle Windows sits well under this; servicing, Defender scans and NGEN do not.
	quiescenceCPUBusyPercent = 25
)

// quiescenceTracker turns samples into "quiet for N seconds" (any busy sample resets).
type quiescenceTracker struct {
	mu         sync.Mutex
	last       Quiescence
	quietSince time.Time
}

func (t *quiescenceTracker) observe(s quiescenceSample, now time.Time) Quiescence {
	busy := append([]string(nil), s.busy...)
	if !s.setupComplete {
		busy = append(busy, "windows setup not complete")
	}
	switch {
	case s.cpuBusy < 0:
		busy = append(busy, "cpu sample pending")
	case s.cpuBusy >= quiescenceCPUBusyPercent:
		busy = append(busy, fmt.Sprintf("cpu busy %d%%", s.cpuBusy))
	}

	detail := append([]string(nil), s.detail...)
	if len(busy) > 0 && len(detail) == 0 {
		// Best-effort: probe logs when sample did not already attach detail.
		detail = probeServicingDetail(busy)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	q := Quiescence{
		WindowsSetupComplete: s.setupComplete,
		Quiet:                len(busy) == 0,
		CPUBusyPercent:       s.cpuBusy,
		Busy:                 busy,
		Detail:               detail,
	}
	if q.Quiet {
		if t.quietSince.IsZero() {
			t.quietSince = now
		}
		q.QuietForSeconds = int(now.Sub(t.quietSince).Seconds())
		q.Detail = nil
	} else {
		t.quietSince = time.Time{}
	}
	t.last = q
	return q
}

func (t *quiescenceTracker) snapshot() Quiescence {
	t.mu.Lock()
	defer t.mu.Unlock()
	q := t.last
	q.Busy = append([]string(nil), t.last.Busy...)
	q.Detail = append([]string(nil), t.last.Detail...)
	return q
}

var (
	quiescence        quiescenceTracker
	quiescenceSampler sync.Once
)

// InspectQuiescence returns the latest sample; the first call starts a background
// sampler so "quiet for N seconds" does not depend on how often the host polls.
// The initial sample runs in the background too — probing CBS/DISM logs can block
// for a long time while Windows Update holds those files, and /v1/info must not
// hang on sync.Once waiting for that I/O.
func InspectQuiescence() Quiescence {
	quiescenceSampler.Do(func() {
		go func() {
			quiescence.observe(probeQuiescence(), time.Now())
			ticker := time.NewTicker(quiescenceSampleInterval)
			defer ticker.Stop()
			for now := range ticker.C {
				quiescence.observe(probeQuiescence(), now)
			}
		}()
	})
	return quiescence.snapshot()
}

// isWindowsSetupImage reports whether an image path is Windows Setup rather than some
// other product's setup.exe. An unknown path counts as Windows Setup (stay cautious).
func isWindowsSetupImage(path string) bool {
	p := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), "/", `\`))
	if p == "" {
		return true
	}
	for _, marker := range []string{`\windows\`, `\$windows.~bt\`, `\$windows.~ws\`, `\sources\`} {
		if strings.Contains(p, marker) {
			return true
		}
	}
	return false
}
