//go:build windows

package catalog

import (
	"errors"
	"os"
	"path/filepath"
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
	if err == nil {
		return value, true
	}
	if !errors.Is(err, registry.ErrUnexpectedType) {
		return "", false
	}
	// REG_DWORD and REG_QWORD compare as their decimal form ("0", "1", ...).
	n, _, err := k.GetIntegerValue(name)
	return registryIntegerString(n, err)
}

func platformInstalledProbes() installedProbes {
	return installedProbes{
		registryValue: readRegistryString,
		fileExists:    fileExists,
		glob:          globFiles,
		expandEnv:     expandPercentEnv,
	}
}

// globFiles returns the files (not folders) a pattern matches, in name order.
func globFiles(pattern string) []string {
	matches, _ := filepath.Glob(pattern)
	var files []string
	for _, m := range matches {
		if fileExists(m) {
			files = append(files, m)
		}
	}
	return files
}
