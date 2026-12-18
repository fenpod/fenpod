package checkreport

// Check is one structured probe result (shared by diagnostic agent tasks).
type Check struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Warning bool   `json:"warning,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// ComponentResult groups checks for one surface (IIS, channel, etc.).
type ComponentResult struct {
	OK     bool    `json:"ok"`
	Checks []Check `json:"checks"`
}

// Report is the unified JSON body for sync diagnostic/install-state tasks.
type Report struct {
	OK         bool                       `json:"ok"`
	Task       string                     `json:"task,omitempty"`
	Components map[string]ComponentResult `json:"components,omitempty"`
	Checks     []Check                    `json:"checks,omitempty"`
}

// Flat builds a single-level check report.
func Flat(task string, checks []Check) Report {
	ok := true
	for _, c := range checks {
		if !c.OK && !c.Warning {
			ok = false
			break
		}
	}
	return Report{OK: ok, Task: task, Checks: checks}
}

// FromComponents aggregates component OK flags into report OK.
func FromComponents(task string, components map[string]ComponentResult) Report {
	ok := true
	for _, comp := range components {
		if !comp.OK {
			ok = false
			break
		}
	}
	return Report{OK: ok, Task: task, Components: components}
}
