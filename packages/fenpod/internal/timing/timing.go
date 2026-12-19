// Package timing records how long each phase of a long operation took, so the
// summary at the end of a build shows where the time went.
package timing

import (
	"fmt"
	"strings"
	"time"
)

// Phase is one named stretch of an operation.
type Phase struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

// Recorder turns marks into phases: each Mark closes the stretch since the last one.
type Recorder struct {
	last   time.Time
	now    func() time.Time
	phases []Phase
}

// Start returns a recorder whose first phase begins now.
func Start() *Recorder { return StartAt(time.Now) }

// StartAt is Start with an injected clock (tests).
func StartAt(now func() time.Time) *Recorder {
	return &Recorder{last: now(), now: now}
}

// Mark closes the current phase under name. A nil recorder ignores marks.
func (r *Recorder) Mark(name string) {
	if r == nil {
		return
	}
	t := r.now()
	r.phases = append(r.phases, Phase{Name: name, Seconds: round1(t.Sub(r.last).Seconds())})
	r.last = t
}

// Phases returns the phases recorded so far.
func (r *Recorder) Phases() []Phase {
	if r == nil {
		return nil
	}
	return append([]Phase(nil), r.phases...)
}

func round1(s float64) float64 {
	return float64(int64(s*10+0.5)) / 10
}

// Total is the sum of all phases.
func Total(phases []Phase) time.Duration {
	var sum float64
	for _, p := range phases {
		sum += p.Seconds
	}
	return time.Duration(sum * float64(time.Second))
}

// Format renders a summary, longest name padded, phases under a second left out.
// It returns "" when nothing took a second.
func Format(title string, phases []Phase) string {
	width := 0
	var shown []Phase
	for _, p := range phases {
		if p.Seconds < 1 {
			continue
		}
		shown = append(shown, p)
		if len(p.Name) > width {
			width = len(p.Name)
		}
	}
	if len(shown) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (total %s):\n", title, clock(Total(phases)))
	for _, p := range shown {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, p.Name, clock(time.Duration(p.Seconds*float64(time.Second))))
	}
	return strings.TrimRight(b.String(), "\n")
}

// clock formats a duration as 1h02m03s / 2m03s / 3s.
func clock(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%02dm%02ds", s/3600, s%3600/60, s%60)
	case s >= 60:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	default:
		return fmt.Sprintf("%ds", s)
	}
}
