package probe

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/checkreport"

type Plan struct {
	Task       string                   `json:"task,omitempty"`
	Components map[string]ComponentSpec `json:"components"`
}

type ComponentSpec struct {
	OKRule string      `json:"ok_rule,omitempty"`
	Checks []CheckSpec `json:"checks"`
}

type CheckSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	WarningOnly bool   `json:"warning_only,omitempty"`

	Path   string   `json:"path,omitempty"`
	Paths  []string `json:"paths,omitempty"`
	Module string   `json:"module,omitempty"`

	Features []string `json:"features,omitempty"`

	ServiceName  string `json:"service_name,omitempty"`
	ServiceState string `json:"service_state,omitempty"`

	RegistryKey    string            `json:"registry_key,omitempty"`
	RegistryValues map[string]uint32 `json:"registry_values,omitempty"`
	RegistryKeys   []string          `json:"registry_keys,omitempty"`

	URL          string `json:"url,omitempty"`
	Status       int    `json:"status,omitempty"`
	BodyContains string `json:"body_contains,omitempty"`
	MinBodyBytes int    `json:"min_body_bytes,omitempty"`
	// http_get extras: request headers, and how long to keep retrying until the check
	// passes (cold-starting services answer slowly or not at all at first).
	Headers        map[string]string `json:"headers,omitempty"`
	WaitSeconds    int               `json:"wait_seconds,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`

	Pattern   string `json:"pattern,omitempty"`
	TailLines int    `json:"tail_lines,omitempty"`

	Executable string   `json:"executable,omitempty"`
	Args       []string `json:"args,omitempty"`

	MinUptimeSec int `json:"min_uptime_sec,omitempty"`

	Ports []int `json:"ports,omitempty"`

	Checks []CheckSpec `json:"checks,omitempty"`

	Invert bool `json:"invert,omitempty"`
}

type Env struct {
	ArtifactHTTPBase string
	Vars             map[string]string
}

type Result = checkreport.Report
