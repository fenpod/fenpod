package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func loadSample(t *testing.T) map[string]any {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "windows-vm", "fenpod-catalog.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	cat, err := ValidatePayload(data)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func currentPlatform() HostPlatform {
	return HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
}

func TestParseInstallSpec(t *testing.T) {
	s, err := ParseInstallSpec("Visual Studio Community:latest")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Visual Studio Community" || s.Version != "latest" {
		t.Fatalf("%+v", s)
	}
}

func TestResolveVisualStudioAlias(t *testing.T) {
	pkgs, err := ResolveInstallSpecs(loadSample(t), []string{"visual-studio-community:latest"}, currentPlatform())
	if err != nil {
		t.Fatal(err)
	}
	if pkgs[0].Provider != "winget" {
		t.Fatalf("provider %s", pkgs[0].Provider)
	}
	id := strOf(pkgs[0].Install["winget_id"])
	if !strings.Contains(id, "VisualStudio") {
		t.Fatalf("winget_id %s", id)
	}
}

func TestResolveChocolateyAndScoop(t *testing.T) {
	cat := loadSample(t)
	choco, err := ResolveInstallSpecs(cat, []string{"chocolatey:latest"}, currentPlatform())
	if err != nil {
		t.Fatal(err)
	}
	if choco[0].Provider != "choco_bootstrap" {
		t.Fatalf("choco provider %s", choco[0].Provider)
	}
	scoop, err := ResolveInstallSpecs(cat, []string{"scoop:latest"}, currentPlatform())
	if err != nil {
		t.Fatal(err)
	}
	if scoop[0].Provider != "scoop_bootstrap" {
		t.Fatalf("scoop provider %s", scoop[0].Provider)
	}
	url := strOf(scoop[0].Install["bootstrap_script_url"])
	if !strings.Contains(url, "get.scoop.sh") {
		t.Fatalf("url %s", url)
	}
}

func TestResolveDotnetSDK(t *testing.T) {
	cat := loadSample(t)
	cases := []struct {
		spec string
		id   string
	}{
		{"dotnet-sdk-6:latest", "Microsoft.DotNet.SDK.6"},
		{".NET SDK 7:latest", "Microsoft.DotNet.SDK.7"},
		{"dotnet:latest", "Microsoft.DotNet.SDK.8"},
		{"dotnet-framework-devpack:latest", "Microsoft.DotNet.Framework.DeveloperPack_4"},
	}
	for _, c := range cases {
		pkgs, err := ResolveInstallSpecs(cat, []string{c.spec}, currentPlatform())
		if err != nil {
			t.Fatalf("%s: %v", c.spec, err)
		}
		if strOf(pkgs[0].Install["winget_id"]) != c.id {
			t.Fatalf("%s winget_id %v", c.spec, pkgs[0].Install["winget_id"])
		}
	}
}

func TestExpandBundles(t *testing.T) {
	cat := loadSample(t)
	specs, err := ExpandBundleSpecs(cat, "dotnet-8-stack")
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 4 || specs[0].Name != "dotnet-sdk-8" {
		t.Fatalf("%+v", specs)
	}
	win, err := ExpandBundleSpecs(cat, "windows-app-testing")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(win))
	for i, s := range win {
		names[i] = s.Name
	}
	if names[0] != "app-installer" {
		t.Fatalf("first %v", names)
	}
	joined := strings.Join(names, ",")
	if !strings.Contains(joined, "webview2") || !strings.Contains(joined, "dotnet-sdk-8") {
		t.Fatalf("%v", names)
	}
	re, err := ExpandBundleSpecs(cat, "reverse-engineering")
	if err != nil {
		t.Fatal(err)
	}
	if re[0].Name != "app-installer" || re[1].Name != "7zip" {
		t.Fatalf("%+v", re)
	}
}

func TestResolveAppInstallerAlias(t *testing.T) {
	pkgs, err := ResolveInstallSpecs(loadSample(t), []string{"winget:latest"}, currentPlatform())
	if err != nil {
		t.Fatal(err)
	}
	if pkgs[0].PackageID != "app-installer" {
		t.Fatalf("%s", pkgs[0].PackageID)
	}
}

func TestResolveWin11Pro(t *testing.T) {
	cat := loadSample(t)
	amd, err := ResolveWindowsImageAlias(cat, "win11pro", "x86_64", runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if amd.ImageManifestID != "win11-client-x64" || amd.HostArch != "amd64" {
		t.Fatalf("%+v", amd)
	}
	arm, err := ResolveWindowsImageAlias(cat, "win11pro", "arm64", runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if arm.ImageManifestID != "win11-client-arm64" {
		t.Fatalf("%+v", arm)
	}
	_, err = ResolveWindowsImageAlias(cat, "ws2022-eval", "arm64", runtime.GOOS)
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected not available, got %v", err)
	}
}

func TestMergeCatalogOverridesPackage(t *testing.T) {
	base, err := ValidatePayload(map[string]any{
		"version":        1,
		"windows_images": map[string]any{},
		"packages": map[string]any{
			"foo": map[string]any{
				"provider":        "winget",
				"versions":        map[string]any{"latest": map[string]any{"winget_id": "A"}},
				"default_version": "latest",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := ValidatePayload(map[string]any{
		"version":        1,
		"windows_images": map[string]any{},
		"packages": map[string]any{
			"foo": map[string]any{
				"provider":        "winget",
				"versions":        map[string]any{"latest": map[string]any{"winget_id": "B"}},
				"default_version": "latest",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergeCatalogs(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	foo := mapSection(merged, "packages")["foo"].(map[string]any)
	latest := mapSection(foo, "versions")["latest"].(map[string]any)
	if strOf(latest["winget_id"]) != "B" {
		t.Fatalf("%v", latest)
	}
}

func TestCollectInstallSpecs(t *testing.T) {
	doc := map[string]any{
		"dependencies": []any{"vc-redist-x86:latest", "bundle:sumex-prerequisites"},
		"install":      []any{"chocolatey:latest"},
	}
	got := CollectInstallSpecStrings(doc)
	want := []string{"vc-redist-x86:latest", "bundle:sumex-prerequisites", "chocolatey:latest"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", got)
	}
}

func TestResolveHostToolQEMU(t *testing.T) {
	tool, err := ResolveHostTool(loadSample(t), "qemu", HostPlatformFromRaw("Darwin", "arm64"))
	if err != nil {
		t.Fatal(err)
	}
	if tool.Provider != "brew" {
		t.Fatalf("provider %s", tool.Provider)
	}
}
