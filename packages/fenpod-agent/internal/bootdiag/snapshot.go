package bootdiag

import "time"

// Snapshot is a cheap /v1/info enrichment (no Event Log / HotFix queries).
type Snapshot struct {
	OSLastBootAt    string  `json:"osLastBootAt,omitempty"`
	OSUptimeSeconds int     `json:"osUptimeSeconds,omitempty"`
	WUDeferred      bool    `json:"wuDeferred"`
	WUStampPath     string  `json:"wuStampPath,omitempty"`
	AUOptions       *uint32 `json:"auOptions,omitempty"`
}

// QuickSnapshot returns boot/WU fields suitable for every /v1/info call.
func QuickSnapshot() Snapshot {
	return quickSnapshot()
}

// OSBootTime returns the guest OS last-boot time (UTC), or zero when unknown.
func OSBootTime() time.Time {
	return osBootTime()
}

func uptimeFromBoot(boot time.Time) int {
	sec := int(time.Since(boot).Seconds())
	if sec < 0 {
		return 0
	}
	return sec
}
