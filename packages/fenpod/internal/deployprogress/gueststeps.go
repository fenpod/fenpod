package deployprogress

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// guestToHostJSONL is where the artifact server appends guest progress events.
const guestToHostJSONL = "guest-to-host.jsonl"

// FollowGuestSteps turns the guest's per-package progress events (step N of M),
// appended to guest-to-host.jsonl while a catalog plan runs, into the task
// percent of the current phase. Without it the whole install shows 0% until
// the plan returns. Only events written after the call count. Stop with the
// returned function.
func (p *Publisher) FollowGuestSteps(interval time.Duration) (stop func()) {
	if p == nil || strings.TrimSpace(p.ProgressDir) == "" {
		return func() {}
	}
	path := filepath.Join(p.ProgressDir, guestToHostJSONL)
	var offset int64
	if st, err := os.Stat(path); err == nil {
		offset = st.Size()
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				var ev *progress.Event
				offset, ev = lastGuestStep(path, offset)
				if ev != nil {
					pct, msg := guestStepPct(*ev)
					p.SetTaskPct(pct, msg)
				}
			}
		}
	}()
	return func() { close(done) }
}

// lastGuestStep reads lines appended after offset and returns the new offset and
// the last event that carries a step count.
func lastGuestStep(path string, offset int64) (int64, *progress.Event) {
	f, err := os.Open(path)
	if err != nil {
		return offset, nil
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() < offset {
		offset = 0 // file was replaced
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, nil
	}
	var last *progress.Event
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			break // a partial last line is read again next time
		}
		offset += int64(len(line))
		ev, perr := progress.ParseEvent(line)
		if perr == nil && ev.Total > 0 {
			e := ev
			last = &e
		}
	}
	return offset, last
}

// guestStepPct maps "step N of M" to a percent: a step counts once it is done.
func guestStepPct(ev progress.Event) (int, string) {
	done := ev.Step - 1
	switch ev.Status {
	case progress.StatusOK, progress.StatusSkipped, progress.StatusError:
		done = ev.Step
	}
	if done < 0 {
		done = 0
	}
	pct := done * 100 / ev.Total
	msg := fmt.Sprintf("%d of %d", ev.Step, ev.Total)
	if id := strings.TrimSpace(ev.PackageID); id != "" {
		msg = fmt.Sprintf("%s (%d of %d)", id, ev.Step, ev.Total)
	}
	return pct, msg
}
