package serviceops

// FleetRecoveryOptions controls one deferred reboot for a batch of service starts.
type FleetRecoveryOptions struct {
	MarkerPath     string
	RebootDelaySec int
	OnProgress     ProgressFn
}

// FleetRecoveryOutcome reports fleet-level reboot scheduling.
type FleetRecoveryOutcome struct {
	OK              bool   `json:"ok"`
	Scheduled       bool   `json:"scheduled,omitempty"`
	RebootExhausted bool   `json:"reboot_exhausted,omitempty"`
	Detail          string `json:"detail,omitempty"`
}
