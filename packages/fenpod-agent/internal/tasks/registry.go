package tasks

import (
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskpolicy"
)

// DefaultAllowedTasks is the full task surface for runtime profile agents.
var DefaultAllowedTasks = taskpolicy.DefaultAllowedTasks

// SetupAllowedTasks is the reduced surface used during guest bootstrap.
var SetupAllowedTasks = taskpolicy.SetupAllowedTasks

type entry struct {
	mode    TaskMode
	handler Handler
}

type Registry struct {
	entries map[string]entry
}

func NewRegistry() *Registry {
	return &Registry{entries: make(map[string]entry)}
}

func (r *Registry) Register(taskType string, mode TaskMode, handler Handler) {
	if r.entries == nil {
		r.entries = make(map[string]entry)
	}
	r.entries[taskType] = entry{mode: mode, handler: handler}
}

func (r *Registry) Handler(taskType string) (Handler, TaskMode, bool) {
	e, ok := r.entries[taskType]
	if !ok {
		return nil, "", false
	}
	return e.handler, e.mode, true
}

func Allowed(taskType string, allowed []string) bool {
	return taskpolicy.Allowed(taskType, allowed)
}

func ResolveAllowed(profile string, configured []string) []string {
	return taskpolicy.ResolveAllowed(profile, configured)
}

func (r *Registry) ListRegistered() []string {
	out := make([]string, 0, len(r.entries))
	for k := range r.entries {
		out = append(out, k)
	}
	return out
}

func taskNotFound(taskType string) error {
	return fmt.Errorf("unknown task type: %s", taskType)
}
