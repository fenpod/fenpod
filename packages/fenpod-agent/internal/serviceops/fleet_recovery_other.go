//go:build !windows

package serviceops

import (
	"context"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

func ScheduleFleetRecoveryReboot(_ context.Context, _ FleetRecoveryOptions) (FleetRecoveryOutcome, int, error) {
	return FleetRecoveryOutcome{}, 1, ospolicy.ErrUnsupported
}

func ClearFleetRecoveryMarker(_ string) error {
	return ospolicy.ErrUnsupported
}
