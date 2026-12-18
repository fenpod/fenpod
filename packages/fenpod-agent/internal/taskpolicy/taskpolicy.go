package taskpolicy

import core "github.com/fenpod/fenpod/packages/fenpod-core/taskpolicy"

// DefaultAllowedTasks is the runtime (post-bootstrap) agent task allow-list.
var DefaultAllowedTasks = core.DefaultAllowedTasks

// SetupAllowedTasks is the bootstrap/setup profile allow-list.
var SetupAllowedTasks = core.SetupAllowedTasks

func ResolveAllowed(profile string, configured []string) []string {
	return core.ResolveAllowed(profile, configured)
}

func Allowed(taskType string, allowed []string) bool {
	return core.Allowed(taskType, allowed)
}
