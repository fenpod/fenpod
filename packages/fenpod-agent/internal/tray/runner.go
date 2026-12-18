package tray

import "sync"

// Runner draws a richer tray (popup cards, progress, notifications). The default
// tray is a status icon: a tooltip with the current state and a menu that opens
// the agent status page.
type Runner func(Options) error

var (
	runnerMu sync.RWMutex
	runner   Runner
)

// RegisterRunner replaces the default status icon with r (nil restores it).
func RegisterRunner(r Runner) {
	runnerMu.Lock()
	defer runnerMu.Unlock()
	runner = r
}

func registeredRunner() Runner {
	runnerMu.RLock()
	defer runnerMu.RUnlock()
	return runner
}
