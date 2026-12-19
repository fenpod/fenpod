package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// RunProviderStep dispatches one catalog provider step to the platform implementation.
func RunProviderStep(ctx context.Context, step Step, pctx ProviderContext) (StepResult, error) {
	install := InstallSpec{}
	if len(step.Install) > 0 {
		if err := json.Unmarshal(step.Install, &install); err != nil {
			return StepResult{}, fmt.Errorf("decode install spec: %w", err)
		}
	}
	stepCtx, cancel, timeoutSec := withInstallTimeout(ctx, step.Provider, install)
	defer cancel()
	if timeoutSec > 0 {
		if logPath, err := resolveProviderLog(pctx); err == nil && logPath != "" {
			_ = AppendInstallLog(logPath, fmt.Sprintf("step timeout budget %ds for %s (%s)", timeoutSec, step.PackageID, step.Provider))
		}
	}
	result, known, err := skipWhenAlreadyInstalled(step, install, pctx)
	if !known {
		result, err = runProviderStepPlatform(stepCtx, step.Provider, install, step.ArtifactPath, pctx)
	}
	if err != nil {
		if errors.Is(stepCtx.Err(), context.DeadlineExceeded) {
			return result, fmt.Errorf("installer timed out after %ds for %s (%s) and was stopped; if the package needs longer, set timeout_seconds on it: %w", timeoutSec, step.PackageID, step.Provider, err)
		}
		return result, err
	}
	if postScriptProvider(step.Provider) && hasPostScript(install) {
		if psErr := runPostScript(ctx, install, step.PackageID, pctx); psErr != nil {
			return StepResult{}, psErr
		}
	}
	return result, nil
}

// installedProbesFn supplies the lookups for installed_when; tests replace it.
var installedProbesFn = platformInstalledProbes

// skipWhenAlreadyInstalled answers a step from its installed_when conditions.
// known is false when the step has none or they do not hold: the provider then
// runs as usual. A step found installed is skipped like one its package manager
// reports as installed.
func skipWhenAlreadyInstalled(step Step, install InstallSpec, pctx ProviderContext) (result StepResult, known bool, err error) {
	spec, has, parseErr := parseInstalledWhen(install)
	if parseErr != nil {
		return StepResult{}, true, fmt.Errorf("%s: %w", step.PackageID, parseErr)
	}
	if !has {
		return StepResult{}, false, nil
	}
	installed, found := installedWhen(spec, installedProbesFn())
	if !installed {
		return StepResult{}, false, nil
	}
	msg := fmt.Sprintf("%s already installed (%s) - skip", step.PackageID, found)
	if logPath, logErr := resolveProviderLog(pctx); logErr == nil && logPath != "" {
		_ = AppendInstallLog(logPath, msg)
	}
	if pctx.OnProgress != nil {
		pctx.OnProgress("skipped", msg)
	}
	return StepResult{Status: "skipped", ExitCode: 0}, true, nil
}
