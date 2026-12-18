//go:build windows

package serviceops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/reboot"
)

func fleetMarkerPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return DefaultFleetRecoveryMarker
	}
	return path
}

func validateRecoveryMarkerPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("recovery marker path required")
	}
	clean := filepath.Clean(path)
	if strings.Contains(clean, "..") {
		return fmt.Errorf("invalid recovery marker path")
	}
	if !strings.HasPrefix(strings.ToLower(clean), strings.ToLower(`C:\ProgramData\fenpod`)) {
		return fmt.Errorf("recovery marker must live under C:\\ProgramData\\fenpod")
	}
	return nil
}

func recoveryMarkerPresent(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func writeRecoveryMarker(path string) error {
	if err := validateRecoveryMarkerPath(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line := time.Now().UTC().Format(time.RFC3339) + " fleet service start recovery reboot requested\n"
	return os.WriteFile(path, []byte(line), 0o644)
}

func scheduleRecoveryReboot(delaySec int) error {
	if delaySec <= 0 {
		delaySec = 5
	}
	skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_CATALOG_REBOOT")))
	if skip == "1" || skip == "true" || skip == "yes" {
		return nil
	}
	return reboot.Schedule(delaySec)
}

// ScheduleFleetRecoveryReboot schedules one guest reboot after a batch of failed service starts.
func ScheduleFleetRecoveryReboot(ctx context.Context, opts FleetRecoveryOptions) (FleetRecoveryOutcome, int, error) {
	_ = ctx
	marker := fleetMarkerPath(opts.MarkerPath)
	if recoveryMarkerPresent(marker) {
		reportProgress(opts.OnProgress, "error", "fleet service recovery reboot already used")
		return FleetRecoveryOutcome{
			OK:              false,
			RebootExhausted: true,
			Detail:          "fleet service recovery reboot already used",
		}, 1, fmt.Errorf("fleet recovery reboot already scheduled or used")
	}
	if err := writeRecoveryMarker(marker); err != nil {
		return FleetRecoveryOutcome{}, 1, err
	}
	delay := opts.RebootDelaySec
	if delay <= 0 {
		delay = 5
	}
	reportProgress(opts.OnProgress, "running", fmt.Sprintf("scheduling fleet reboot in %ds after batch failures", delay))
	if err := scheduleRecoveryReboot(delay); err != nil {
		return FleetRecoveryOutcome{}, 1, err
	}
	return FleetRecoveryOutcome{
		OK:        true,
		Scheduled: true,
		Detail:    "scheduling guest reboot after batch service start failures",
	}, catalog.CatalogRebootExit, nil
}

// ClearFleetRecoveryMarker removes the fleet reboot marker after a successful batch retry.
func ClearFleetRecoveryMarker(path string) error {
	path = fleetMarkerPath(path)
	if path == "" {
		return nil
	}
	if err := validateRecoveryMarkerPath(path); err != nil {
		return err
	}
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
