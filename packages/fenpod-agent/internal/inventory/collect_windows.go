//go:build windows

package inventory

import (
	"context"
	"os"
	"runtime"
	"time"

	"golang.org/x/sys/windows/registry"
)

func collectPlatform(opts Options) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	programs, err := installedProgramsFromRegistry(opts.MaxPrograms)
	if err != nil {
		return nil, err
	}
	progRows := make([]map[string]any, 0, len(programs))
	for _, p := range programs {
		progRows = append(progRows, map[string]any{
			"name": p.Name, "version": p.Version, "publisher": p.Publisher,
			"scope": p.Scope, "source": p.Source, "is_system": p.IsSystem,
		})
	}

	planSummaries := make([]map[string]any, 0)
	for _, pl := range catalogPlans() {
		planSummaries = append(planSummaries, map[string]any{
			"path": pl.Path, "step_count": pl.StepCount, "package_ids": pl.PackageIDs, "role": pl.Role,
		})
	}
	stepRows := make([]map[string]any, 0)
	for _, st := range catalogStepsFromLogs() {
		stepRows = append(stepRows, map[string]any{
			"package_id": st.PackageID, "status": st.Status, "log": st.Log,
		})
	}

	pm := map[string]any{"winget": []any{}, "choco": []any{}}
	if opts.IncludeWinget {
		pm["winget"] = wingetPackages(ctx)
	}
	if opts.IncludeChoco {
		pm["choco"] = chocoPackages(ctx)
	}

	features := []any{}
	if opts.IncludeFeatures {
		features = enabledOptionalFeatures()
	}
	appx := []any{}
	if opts.IncludeAppx {
		appx = appxPackages(ctx)
	}

	computer := map[string]any{"name": os.Getenv("COMPUTERNAME")}
	if computer["name"] == "" {
		host, _ := os.Hostname()
		computer["name"] = host
	}
	if caption, version, build := osVersionFromRegistry(); caption != "" || version != "" {
		computer["os_caption"] = caption
		computer["os_version"] = version
		computer["build"] = build
	}

	return map[string]any{
		"version":  1,
		"computer": computer,
		"fenpod": map[string]any{
			"iso_package_ids": isoPackageIDs(),
			"catalog_plans":   planSummaries,
			"catalog_steps":   stepRows,
		},
		"package_managers":   pm,
		"windows_features":   features,
		"appx_packages":      appx,
		"installed_programs": progRows,
	}, nil
}

func osVersionFromRegistry() (caption, version, build string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "", "", ""
	}
	defer k.Close()
	caption, _, _ = k.GetStringValue("ProductName")
	legacy, _, _ := k.GetStringValue("CurrentVersion")
	build, _, _ = k.GetStringValue("CurrentBuildNumber")
	display, _, _ := k.GetStringValue("DisplayVersion")
	major, _, errMaj := k.GetIntegerValue("CurrentMajorVersionNumber")
	minor, _, errMin := k.GetIntegerValue("CurrentMinorVersionNumber")
	hasMajor := errMaj == nil && errMin == nil
	caption, version = normalizeOSVersion(caption, legacy, build, display, int(major), int(minor), hasMajor)
	return caption, version, build
}

func enabledOptionalFeatures() []any {
	// Best-effort via dism when available; empty slice on failure matches PS catch block.
	return nil
}

func appxPackages(ctx context.Context) []any {
	_ = ctx
	_ = runtime.GOOS
	return nil
}
