//go:build windows

package wupolicy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const wuUXKey = `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`

var (
	wuPauseValues = []string{
		"PauseFeatureUpdatesStartTime", "PauseFeatureUpdatesEndTime",
		"PauseQualityUpdatesStartTime", "PauseQualityUpdatesEndTime",
	}
	wuServices = []string{"wuauserv", "UsoSvc"}
)

func stampPresent() bool {
	_, err := os.Stat(StampPath())
	return err == nil
}

// Defer sets AUOptions=1, pauses feature/quality updates, and stops update services (manual start).
func Defer(pauseDays int) (map[string]any, error) {
	if pauseDays <= 0 {
		pauseDays = DefaultPauseDays
	}
	stamp := StampPath()
	if stampPresent() {
		return map[string]any{"status": "already_deferred", "stamp": stamp}, nil
	}
	var problems []string

	if k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, PolicyKey, registry.SET_VALUE); err != nil {
		problems = append(problems, "policy key: "+err.Error())
	} else {
		if err := k.SetDWordValue("AUOptions", 1); err != nil {
			problems = append(problems, "AUOptions: "+err.Error())
		}
		k.Close()
	}

	now := time.Now().UTC()
	start := now.Format("2006-01-02T15:04:05Z")
	end := now.AddDate(0, 0, pauseDays).Format("2006-01-02T15:04:05Z")
	if k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, wuUXKey, registry.SET_VALUE); err != nil {
		problems = append(problems, "pause settings key: "+err.Error())
	} else {
		for _, name := range wuPauseValues {
			value := start
			if strings.HasSuffix(name, "EndTime") {
				value = end
			}
			if err := k.SetStringValue(name, value); err != nil {
				problems = append(problems, name+": "+err.Error())
			}
		}
		k.Close()
	}

	var serviceWarnings []string
	for _, name := range wuServices {
		if err := setServiceStart(name, mgr.StartManual, true); err != nil {
			// UsoSvc often rejects Stop during SetupComplete ("control is not valid").
			// Registry pause is enough for catalog apply; treat stop failures as warnings.
			serviceWarnings = append(serviceWarnings, "service "+name+": "+err.Error())
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("could not defer Windows Update: %s", strings.Join(problems, "; "))
	}
	if err := os.MkdirAll(filepath.Dir(stamp), 0o755); err != nil {
		return nil, err
	}
	line := now.Format(time.RFC3339) + " Windows Update deferred for dev catalog apply\n"
	if err := os.WriteFile(stamp, []byte(line), 0o644); err != nil {
		return nil, err
	}
	out := map[string]any{"status": "deferred", "pause_until": end, "stamp": stamp}
	if len(serviceWarnings) > 0 {
		out["warnings"] = serviceWarnings
	}
	return out, nil
}

// Resume undoes Defer; missing pieces are not errors.
func Resume() (map[string]any, error) {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, PolicyKey, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue("AUOptions")
		k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, wuUXKey, registry.SET_VALUE); err == nil {
		for _, name := range wuPauseValues {
			_ = k.DeleteValue(name)
		}
		k.Close()
	}
	var warnings []string
	for _, name := range wuServices {
		if err := setServiceStart(name, mgr.StartAutomatic, false); err != nil {
			warnings = append(warnings, "service "+name+": "+err.Error())
		}
	}
	_ = os.Remove(StampPath())
	out := map[string]any{"status": "resumed"}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out, nil
}

// setServiceStart sets a service's start type, then stops it (stop=true) or starts it.
// A service that does not exist on this Windows edition is not an error.
func setServiceStart(name string, startType uint32, stop bool) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return nil
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	if cfg.StartType != startType {
		cfg.StartType = startType
		if err := s.UpdateConfig(cfg); err != nil {
			return err
		}
	}
	status, err := s.Query()
	if err != nil {
		return err
	}
	if stop {
		if status.State == svc.Running || status.State == svc.StartPending {
			if _, err := s.Control(svc.Stop); err != nil {
				return err
			}
		}
		return nil
	}
	if status.State == svc.Stopped {
		// Best effort: the update services are trigger-started and may refuse a manual start.
		_ = s.Start()
	}
	return nil
}
