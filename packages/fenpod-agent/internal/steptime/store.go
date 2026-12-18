// Package steptime remembers how long guest steps take and estimates what is left.
package steptime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// Path is the guest history file. It is not an absolute path off Windows,
// and Record ignores it there so host-side tests do not create a junk directory.
func Path() string {
	return filepath.Join(paths.ProgramDataAgent, "state", "step-durations.json")
}

// Load reads the history. A missing file is an empty history.
func Load() progress.History {
	raw, err := os.ReadFile(Path())
	if err != nil {
		return progress.History{}
	}
	var h progress.History
	if json.Unmarshal(raw, &h) != nil {
		return progress.History{}
	}
	return h
}

// Record adds one successful duration and saves. A write error must not fail an install.
func Record(id string, d time.Duration) {
	RecordOutcome(id, d, true)
}

// RecordOutcome adds one real execution. ok is false when the step ran and failed.
func RecordOutcome(id string, d time.Duration, ok bool) {
	path := Path()
	if !filepath.IsAbs(path) || id == "" || d <= 0 {
		return
	}
	h := Load()
	h.AddResult(id, d, time.Now(), ok)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	raw, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// Remaining is the learned time left for current plus pending. The boolean is
// false when none of those steps have a sample yet.
func Remaining(current string, elapsed time.Duration, pending []string) (time.Duration, bool) {
	rem, known := progress.PlanRemaining(Load(), current, elapsed, pending)
	return rem, known > 0
}
