package serviceops

const DefaultFleetRecoveryMarker = `C:\ProgramData\fenpod\service-recovery\fleet.stamp`

// ResilientStartOptions controls immediate retry for SCM service start.
// Reboot is deferred to fleet/batch orchestration on the host.
type ResilientStartOptions struct {
	Name           string
	RetryDelayMs   int
	WaitRunningSec int
	OnProgress     ProgressFn
}

// ResilientStartOutcome is returned to the host for orchestration.
type ResilientStartOutcome struct {
	OK         bool   `json:"ok"`
	Attempts   int    `json:"attempts"`
	NeedReboot bool   `json:"need_reboot,omitempty"`
	State      string `json:"state,omitempty"`
	Detail     string `json:"detail,omitempty"`
}
