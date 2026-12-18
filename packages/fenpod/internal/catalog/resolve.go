package catalog

import (
	"regexp"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/hostlegal"
)

var specRE = regexp.MustCompile(`^\s*([^:]+?)(?::([^:\s]+))?\s*$`)

func NormalizeKey(s string) string {
	re := regexp.MustCompile(`[^a-z0-9]+`)
	return strings.Trim(re.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-"), "-")
}

type InstallSpec struct {
	Raw     string
	Name    string
	Version string
}

type ResolvedPackage struct {
	Spec           InstallSpec
	PackageID      string
	DisplayName    string
	Provider       string
	Version        string
	Install        map[string]any
	Target         string
	HostProfileKey string
}

type ResolvedWindowsImage struct {
	Alias           string
	HostOS          string
	HostArch        string
	HostProfileKey  string
	ImageManifestID string
	Description     string
}

type ResolvedHostTool struct {
	ToolID       string
	DisplayName  string
	Provider     string
	HostPlatform HostPlatform
	Install      map[string]any
	Detect       map[string]any
	MinVersion   string
	Legal        map[string]any
}

func ParseInstallSpec(text string) (InstallSpec, error) {
	m := specRE.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return InstallSpec{}, resolveErrorf("Invalid install spec: %q (expected Name or Name:version)", text)
	}
	name := strings.TrimSpace(m[1])
	version := "latest"
	if len(m) > 2 && strings.TrimSpace(m[2]) != "" {
		version = strings.TrimSpace(m[2])
	}
	if name == "" {
		return InstallSpec{}, resolveErrorf("Empty package name in spec: %q", text)
	}
	return InstallSpec{Raw: strings.TrimSpace(text), Name: name, Version: version}, nil
}

func findPackageEntry(catalog map[string]any, name string) (string, map[string]any, error) {
	packages := mapSection(catalog, "packages")
	if packages == nil {
		return "", nil, resolveErrorf("catalog has no packages section")
	}
	key := NormalizeKey(name)
	if entry, ok := asMap(packages[key]); ok {
		return key, entry, nil
	}
	for pid, raw := range packages {
		entry, ok := asMap(raw)
		if !ok {
			continue
		}
		if NormalizeKey(pid) == key {
			return pid, entry, nil
		}
		if display := strOf(entry["display_name"]); display != "" && NormalizeKey(display) == key {
			return pid, entry, nil
		}
		if aliases, ok := entry["aliases"].([]any); ok {
			for _, a := range aliases {
				if NormalizeKey(strOf(a)) == key {
					return pid, entry, nil
				}
			}
		}
	}
	return "", nil, resolveErrorf("Unknown package %q (not in catalog)", name)
}

func resolveVersionEntry(entry map[string]any, version string) (string, map[string]any, error) {
	versions := mapSection(entry, "versions")
	if versions == nil {
		return "", nil, resolveErrorf("package entry missing versions object")
	}
	if inst, ok := asMap(versions[version]); ok {
		return version, inst, nil
	}
	def := strOf(entry["default_version"])
	if def == "" {
		def = "latest"
	}
	if version == "latest" {
		if inst, ok := asMap(versions[def]); ok {
			return def, inst, nil
		}
	}
	keys := make([]string, 0, len(versions))
	for k := range versions {
		keys = append(keys, k)
	}
	return "", nil, resolveErrorf("Version %q not defined (available: %s)", version, strings.Join(sortedCopy(keys), ", "))
}

func ResolvePackage(catalog map[string]any, spec InstallSpec, platform HostPlatform) (ResolvedPackage, error) {
	pid, entry, err := findPackageEntry(catalog, spec.Name)
	if err != nil {
		return ResolvedPackage{}, err
	}
	if err := AssertApplicableOnHost(entry, platform, "packages."+pid, ""); err != nil {
		return ResolvedPackage{}, err
	}
	verKey, install, err := resolveVersionEntry(entry, spec.Version)
	if err != nil {
		return ResolvedPackage{}, err
	}
	install = MergeHostOverlays(install, entry, platform)
	provider := strOf(install["provider"])
	if provider == "" {
		provider = strOf(entry["provider"])
	}
	if provider == "" {
		provider = "unknown"
	}
	display := strOf(entry["display_name"])
	if display == "" {
		display = pid
	}
	target := strings.TrimSpace(strings.ToLower(strOf(entry["target"])))
	if target == "" {
		target = "guest"
	}
	return ResolvedPackage{
		Spec:           spec,
		PackageID:      pid,
		DisplayName:    display,
		Provider:       provider,
		Version:        verKey,
		Install:        install,
		Target:         target,
		HostProfileKey: platform.ProfileKey,
	}, nil
}

func ExpandBundleSpecs(catalog map[string]any, bundleName string) ([]InstallSpec, error) {
	bundles := mapSection(catalog, "bundles")
	if bundles == nil {
		return nil, resolveErrorf("catalog has no bundles section")
	}
	bkey := NormalizeKey(bundleName)
	var bundle map[string]any
	for bid, raw := range bundles {
		if NormalizeKey(bid) != bkey {
			continue
		}
		if b, ok := asMap(raw); ok {
			bundle = b
			break
		}
	}
	if bundle == nil {
		return nil, resolveErrorf("Unknown bundle %q", bundleName)
	}
	install, ok := bundle["install"].([]any)
	if !ok {
		return nil, resolveErrorf("bundle %q missing install[] list", bundleName)
	}
	out := make([]InstallSpec, 0, len(install))
	for _, x := range install {
		sp, err := ParseInstallSpec(strOf(x))
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, nil
}

func FlattenSpecsWithRequires(catalog map[string]any, rawSpecs []string) ([]InstallSpec, error) {
	var ordered []InstallSpec
	seen := map[string]struct{}{}
	var addSpec func(sp InstallSpec) error
	addSpec = func(sp InstallSpec) error {
		pid, entry, err := findPackageEntry(catalog, sp.Name)
		if err != nil {
			return err
		}
		if requires, ok := entry["requires"].([]any); ok {
			for _, rawReq := range requires {
				req, err := ParseInstallSpec(strOf(rawReq))
				if err != nil {
					return err
				}
				if err := addSpec(req); err != nil {
					return err
				}
			}
		}
		key := NormalizeKey(pid)
		if _, ok := seen[key]; ok {
			return nil
		}
		seen[key] = struct{}{}
		ordered = append(ordered, sp)
		return nil
	}
	for _, raw := range rawSpecs {
		if strings.HasPrefix(raw, "bundle:") {
			specs, err := ExpandBundleSpecs(catalog, strings.SplitN(raw, ":", 2)[1])
			if err != nil {
				return nil, err
			}
			for _, sp := range specs {
				if err := addSpec(sp); err != nil {
					return nil, err
				}
			}
			continue
		}
		sp, err := ParseInstallSpec(raw)
		if err != nil {
			return nil, err
		}
		if err := addSpec(sp); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func ResolveInstallSpecs(catalog map[string]any, specs []string, platform HostPlatform) ([]ResolvedPackage, error) {
	flat, err := FlattenSpecsWithRequires(catalog, specs)
	if err != nil {
		return nil, err
	}
	out := make([]ResolvedPackage, 0, len(flat))
	for _, sp := range flat {
		pkg, err := ResolvePackage(catalog, sp, platform)
		if err != nil {
			return nil, err
		}
		out = append(out, pkg)
	}
	return out, nil
}

func ResolveWindowsImageAlias(catalog map[string]any, alias, hostMachine string, hostOS string) (ResolvedWindowsImage, error) {
	if hostOS == "" {
		hostOS = runtime.GOOS
	}
	platform := HostPlatformFromRaw(hostOS, hostMachine)
	images := mapSection(catalog, "windows_images")
	if images == nil {
		return ResolvedWindowsImage{}, resolveErrorf("catalog has no windows_images section")
	}
	key := NormalizeKey(alias)
	var entry map[string]any
	for aid, raw := range images {
		if NormalizeKey(aid) == key {
			if e, ok := asMap(raw); ok {
				entry = e
				break
			}
		}
	}
	if entry == nil {
		return ResolvedWindowsImage{}, resolveErrorf("Unknown Windows image alias %q", alias)
	}
	mapping, err := SelectHostMapping(entry, platform, "windows_images."+alias)
	if err != nil {
		return ResolvedWindowsImage{}, err
	}
	mid := strOf(mapping["image_manifest_id"])
	if mid == "" {
		return ResolvedWindowsImage{}, resolveErrorf(
			"windows_images.%s mapping for %q missing image_manifest_id",
			alias, platform.ProfileKey,
		)
	}
	return ResolvedWindowsImage{
		Alias:           alias,
		HostOS:          platform.HostOS,
		HostArch:        platform.HostArch,
		HostProfileKey:  platform.ProfileKey,
		ImageManifestID: mid,
		Description:     strOf(entry["description"]),
	}, nil
}

func ResolveHostTool(catalog map[string]any, toolID string, platform HostPlatform) (ResolvedHostTool, error) {
	tools := mapSection(catalog, "host_tools")
	if tools == nil {
		return ResolvedHostTool{}, resolveErrorf("catalog has no host_tools section")
	}
	key := NormalizeKey(toolID)
	var entry map[string]any
	for tid, raw := range tools {
		if NormalizeKey(tid) == key {
			if e, ok := asMap(raw); ok {
				entry = e
				break
			}
		}
	}
	if entry == nil {
		return ResolvedHostTool{}, resolveErrorf("Unknown host tool %q", toolID)
	}
	if err := AssertApplicableOnHost(entry, platform, "host_tools."+toolID, "host"); err != nil {
		return ResolvedHostTool{}, err
	}
	mapping, err := SelectHostMapping(entry, platform, "host_tools."+toolID)
	if err != nil {
		return ResolvedHostTool{}, err
	}
	provider := strOf(mapping["provider"])
	if provider == "" {
		provider = strOf(entry["provider"])
	}
	if provider == "" {
		provider = "documented"
	}
	display := strOf(entry["display_name"])
	if display == "" {
		display = toolID
	}
	legal := hostLegalMap(entry, mapping)
	var detect map[string]any
	if d, ok := asMap(entry["detect"]); ok {
		detect = cloneMap(d)
	}
	return ResolvedHostTool{
		ToolID:       toolID,
		DisplayName:  display,
		Provider:     provider,
		HostPlatform: platform,
		Install:      cloneMap(mapping),
		Detect:       detect,
		MinVersion:   strOf(entry["min_version"]),
		Legal:        legal,
	}, nil
}

func hostLegalMap(entry, mapping map[string]any) map[string]any {
	return hostlegal.AsMap(hostlegal.ForHostEntry(entry, mapping))
}

func CollectDependencySpecStrings(doc map[string]any) []string {
	deps, ok := doc["dependencies"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(deps))
	for _, x := range deps {
		out = append(out, strOf(x))
	}
	return out
}

func CollectWorkloadInstallSpecStrings(doc map[string]any) []string {
	var specs []string
	if top, ok := doc["install"].([]any); ok {
		for _, x := range top {
			specs = append(specs, strOf(x))
		}
	}
	if packages, ok := doc["packages"].([]any); ok {
		for _, item := range packages {
			if s, ok := item.(string); ok {
				specs = append(specs, s)
				continue
			}
			if m, ok := asMap(item); ok {
				pid := strOf(m["id"])
				if pid == "" {
					pid = strOf(m["package"])
				}
				if pid != "" {
					ver := strOf(m["version"])
					if ver == "" {
						ver = "latest"
					}
					specs = append(specs, pid+":"+ver)
				}
			}
		}
	}
	return specs
}

func CollectInstallSpecStrings(doc map[string]any) []string {
	return append(CollectDependencySpecStrings(doc), CollectWorkloadInstallSpecStrings(doc)...)
}

// CollectInstallAdditionalSpecStrings returns install_additional: specs (plus dependencies).
// Empty when the state has no install_additional list (caller should fall back to install:).
func CollectInstallAdditionalSpecStrings(doc map[string]any) []string {
	add, ok := doc["install_additional"].([]any)
	if !ok {
		return nil
	}
	out := CollectDependencySpecStrings(doc)
	for _, x := range add {
		out = append(out, strOf(x))
	}
	return out
}

func windowsImageAliasFromState(doc map[string]any) string {
	windows := mapSection(doc, "windows")
	if windows == nil {
		return ""
	}
	install := mapSection(windows, "install")
	if install == nil {
		return ""
	}
	return strings.TrimSpace(strOf(install["image"]))
}

// WindowsImageAliasFromState returns windows.install.image from a state document.
func WindowsImageAliasFromState(doc map[string]any) string {
	return windowsImageAliasFromState(doc)
}

func packageRow(pkg ResolvedPackage, role string) map[string]any {
	row := map[string]any{
		"spec":             pkg.Spec.Raw,
		"package_id":       pkg.PackageID,
		"display_name":     pkg.DisplayName,
		"provider":         pkg.Provider,
		"version":          pkg.Version,
		"target":           pkg.Target,
		"host_profile_key": pkg.HostProfileKey,
		"install":          pkg.Install,
	}
	if role != "" {
		row["role"] = role
	}
	return row
}

func ResolveStateCatalog(doc, catalog map[string]any, platform HostPlatform) map[string]any {
	result := map[string]any{
		"packages":         []any{},
		"bundles_expanded": []any{},
		"host_platform":    platform.AsDict(),
	}
	packages := []any{}
	if alias := windowsImageAliasFromState(doc); alias != "" {
		img, err := ResolveWindowsImageAlias(catalog, alias, platform.RawMachine, platform.RawOS)
		if err != nil {
			result["windows_image"] = map[string]any{"alias": alias, "error": err.Error()}
		} else {
			result["windows_image"] = map[string]any{
				"alias":             img.Alias,
				"host_os":           img.HostOS,
				"host_arch":         img.HostArch,
				"host_profile_key":  img.HostProfileKey,
				"image_manifest_id": img.ImageManifestID,
				"description":       img.Description,
				"download_hint":     "fenpod image download " + img.ImageManifestID,
			}
		}
	}
	if hostBlock := mapSection(doc, "host"); hostBlock != nil {
		if tools, ok := hostBlock["tools"].([]any); ok {
			rows := []any{}
			for _, item := range tools {
				tid := strings.TrimSpace(strOf(item))
				if tid == "" {
					continue
				}
				if strings.Contains(tid, ":") {
					tid = strings.SplitN(tid, ":", 2)[0]
				}
				row := map[string]any{"tool_id": tid}
				tool, err := ResolveHostTool(catalog, tid, platform)
				if err != nil {
					row["error"] = err.Error()
				} else {
					row["display_name"] = tool.DisplayName
					row["provider"] = tool.Provider
					row["target"] = "host"
					row["host_profile_key"] = tool.HostPlatform.ProfileKey
					row["install"] = tool.Install
				}
				rows = append(rows, row)
			}
			result["host_tools"] = rows
		}
	}
	for _, pair := range []struct {
		role  string
		specs []string
	}{
		{"dependency", CollectDependencySpecStrings(doc)},
		{"workload", CollectWorkloadInstallSpecStrings(doc)},
	} {
		for _, raw := range pair.specs {
			row := map[string]any{"spec": raw, "role": pair.role}
			if strings.HasPrefix(raw, "bundle:") {
				expanded, err := ExpandBundleSpecs(catalog, strings.SplitN(raw, ":", 2)[1])
				if err != nil {
					row["error"] = err.Error()
					packages = append(packages, row)
					continue
				}
				raws := make([]string, 0, len(expanded))
				for _, sp := range expanded {
					raws = append(raws, sp.Raw)
				}
				row["bundle_expands_to"] = raws
				ok := true
				for _, sp := range expanded {
					pkg, err := ResolvePackage(catalog, sp, platform)
					if err != nil {
						row["error"] = err.Error()
						packages = append(packages, row)
						ok = false
						break
					}
					packages = append(packages, packageRow(pkg, pair.role))
				}
				if !ok {
					continue
				}
				continue
			}
			sp, err := ParseInstallSpec(raw)
			if err != nil {
				row["error"] = err.Error()
				packages = append(packages, row)
				continue
			}
			pkg, err := ResolvePackage(catalog, sp, platform)
			if err != nil {
				row["error"] = err.Error()
				packages = append(packages, row)
				continue
			}
			packages = append(packages, packageRow(pkg, pair.role))
		}
	}
	result["packages"] = packages
	if catalogRef := mapSection(doc, "catalog"); catalogRef != nil {
		if extra, ok := catalogRef["merge"].([]any); ok {
			paths := make([]string, 0, len(extra))
			for _, x := range extra {
				paths = append(paths, strOf(x))
			}
			result["catalog_merge_paths"] = paths
		}
	}
	return result
}
