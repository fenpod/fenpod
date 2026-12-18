//go:build windows

package inventory

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

type installedProgram struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
	Scope     string `json:"scope"`
	Source    string `json:"source"`
	IsSystem  bool   `json:"is_system"`
}

func installedProgramsFromRegistry(limit int) ([]installedProgram, error) {
	var out []installedProgram
	for _, rootPath := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
		`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
	} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, rootPath, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, err := root.ReadSubKeyNames(-1)
		root.Close()
		if err != nil {
			continue
		}
		for _, name := range names {
			if len(out) >= limit {
				return out, nil
			}
			prog, ok := readProgramEntry(rootPath, name)
			if ok {
				out = append(out, prog)
			}
		}
	}
	return out, nil
}

func readProgramEntry(rootPath, subKey string) (installedProgram, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, rootPath+`\`+subKey, registry.QUERY_VALUE)
	if err != nil {
		return installedProgram{}, false
	}
	defer k.Close()
	display, _, err := k.GetStringValue("DisplayName")
	if err != nil || strings.TrimSpace(display) == "" {
		return installedProgram{}, false
	}
	ver, _, _ := k.GetStringValue("DisplayVersion")
	pub, _, _ := k.GetStringValue("Publisher")
	pub = strings.TrimSpace(pub)
	isSystem := strings.HasPrefix(pub, "Microsoft") || strings.HasPrefix(pub, "Windows") ||
		strings.HasPrefix(display, "Microsoft ") || strings.HasPrefix(display, "Windows ")
	return installedProgram{
		Name:      strings.TrimSpace(display),
		Version:   strings.TrimSpace(ver),
		Publisher: pub,
		Scope:     "machine",
		Source:    "registry",
		IsSystem:  isSystem,
	}, true
}
