//go:build windows

package probe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/reboot"
)

type OptionalFeaturesOptions struct {
	StampPath        string
	StampValue       string
	RebootMarkerPath string
	StartServices    []string
	WaitModule       string
	WaitModuleSec    int
	RebootDelaySec   int
}

type OptionalFeaturesOutcome struct {
	Enabled      []string `json:"enabled"`
	NeedReboot   bool     `json:"need_reboot"`
	Ready        bool     `json:"ready"`
	StampWritten bool     `json:"stamp_written"`
	Skipped      bool     `json:"skipped,omitempty"`
	Detail       string   `json:"detail,omitempty"`
}

func RunOptionalFeaturesApply(ctx context.Context, features []string, opts OptionalFeaturesOptions) (OptionalFeaturesOutcome, int, error) {
	out := OptionalFeaturesOutcome{}
	stampPath := strings.TrimSpace(opts.StampPath)
	if stampPath != "" {
		if ok, detail := evalFileStamp(stampPath, true); ok {
			out.Skipped = true
			out.Ready = true
			out.Detail = detail
			return out, catalog.ExitSuccess, nil
		}
	}

	enabled, needReboot, err := ApplyOptionalFeatures(ctx, features)
	out.Enabled = enabled
	out.NeedReboot = needReboot
	if err != nil {
		return out, 1, err
	}

	missing, rebootPending := missingOptionalFeatures(features)
	if rebootPending {
		needReboot = true
		out.NeedReboot = true
	}
	if len(missing) > 0 {
		return out, 1, fmt.Errorf("optional features incomplete: %s", strings.Join(missing, ", "))
	}

	for _, svc := range opts.StartServices {
		if err := ensureServiceRunning(svc); err != nil {
			return out, 1, err
		}
	}

	waitSec := opts.WaitModuleSec
	if waitSec <= 0 {
		waitSec = 120
	}
	moduleReady := false
	if strings.TrimSpace(opts.WaitModule) != "" {
		moduleReady = waitPowerShellModule(opts.WaitModule, waitSec)
	}

	runtimeReady := iisRuntimeReady()
	if moduleReady || runtimeReady {
		if stampPath != "" {
			if err := writeStamp(stampPath, opts.StampValue, opts.RebootMarkerPath); err != nil {
				return out, 1, err
			}
			out.StampWritten = true
		}
		out.Ready = true
		if moduleReady {
			out.Detail = "module ready"
		} else {
			out.Detail = "runtime ready (W3SVC + appcmd)"
		}
		return out, catalog.ExitSuccess, nil
	}

	if needReboot || rebootMarkerPresent(opts.RebootMarkerPath) {
		if err := writeRebootMarker(opts.RebootMarkerPath); err != nil {
			return out, 1, err
		}
		if err := scheduleOptionalFeaturesReboot(opts.RebootDelaySec); err != nil {
			return out, 1, err
		}
		out.NeedReboot = true
		out.Detail = "reboot required before IIS management module is ready"
		return out, catalog.CatalogRebootExit, nil
	}

	if err := writeRebootMarker(opts.RebootMarkerPath); err != nil {
		return out, 1, err
	}
	if err := scheduleOptionalFeaturesReboot(opts.RebootDelaySec); err != nil {
		return out, 1, err
	}
	out.NeedReboot = true
	out.Detail = "features enabled; reboot required"
	return out, catalog.CatalogRebootExit, nil
}

// missingOptionalFeatures lists features DISM has not enabled, and whether some are only
// waiting for a reboot ("Enable Pending").
func missingOptionalFeatures(features []string) (missing []string, rebootPending bool) {
	states, err := dismFeatureStates()
	if err != nil {
		return []string{err.Error()}, false
	}
	missing, pending := classifyFeatures(features, states)
	return missing, len(pending) > 0
}

func ensureServiceRunning(name string) error {
	ok, detail := evalService(name, "RUNNING")
	if ok {
		return nil
	}
	cmd := exec.Command("sc.exe", "config", name, "start=", "auto")
	_, _ = cmd.CombinedOutput()
	cmd = exec.Command("sc.exe", "start", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("start %s (%s): %w: %s", name, detail, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func waitPowerShellModule(module string, timeoutSec int) bool {
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for time.Now().Before(deadline) {
		if ok, _ := evalPowerShellModule(module); ok {
			return true
		}
		time.Sleep(5 * time.Second)
	}
	return false
}

func iisRuntimeReady() bool {
	appcmd := filepath.Join(os.Getenv("WINDIR"), "System32", "inetsrv", "appcmd.exe")
	if !fileExists(appcmd) {
		return false
	}
	ok, _ := evalService("W3SVC", "RUNNING")
	if !ok {
		return false
	}
	ok, _ = evalExecutable(appcmd, []string{"list", "site"}, 0)
	return ok
}

func writeStamp(stampPath, stampValue, rebootMarkerPath string) error {
	val := strings.TrimSpace(stampValue)
	if val == "" {
		val = time.Now().UTC().Format(time.RFC3339) + " optional-features ready"
	}
	if err := os.MkdirAll(filepath.Dir(stampPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(stampPath, []byte(val+"\n"), 0o644); err != nil {
		return err
	}
	if strings.TrimSpace(rebootMarkerPath) != "" {
		_ = os.Remove(rebootMarkerPath)
	}
	return nil
}

func writeRebootMarker(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line := time.Now().UTC().Format(time.RFC3339) + " reboot requested\n"
	return os.WriteFile(path, []byte(line), 0o644)
}

func rebootMarkerPresent(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	ok, _ := evalFileStamp(path, true)
	return ok
}

func scheduleOptionalFeaturesReboot(delaySec int) error {
	if delaySec <= 0 {
		delaySec = 10
	}
	skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_CATALOG_REBOOT")))
	if skip == "1" || skip == "true" || skip == "yes" {
		return nil
	}
	return reboot.Schedule(delaySec)
}
