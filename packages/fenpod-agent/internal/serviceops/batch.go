package serviceops

import "strings"

func dedupeServiceNames(names []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

// BatchStartOptions runs one fleet pass over many SCM services.
type BatchStartOptions struct {
	Names                   []string
	Pass                    int
	ScheduleRebootOnFailure bool
	FleetMarkerPath         string
	RebootDelaySec          int
	RetryDelayMs            int
	WaitRunningSec          int
	OnProgress              ProgressFn
}

// ServiceStartResult is the per-service outcome in a batch pass.
type ServiceStartResult struct {
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	Attempts   int    `json:"attempts"`
	NeedReboot bool   `json:"need_reboot,omitempty"`
	State      string `json:"state,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// BatchStartOutcome summarizes one batch pass.
type BatchStartOutcome struct {
	OK              bool                 `json:"ok"`
	Pass            int                  `json:"pass"`
	Total           int                  `json:"total"`
	Succeeded       []string             `json:"succeeded"`
	Failed          []string             `json:"failed"`
	Results         []ServiceStartResult `json:"results"`
	RebootScheduled bool                 `json:"reboot_scheduled,omitempty"`
	RebootExhausted bool                 `json:"reboot_exhausted,omitempty"`
	Detail          string               `json:"detail,omitempty"`
}
