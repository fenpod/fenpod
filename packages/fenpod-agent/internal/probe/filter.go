package probe

import "strings"

// FilterComponents returns a copy of plan containing only named components (empty = all).
func FilterComponents(plan Plan, names []string) Plan {
	if len(names) == 0 {
		return plan
	}
	allow := map[string]bool{}
	for _, raw := range names {
		n := strings.ToLower(strings.TrimSpace(raw))
		if n != "" {
			allow[n] = true
		}
	}
	if len(allow) == 0 {
		return plan
	}
	out := Plan{Task: plan.Task, Components: map[string]ComponentSpec{}}
	for name, spec := range plan.Components {
		if allow[strings.ToLower(name)] {
			out.Components[name] = spec
		}
	}
	return out
}
