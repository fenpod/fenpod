package catalog

import (
	"fmt"
	"strconv"
	"strings"
)

// A package can say how to tell that it is already on the computer, for the
// cases its package manager cannot see. Windows 11 ships the WebView2 runtime
// hidden from the installed-programs list, so winget reports it missing and
// installs it again.
//
//	"installed_when": {
//	  "registry_value": {"key": "HKLM\\SOFTWARE\\...", "name": "pv", "not_in": ["", "0.0.0.0"]},
//	  "file": "%ProgramFiles%\\Vendor\\app.exe"
//	}
//
// Every condition given must hold. registry_value holds when the value exists
// and is not one of not_in (default: not empty). file holds when it exists;
// %NAME% is replaced from the environment, and * stands for any part of a name
// (a version in a folder name).
type installedWhenSpec struct {
	registry *registryValueCondition
	file     string
}

type registryValueCondition struct {
	key   string
	name  string
	notIn []string
}

// installedProbes are the lookups installedWhen needs; tests replace them.
type installedProbes struct {
	// registryValue returns a string value under a key such as HKLM\SOFTWARE\X.
	registryValue func(key, name string) (value string, found bool)
	fileExists    func(path string) bool
	// glob returns the existing files a pattern with * matches.
	glob      func(pattern string) []string
	expandEnv func(string) string
}

// parseInstalledWhen reads the optional installed_when part of an install spec.
// ok is false when there is none; an error names what is wrong with it.
func parseInstalledWhen(install InstallSpec) (spec installedWhenSpec, ok bool, err error) {
	raw, present := install["installed_when"]
	if !present || raw == nil {
		return spec, false, nil
	}
	m, isMap := raw.(map[string]any)
	if !isMap {
		return spec, false, fmt.Errorf("installed_when must be an object")
	}
	for k := range m {
		if k != "registry_value" && k != "file" {
			return spec, false, fmt.Errorf("installed_when: unknown condition %q (known: registry_value, file)", k)
		}
	}
	if rv, has := m["registry_value"]; has && rv != nil {
		r, isMap := rv.(map[string]any)
		if !isMap {
			return spec, false, fmt.Errorf("installed_when.registry_value must be an object")
		}
		cond := &registryValueCondition{notIn: []string{""}}
		cond.key, _ = r["key"].(string)
		cond.name, _ = r["name"].(string)
		if strings.TrimSpace(cond.key) == "" {
			return spec, false, fmt.Errorf("installed_when.registry_value needs a key")
		}
		if list, has := r["not_in"]; has && list != nil {
			items, isList := list.([]any)
			if !isList {
				return spec, false, fmt.Errorf("installed_when.registry_value.not_in must be a list")
			}
			cond.notIn = cond.notIn[:0]
			for _, item := range items {
				cond.notIn = append(cond.notIn, fmt.Sprint(item))
			}
		}
		spec.registry = cond
	}
	if f, has := m["file"]; has && f != nil {
		path, isString := f.(string)
		if !isString || strings.TrimSpace(path) == "" {
			return spec, false, fmt.Errorf("installed_when.file must be a path")
		}
		spec.file = path
	}
	if spec.registry == nil && spec.file == "" {
		return spec, false, fmt.Errorf("installed_when needs registry_value or file")
	}
	return spec, true, nil
}

// installedWhen reports whether the spec's conditions all hold, and what was found.
func installedWhen(spec installedWhenSpec, probes installedProbes) (installed bool, found string) {
	var seen []string
	if c := spec.registry; c != nil {
		if probes.registryValue == nil {
			return false, ""
		}
		value, ok := probes.registryValue(c.key, c.name)
		if !ok {
			return false, ""
		}
		value = strings.TrimSpace(value)
		for _, bad := range c.notIn {
			if strings.EqualFold(value, strings.TrimSpace(bad)) {
				return false, ""
			}
		}
		seen = append(seen, "version "+value)
	}
	if spec.file != "" {
		path := spec.file
		if probes.expandEnv != nil {
			path = probes.expandEnv(path)
		}
		if strings.Contains(path, "*") {
			var matches []string
			if probes.glob != nil {
				matches = probes.glob(path)
			}
			if len(matches) == 0 {
				return false, ""
			}
			path = matches[len(matches)-1]
		} else if probes.fileExists == nil || !probes.fileExists(path) {
			return false, ""
		}
		seen = append(seen, path)
	}
	return len(seen) > 0, strings.Join(seen, ", ")
}

// registryIntegerString is how a REG_DWORD or REG_QWORD value is compared with
// not_in: its unsigned decimal form.
func registryIntegerString(n uint64, err error) (string, bool) {
	if err != nil {
		return "", false
	}
	return strconv.FormatUint(n, 10), true
}
