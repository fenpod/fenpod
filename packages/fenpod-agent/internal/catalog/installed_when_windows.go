//go:build windows

package catalog

import (
	"os"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

var percentVar = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

// expandPercentEnv replaces %NAME% from the environment; unknown names stay.
func expandPercentEnv(s string) string {
	return percentVar.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := os.LookupEnv(strings.Trim(m, "%")); ok {
			return v
		}
		return m
	})
}

var registryRoots = map[string]registry.Key{
	"HKLM":               registry.LOCAL_MACHINE,
	"HKEY_LOCAL_MACHINE": registry.LOCAL_MACHINE,
	"HKCU":               registry.CURRENT_USER,
	"HKEY_CURRENT_USER":  registry.CURRENT_USER,
	"HKCR":               registry.CLASSES_ROOT,
	"HKEY_CLASSES_ROOT":  registry.CLASSES_ROOT,
}

func readRegistryString(key, name string) (string, bool) {
	root, sub, ok := strings.Cut(strings.TrimSpace(key), `\`)
	if !ok {
		return "", false
	}
	hive, known := registryRoots[strings.ToUpper(strings.TrimSuffix(root, ":"))]
	if !known {
		return "", false
	}
	k, err := registry.OpenKey(hive, sub, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return value, true
}

func platformInstalledProbes() installedProbes {
	return installedProbes{
		registryValue: readRegistryString,
		fileExists:    fileExists,
		expandEnv:     expandPercentEnv,
	}
}
