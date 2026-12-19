package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const webview2Key = `HKLM\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

func webview2Install() InstallSpec {
	return InstallSpec{
		"winget_id": "Microsoft.EdgeWebView2Runtime",
		"installed_when": map[string]any{
			"registry_value": map[string]any{"key": webview2Key, "name": "pv", "not_in": []any{"", "0.0.0.0"}},
		},
	}
}

func registryWith(values map[string]string) installedProbes {
	return installedProbes{
		registryValue: func(key, name string) (string, bool) {
			v, ok := values[key+"|"+name]
			return v, ok
		},
		fileExists: func(p string) bool { _, ok := values["file|"+p]; return ok },
		expandEnv:  func(s string) string { return strings.ReplaceAll(s, "%ProgramFiles%", `C:\Program Files`) },
	}
}

func TestInstalledWhenRegistryValue(t *testing.T) {
	spec, ok, err := parseInstalledWhen(webview2Install())
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	// Windows 11: the runtime is there, hidden from the installed-programs list.
	installed, found := installedWhen(spec, registryWith(map[string]string{webview2Key + "|pv": "159.0.4402.55"}))
	if !installed || found != "version 159.0.4402.55" {
		t.Fatalf("installed=%v found=%q", installed, found)
	}
	// Removed runtimes leave 0.0.0.0 or an empty value behind.
	for _, leftover := range []string{"0.0.0.0", "", "  "} {
		if installed, _ := installedWhen(spec, registryWith(map[string]string{webview2Key + "|pv": leftover})); installed {
			t.Errorf("value %q must not count as installed", leftover)
		}
	}
	if installed, _ := installedWhen(spec, registryWith(nil)); installed {
		t.Error("a missing value must not count as installed")
	}
	// Where the lookups do not exist, nothing counts as installed.
	if installed, _ := installedWhen(spec, installedProbes{}); installed {
		t.Error("no lookups: must not count as installed")
	}
}

func TestInstalledWhenFileAndBothConditions(t *testing.T) {
	install := InstallSpec{"installed_when": map[string]any{
		"file":           `%ProgramFiles%\Vendor\app.exe`,
		"registry_value": map[string]any{"key": `HKLM\SOFTWARE\Vendor`, "name": "Version"},
	}}
	spec, ok, err := parseInstalledWhen(install)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	both := map[string]string{`file|C:\Program Files\Vendor\app.exe`: "", `HKLM\SOFTWARE\Vendor|Version`: "2.1"}
	if installed, found := installedWhen(spec, registryWith(both)); !installed || !strings.Contains(found, `C:\Program Files\Vendor\app.exe`) {
		t.Fatalf("installed=%v found=%q", installed, found)
	}
	// Every condition must hold.
	if installed, _ := installedWhen(spec, registryWith(map[string]string{`HKLM\SOFTWARE\Vendor|Version`: "2.1"})); installed {
		t.Error("file missing: must not count as installed")
	}
	if installed, _ := installedWhen(spec, registryWith(map[string]string{`file|C:\Program Files\Vendor\app.exe`: ""})); installed {
		t.Error("registry value missing: must not count as installed")
	}
}

func TestParseInstalledWhenRejectsMistakes(t *testing.T) {
	if _, ok, err := parseInstalledWhen(InstallSpec{"winget_id": "Git.Git"}); ok || err != nil {
		t.Fatalf("no installed_when: ok=%v err=%v", ok, err)
	}
	for name, raw := range map[string]any{
		"not an object":     "yes",
		"unknown condition": map[string]any{"service": "x"},
		"empty":             map[string]any{},
		"registry no key":   map[string]any{"registry_value": map[string]any{"name": "pv"}},
		"not_in not a list": map[string]any{"registry_value": map[string]any{"key": `HKLM\X`, "not_in": "0"}},
		"file not a path":   map[string]any{"file": 3},
	} {
		if _, ok, err := parseInstalledWhen(InstallSpec{"installed_when": raw}); err == nil || ok {
			t.Errorf("%s: want an error, got ok=%v err=%v", name, ok, err)
		}
	}
}

func TestRunProviderStepSkipsAPackageFoundInstalled(t *testing.T) {
	prev := installedProbesFn
	installedProbesFn = func() installedProbes {
		return registryWith(map[string]string{webview2Key + "|pv": "159.0.4402.55"})
	}
	t.Cleanup(func() { installedProbesFn = prev })

	raw, err := json.Marshal(webview2Install())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	res, err := RunProviderStep(context.Background(), Step{PackageID: "webview2", Provider: "winget", Install: raw},
		ProviderContext{OnProgress: func(status, msg string) { seen = append(seen, status+": "+msg) }})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "skipped" {
		t.Fatalf("status %q, want skipped", res.Status)
	}
	if len(seen) != 1 || !strings.Contains(seen[0], "webview2 already installed (version 159.0.4402.55)") {
		t.Fatalf("progress: %v", seen)
	}
}

func TestRunProviderStepReportsABrokenInstalledWhen(t *testing.T) {
	raw, _ := json.Marshal(InstallSpec{"installed_when": map[string]any{"service": "x"}})
	_, err := RunProviderStep(context.Background(), Step{PackageID: "thing", Provider: "winget", Install: raw}, ProviderContext{})
	if err == nil || !strings.Contains(err.Error(), "thing") || !strings.Contains(err.Error(), "unknown condition") {
		t.Fatalf("err=%v", err)
	}
}
