package catalog

import (
	"strings"
)

func NormCPU(machine string) string {
	m := strings.ToLower(strings.TrimSpace(machine))
	switch m {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return m
	}
}

func NormHostOS(system string) string {
	s := strings.ToLower(strings.TrimSpace(system))
	switch s {
	case "darwin":
		return "darwin"
	case "windows", "win32":
		return "windows"
	case "linux":
		return "linux"
	default:
		return s
	}
}

func HostProfileKey(hostOS, hostArch string) string {
	return NormHostOS(hostOS) + ":" + NormCPU(hostArch)
}

type HostPlatform struct {
	HostOS     string
	HostArch   string
	ProfileKey string
	RawOS      string
	RawMachine string
}

func (p HostPlatform) AsDict() map[string]string {
	return map[string]string{
		"host_os":     p.HostOS,
		"host_arch":   p.HostArch,
		"profile_key": p.ProfileKey,
		"raw_os":      p.RawOS,
		"raw_machine": p.RawMachine,
	}
}

func HostPlatformFromRaw(system, machine string) HostPlatform {
	osN := NormHostOS(system)
	archN := NormCPU(machine)
	return HostPlatform{
		HostOS:     osN,
		HostArch:   archN,
		ProfileKey: HostProfileKey(osN, archN),
		RawOS:      strings.TrimSpace(system),
		RawMachine: strings.TrimSpace(machine),
	}
}

func normalizeMapKey(key, mapName string) string {
	k := strings.ToLower(strings.TrimSpace(key))
	switch mapName {
	case "by_host_arch":
		return NormCPU(k)
	case "by_host_os":
		return NormHostOS(k)
	case "by_host_platform":
		if strings.Contains(k, ":") {
			parts := strings.SplitN(k, ":", 2)
			return HostProfileKey(parts[0], parts[1])
		}
		return k
	default:
		return k
	}
}

func lookupInHostMap(hostMap map[string]any, platform HostPlatform, mapName string) map[string]any {
	want := platform.HostOS
	if mapName == "by_host_arch" {
		want = platform.HostArch
	}
	if mapName == "by_host_platform" {
		want = platform.ProfileKey
	}
	for rawK, val := range hostMap {
		hit, ok := asMap(val)
		if !ok {
			continue
		}
		if normalizeMapKey(rawK, mapName) == want {
			return hit
		}
	}
	return nil
}

func SelectHostMapping(entry map[string]any, platform HostPlatform, context string) (map[string]any, error) {
	for _, mapName := range []string{"by_host_platform", "by_host_os", "by_host_arch"} {
		hostMap, ok := asMap(entry[mapName])
		if !ok {
			continue
		}
		if hit := lookupInHostMap(hostMap, platform, mapName); hit != nil {
			return hit, nil
		}
	}
	var supported []string
	for _, mapName := range []string{"by_host_platform", "by_host_os", "by_host_arch"} {
		hostMap, ok := asMap(entry[mapName])
		if !ok {
			continue
		}
		for k := range hostMap {
			supported = append(supported, k)
		}
	}
	hint := "(none)"
	if len(supported) > 0 {
		hint = strings.Join(sortedCopy(supported), ", ")
	}
	return nil, resolveErrorf(
		"%s not available on host %q (catalog keys: %s)",
		context, platform.ProfileKey, hint,
	)
}

func MergeHostOverlays(base map[string]any, entry map[string]any, platform HostPlatform) map[string]any {
	merged := cloneMap(base)
	for _, mapName := range []string{"by_host_arch", "by_host_os", "by_host_platform"} {
		hostMap, ok := asMap(entry[mapName])
		if !ok {
			continue
		}
		if hit := lookupInHostMap(hostMap, platform, mapName); hit != nil {
			for k, v := range hit {
				merged[k] = v
			}
		}
	}
	return merged
}

func AssertApplicableOnHost(entry map[string]any, platform HostPlatform, context string, expectedTarget string) error {
	target := strings.TrimSpace(strings.ToLower(strOf(entry["target"])))
	if target == "" {
		target = "guest"
	}
	if expectedTarget != "" && target != expectedTarget {
		return resolveErrorf("%s target is %q (expected %q)", context, target, expectedTarget)
	}
	if exclude, ok := entry["exclude_host_platforms"].([]any); ok {
		keys := map[string]struct{}{}
		for _, x := range exclude {
			keys[strings.ToLower(strings.TrimSpace(strOf(x)))] = struct{}{}
		}
		if _, ok := keys[platform.ProfileKey]; ok {
			return resolveErrorf("%s excluded on host %q", context, platform.ProfileKey)
		}
		if _, ok := keys[platform.HostArch]; ok {
			return resolveErrorf("%s excluded on host %q", context, platform.ProfileKey)
		}
	}
	supportedRaw := entry["supported_host_platforms"]
	if supportedRaw == nil {
		supportedRaw = entry["host_platforms"]
	}
	if supported, ok := supportedRaw.([]any); ok {
		keys := map[string]struct{}{}
		for _, x := range supported {
			keys[strings.ToLower(strings.TrimSpace(strOf(x)))] = struct{}{}
		}
		_, pk := keys[platform.ProfileKey]
		_, arch := keys[platform.HostArch]
		_, osn := keys[platform.HostOS]
		if !pk && !arch && !osn {
			return resolveErrorf(
				"%s supports host platforms only (this host: %q)",
				context, platform.ProfileKey,
			)
		}
	}
	if hosts, ok := entry["hosts"].([]any); ok {
		allowed := map[string]struct{}{}
		for _, h := range hosts {
			allowed[NormHostOS(strOf(h))] = struct{}{}
		}
		if _, ok := allowed[platform.HostOS]; !ok {
			return resolveErrorf(
				"%s supports host OS only (this host: %q)",
				context, platform.HostOS,
			)
		}
	}
	return nil
}
