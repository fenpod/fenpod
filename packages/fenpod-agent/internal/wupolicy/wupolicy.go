// Package wupolicy defers/resumes automatic Windows Update for dev catalog applies.
package wupolicy

import (
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

const (
	// DefaultPauseDays is the UX pause window used when deferring updates.
	DefaultPauseDays = 35
	// StampName is the marker file under LegacyFenpodRoot when updates are deferred.
	StampName = "wu-deferred-dev.stamp"
	// PolicyKey is the Windows Update policy registry key (AUOptions lives here, not under \AU).
	PolicyKey = `SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`
)

// StampPath returns C:\ProgramData\fenpod\wu-deferred-dev.stamp.
func StampPath() string {
	return filepath.Join(paths.LegacyFenpodRoot, StampName)
}

// IsDeferred reports whether the defer stamp exists.
func IsDeferred() bool {
	return stampPresent()
}
