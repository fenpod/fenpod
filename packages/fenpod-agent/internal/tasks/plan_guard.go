package tasks

import (
	"fmt"
	"sync"
	"time"
)

// planGuard lets one catalog plan run at a time. Two plans at once would run two
// package managers against the same machine: installs fail with "another
// installation is in progress", or worse, half succeed.
type planGuard struct {
	mu     sync.Mutex
	active bool
	since  time.Time
	runID  string
}

var catalogPlanGuard planGuard

// begin claims the guard. When a plan is already running it returns a message
// that says so and since when; otherwise the function that releases the guard.
func (g *planGuard) begin(runID string, now time.Time) (release func(), busy string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active {
		which := ""
		if g.runID != "" {
			which = " (run " + g.runID + ")"
		}
		return nil, fmt.Sprintf(
			"a software install is already running in this VM%s, started %s ago; wait for it to finish, or restart the VM to stop it",
			which, now.Sub(g.since).Round(time.Second),
		)
	}
	g.active, g.since, g.runID = true, now, runID
	return func() {
		g.mu.Lock()
		g.active = false
		g.mu.Unlock()
	}, ""
}
