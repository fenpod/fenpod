// Package bootdiag collects guest boot / Windows Update diagnostics for the host.
package bootdiag

// Report is the JSON payload for fenpod.guest-boot-diag and /v1/info enrichment.
type Report struct {
	OSLastBootAt    string        `json:"osLastBootAt,omitempty"`
	OSUptimeSeconds int           `json:"osUptimeSeconds,omitempty"`
	WUDeferred      bool          `json:"wuDeferred"`
	WUStampPath     string        `json:"wuStampPath,omitempty"`
	WUStampText     string        `json:"wuStampText,omitempty"`
	AUOptions       *uint32       `json:"auOptions,omitempty"`
	PendingReboot   []string      `json:"pendingReboot,omitempty"`
	RecentReboots   []RebootEvent `json:"recentReboots,omitempty"`
	HotFixes        []HotFix      `json:"hotFixes,omitempty"`
	Errors          []string      `json:"errors,omitempty"`
}

// RebootEvent is a System log 1074/6005/6006/6008 summary row.
type RebootEvent struct {
	TimeUTC string `json:"timeUtc"`
	EventID uint32 `json:"eventId"`
	Message string `json:"message,omitempty"`
}

// HotFix is a Get-HotFix style row.
type HotFix struct {
	ID          string `json:"id"`
	InstalledOn string `json:"installedOn,omitempty"`
	Description string `json:"description,omitempty"`
}

// Collect gathers boot/WU diagnostics (best-effort fields may be empty).
func Collect() Report {
	return collect()
}
