package progress

import (
	"sort"
	"time"
)

// MaxTimingSamples caps how many durations are kept per step so a stuck loop
// cannot grow the file without bound. A normal deploy history fits well under it.
const MaxTimingSamples = 256

// Samples is every recorded duration of one step, oldest first.
// MS are runs that finished successfully. FailedMS are runs that executed and failed.
// At and FailedAt are completion timestamps, used to merge a guest file without
// recording the same run twice. Estimates use MS, and FailedMS only when MS is empty.
type Samples struct {
	MS       []int64  `json:"ms"`
	At       []string `json:"at,omitempty"`
	FailedMS []int64  `json:"failedMs,omitempty"`
	FailedAt []string `json:"failedAt,omitempty"`
}

// Add records one successful duration. Non-positive durations are ignored.
func (s *Samples) Add(d time.Duration) {
	s.AddResult(d, time.Time{}, true)
}

// AddResult records one real execution. ok is false when the step ran and failed.
func (s *Samples) AddResult(d time.Duration, at time.Time, ok bool) {
	if s == nil || d <= 0 {
		return
	}
	stamp := ""
	if !at.IsZero() {
		stamp = at.UTC().Format(time.RFC3339Nano)
	}
	if ok {
		s.MS = append(s.MS, d.Milliseconds())
		s.At = append(s.At, stamp)
		s.MS, s.At = trimSeries(s.MS, s.At)
		return
	}
	s.FailedMS = append(s.FailedMS, d.Milliseconds())
	s.FailedAt = append(s.FailedAt, stamp)
	s.FailedMS, s.FailedAt = trimSeries(s.FailedMS, s.FailedAt)
}

// Median is the middle successful sample. One long run does not move it the way a mean does.
// A step that has never succeeded falls back to its failed runs so the next estimate
// still has a real duration to start from.
func (s Samples) Median() (time.Duration, bool) {
	src := s.MS
	if len(src) == 0 {
		src = s.FailedMS
	}
	if len(src) == 0 {
		return 0, false
	}
	cp := append([]int64(nil), src...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return time.Duration(cp[mid]) * time.Millisecond, true
	}
	return time.Duration((cp[mid-1]+cp[mid])/2) * time.Millisecond, true
}

// Average is the mean of the stored samples.
func (s Samples) Average() (time.Duration, bool) {
	if len(s.MS) == 0 {
		return 0, false
	}
	var sum int64
	for _, ms := range s.MS {
		sum += ms
	}
	return time.Duration(sum/int64(len(s.MS))) * time.Millisecond, true
}

// History is learned step durations keyed by step id (phase:..., package:...).
type History struct {
	Steps map[string]Samples `json:"steps"`
}

// Add records a successful sample for id.
func (h *History) Add(id string, d time.Duration) {
	h.AddResult(id, d, time.Now(), true)
}

// AddResult records one real execution of id.
func (h *History) AddResult(id string, d time.Duration, at time.Time, ok bool) {
	if h == nil || id == "" || d <= 0 {
		return
	}
	if h.Steps == nil {
		h.Steps = map[string]Samples{}
	}
	s := h.Steps[id]
	s.AddResult(d, at, ok)
	h.Steps[id] = s
}

// Merge adds every run from other that this history does not already have.
// Runs with a timestamp are matched on that timestamp. Untimed runs (files
// written before timestamps existed) are appended only for the extra tail.
func (h *History) Merge(other History) {
	if h == nil {
		return
	}
	if h.Steps == nil {
		h.Steps = map[string]Samples{}
	}
	for id, src := range other.Steps {
		dst := h.Steps[id]
		dst.MS, dst.At = mergeSeries(dst.MS, dst.At, src.MS, src.At)
		dst.FailedMS, dst.FailedAt = mergeSeries(dst.FailedMS, dst.FailedAt, src.FailedMS, src.FailedAt)
		h.Steps[id] = dst
	}
}

func mergeSeries(dstMS []int64, dstAt []string, srcMS []int64, srcAt []string) ([]int64, []string) {
	for len(dstAt) < len(dstMS) {
		dstAt = append(dstAt, "")
	}
	seen := map[string]struct{}{}
	untimedDst := 0
	for _, at := range dstAt {
		if at == "" {
			untimedDst++
			continue
		}
		seen[at] = struct{}{}
	}
	untimedSrc := 0
	for i := range srcMS {
		if stampAt(srcAt, i) == "" {
			untimedSrc++
		}
	}
	for i, ms := range srcMS {
		at := stampAt(srcAt, i)
		if at == "" {
			continue
		}
		if _, ok := seen[at]; ok {
			continue
		}
		dstMS = append(dstMS, ms)
		dstAt = append(dstAt, at)
		seen[at] = struct{}{}
	}
	if untimedSrc > untimedDst {
		skipped := 0
		for i, ms := range srcMS {
			if stampAt(srcAt, i) != "" {
				continue
			}
			skipped++
			if skipped <= untimedDst {
				continue
			}
			dstMS = append(dstMS, ms)
			dstAt = append(dstAt, "")
		}
	}
	return trimSeries(dstMS, dstAt)
}

func stampAt(at []string, i int) string {
	if i < 0 || i >= len(at) {
		return ""
	}
	return at[i]
}

func trimSeries(ms []int64, at []string) ([]int64, []string) {
	for len(at) < len(ms) {
		at = append(at, "")
	}
	if len(ms) > MaxTimingSamples {
		ms = append([]int64(nil), ms[len(ms)-MaxTimingSamples:]...)
		at = append([]string(nil), at[len(at)-MaxTimingSamples:]...)
	}
	return ms, at
}

// Average returns the mean duration for id.
func (h History) Average(id string) (time.Duration, bool) {
	s, ok := h.Steps[id]
	if !ok {
		return 0, false
	}
	return s.Average()
}

// Median returns the estimate used for remaining time.
func (h History) Median(id string) (time.Duration, bool) {
	s, ok := h.Steps[id]
	if !ok {
		return 0, false
	}
	return s.Median()
}

// PlanRemaining estimates time left for the current step plus pending steps.
// known is how many of those steps had a history sample. A current step that
// has already run longer than its average contributes zero, not a negative.
func PlanRemaining(h History, current string, elapsed time.Duration, pending []string) (remaining time.Duration, known int) {
	if avg, ok := h.Median(current); ok {
		known++
		if avg > elapsed {
			remaining += avg - elapsed
		}
	}
	for _, id := range pending {
		avg, ok := h.Median(id)
		if !ok {
			continue
		}
		known++
		remaining += avg
	}
	return remaining, known
}

// PackagePhasePercent is how far a sequence of packages is, using learned
// durations. Packages with no sample reserve the average of the ones that have
// a sample, so the bar does not jump when an unknown package starts. ok is
// false when nothing in the sequence has a sample yet.
func PackagePhasePercent(h History, done []string, current string, elapsed time.Duration, pending []string) (pct int, ok bool) {
	ids := make([]string, 0, len(done)+1+len(pending))
	ids = append(ids, done...)
	if current != "" {
		ids = append(ids, current)
	}
	ids = append(ids, pending...)
	meds := map[string]time.Duration{}
	var knownSum time.Duration
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, seen := meds[id]; seen {
			continue
		}
		m, known := h.Median(id)
		if !known || m <= 0 {
			continue
		}
		meds[id] = m
		knownSum += m
	}
	if len(meds) == 0 {
		return 0, false
	}
	fill := knownSum / time.Duration(len(meds))
	share := func(id string) time.Duration {
		if m, known := meds[id]; known {
			return m
		}
		return fill
	}
	var total, progressed time.Duration
	add := func(id string, soFar time.Duration) {
		if id == "" {
			return
		}
		m := share(id)
		total += m
		if soFar < 0 {
			soFar = 0
		}
		if soFar > m {
			soFar = m
		}
		progressed += soFar
	}
	for _, id := range done {
		add(id, share(id))
	}
	add(current, elapsed)
	for _, id := range pending {
		add(id, 0)
	}
	if total <= 0 {
		return 0, false
	}
	pct = int(progressed * 100 / total)
	if pct > 95 {
		pct = 95
	}
	if pct < 0 {
		pct = 0
	}
	return pct, true
}
