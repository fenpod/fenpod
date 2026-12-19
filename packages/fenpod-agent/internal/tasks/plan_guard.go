package tasks

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

// planGuard lets one catalog plan run at a time. Two plans at once would run two
// package managers against the same machine: installs fail with "another
// installation is in progress", or worse, half succeed.
//
// The host re-posts its plan with the same run id when it lost track of the job
// (agent briefly unreachable). Such a re-post attaches to the running plan and
// gets its result; a plan with another run id is refused.
type planGuard struct {
	mu    sync.Mutex
	run   *planRun
	since time.Time
	runID string

	// The last plan that ended, kept for a while so a re-post of its run id
	// that arrives just after the end gets its result instead of running every
	// install again. A plan that asked for a restart is not kept: the host
	// re-posts its run id on purpose after the restart.
	last     *planRun
	lastID   string
	lastDone time.Time
}

// finishedRunKept is how long the result of the last plan answers a re-post.
const finishedRunKept = 15 * time.Minute

// planRun is one running plan; done is closed once result is set.
type planRun struct {
	done   chan struct{}
	result TaskResult
}

// wait blocks until the plan ends (its result) or ctx ends (false).
func (r *planRun) wait(ctx context.Context) (TaskResult, bool) {
	select {
	case <-r.done:
		return r.result, true
	case <-ctx.Done():
		return TaskResult{}, false
	}
}

var catalogPlanGuard planGuard

// begin claims the guard. It returns either the function that releases the
// guard with the plan's result (the caller runs the plan), the running plan of
// the same run id to attach to, or a message saying another plan is running.
func (g *planGuard) begin(runID string, now time.Time) (release func(TaskResult), attach *planRun, busy string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run != nil {
		if runID != "" && runID == g.runID {
			return nil, g.run, ""
		}
		which := ""
		if g.runID != "" {
			which = " (run " + g.runID + ")"
		}
		return nil, nil, fmt.Sprintf(
			"a software install is already running in this VM%s, started %s ago; wait for it to finish, or restart the VM to stop it",
			which, now.Sub(g.since).Round(time.Second),
		)
	}
	if runID != "" && runID == g.lastID && g.last != nil && now.Sub(g.lastDone) < finishedRunKept {
		return nil, g.last, "" // already finished: its result is ready
	}
	run := &planRun{done: make(chan struct{})}
	g.run, g.since, g.runID = run, now, runID
	return func(res TaskResult) {
		g.mu.Lock()
		defer g.mu.Unlock()
		run.result = res
		close(run.done)
		if g.run == run {
			g.run = nil
			g.last, g.lastID, g.lastDone = nil, "", time.Time{}
			if runID != "" && res.ExitCode != catalog.CatalogRebootExit {
				g.last, g.lastID, g.lastDone = run, runID, time.Now()
			}
		}
	}, nil, ""
}
